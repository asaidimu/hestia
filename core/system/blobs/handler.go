// @note #cruft-20260821-020 observation : Old-style handler functions in blobs/handler.go
// @status resolved
// @priority medium
// @tags #cruft #note
// @see #8uuufn
// No action needed — dynamically registered via RegisterBlobHandlers, cannot use static codegen.
//
// This file contains NewListNamespacesHandler, NewCreateNamespaceHandler,
// NewDeleteNamespaceHandler, NewListBlobsHandler, NewHeadBlobHandler,
// NewUploadBlobHandler, NewDownloadBlobHandler, NewUpdateBlobHandler,
// NewDeleteBlobHandler, and other blob handlers — all using the old pattern
// of returning abstract.MessageHandler directly with manual input extraction.
//
// Unlike other packages, these handlers are NOT superseded by generated
// registrations. They are registered dynamically via RegisterBlobHandlers
// when a new namespace is created, which is a runtime operation that cannot
// be handled by static registrations. These are legitimate old-style handlers
// that serve a different purpose.
//
// Resolution: no action needed — these handlers are dynamically registered
// and cannot be replaced by generated registrations.
package blobs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"go.uber.org/zap"

	bserrors "github.com/asaidimu/blobs/errors"
	"github.com/asaidimu/blobs/object"
	"github.com/asaidimu/blobs/staging"

	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/runtime"
	runtimecontext "github.com/asaidimu/hestia/core/runtime/context"
	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
	"github.com/asaidimu/hestia/core/system/blobs/model"
	blobutil "github.com/asaidimu/hestia/core/system/blobs/store"
)

func NewListNamespacesHandler(svc blobutil.BlobStore) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		namespaces, err := svc.ListNamespaces(ctx)
		if err != nil {
			return nil, fmt.Errorf("list namespaces: %w", err)
		}

		views := make([]NamespaceView, len(namespaces))
		for i, ns := range namespaces {
			views[i] = NamespaceView{ID: ns.ID, DisplayName: ns.DisplayName, Public: ns.Public, Custom: ns.Custom}
		}

		return dispatch.NewDocumentResultFrom(&NamespaceListDocument{Namespaces: views})
	}
}

// @note #blob-20261029-010 todo : Namespace creation is not atomic and its id is barely validated
// @status resolved
// @priority medium
// @tags #blobs #robustness
// @author claude
// @see #blob-20261029-011
//
// The steps are svc.CreateNamespace, SeedNamespaceBindings, RegisterBlobHandlers, with no rollback. A failure after the first leaves a namespace that exists but has no bindings or handlers, and retrying create then fails because it already exists, so it needs manual cleanup.
// The id falls back to display_name when ns is empty and the only check is non-empty: spaces, ':' and '/' are accepted, and the ids "blob" or "namespace" produce per-namespace operation names (system:blobs:blob:*, system:blobs:namespace:list|stats|verify|delete) that collide with the static generic routes. Whether the blobs library itself rejects such ids was not verified.
// Fix: validate ids (lowercase slug plus reserved words), drop the display_name fallback, and compensate (delete the namespace) on later failure. Deletion has the mirror problem: #blob-20261029-011.
//
// Resolved 2026-12-14: arguments.ns is required (no display_name fallback),
// validated with object.ValidateNamespaceID, and the route-colliding ids
// "blob" and "namespace" are reserved. A failure after CreateNamespace
// unregisters handlers, deletes the namespace bindings, reloads policies and
// deletes the namespace (all best-effort) before returning the classified
// error, so a retry starts clean. Covered by TestCreateNamespaceValidatesID,
// TestCreateNamespaceRollsBackOnFailure and
// TestCreateNamespaceSeedsPublicDownloadOnly.

// reservedNamespaceIDs collide with the static generic routes
// (system:blobs:blob:* and system:blobs:namespace:*), so they would shadow or
// be shadowed by the per-namespace operations.
var reservedNamespaceIDs = map[string]bool{
	"blob":      true,
	"namespace": true,
}

func validateNewNamespaceID(nsID string) error {
	if nsID == "" {
		return common.NewSystemError("VALIDATION_ERROR", "arguments.ns is required")
	}
	if reservedNamespaceIDs[nsID] {
		return common.NewSystemError("VALIDATION_ERROR", "namespace id "+nsID+" collides with a system route")
	}
	if err := object.ValidateNamespaceID(nsID); err != nil {
		return common.NewSystemError("VALIDATION_ERROR", err.Error()).
			WithOperation("CreateNamespace").
			WithPath(nsID)
	}
	return nil
}

func NewCreateNamespaceHandler(svc blobutil.BlobStore, mgr *staging.Manager, policyOp abstract.BindingPolicyStore, registry abstract.Registry) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		var input NsCreateInput
		if err := msg.Input().BindToTag(&input, "input"); err != nil {
			return nil, err
		}
		msg.Input().Release()

		nsID := input.NS
		if err := validateNewNamespaceID(nsID); err != nil {
			return nil, err
		}

		var opts []blobutil.NamespaceOption
		if input.Public {
			opts = append(opts, blobutil.WithPublic(true))
		}
		if len(input.Custom) > 0 {
			opts = append(opts, blobutil.WithCustom(input.Custom))
		}

		if err := svc.CreateNamespace(ctx, nsID, input.DisplayName, opts...); err != nil {
			return nil, mapBlobError(err)
		}

		// Creation is three steps and the blobs library has no cross-store
		// transaction. If a later step fails, undo the earlier ones so a
		// retry starts from a clean slate instead of needing manual cleanup.
		compensate := func(cause error) error {
			UnregisterBlobHandlers(registry, nsID)
			for _, op := range blobOps {
				_ = policyOp.DeleteBinding(ctx, "system:blobs:"+nsID+":"+op.Suffix)
			}
			_ = policyOp.ReloadPolicies(ctx)
			_ = svc.DeleteNamespace(ctx, nsID)
			return common.SystemErrorFrom(cause).
				WithOperation("CreateNamespace").
				WithPath(nsID).
				WithMessagef("create namespace %q failed and was rolled back", nsID)
		}

		if err := SeedNamespaceBindings(ctx, policyOp, nsID, input.Public); err != nil {
			return nil, compensate(err)
		}
		if err := RegisterBlobHandlers(registry, svc, mgr, nsID); err != nil {
			return nil, compensate(err)
		}

		info, err := svc.GetNamespace(ctx, nsID)
		if err != nil {
			return nil, compensate(err)
		}
		view := NamespaceView{ID: info.ID, DisplayName: info.DisplayName, Public: info.Public, Custom: info.Custom}
		return dispatch.NewDocumentResultFrom(&view)
	}
}

// @note #blob-20261029-011 todo : Namespace deletion destroys blobs without confirmation and can half-complete
// @status resolved
// @priority medium
// @tags #blobs #robustness
// @author claude
// @see #blob-20261029-010
//
// Order is UnregisterBlobHandlers, delete each binding (returning on the first failure), ReloadPolicies, then svc.DeleteNamespace. A failure after the first step leaves a namespace that still holds data but has no handlers or bindings, and a namespace containing blobs is deleted outright: no emptiness check, no force or confirm flag, no soft delete.
// Proposal: make each step idempotent so a retry converges, and require force=true for a non-empty namespace. Creation has the mirror problem: #blob-20261029-010.
//
// Resolved 2026-12-14: delete takes a force modifier. A non-empty namespace
// fails with NAMESPACE_NOT_EMPTY (HTTP 409) unless force=true. Every step is
// retry-safe: missing handlers/bindings are tolerated (NOT_FOUND or a
// *_NOT_FOUND code), the store treats an already-gone namespace as success,
// and cleanup continues through reload and namespace delete so a retry
// converges. Covered by the delete tests in blobs_test.go.

func NewDeleteNamespaceHandler(svc blobutil.BlobStore, policyOp abstract.BindingPolicyStore, registry abstract.Registry) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		var input NsDeleteInput
		if err := msg.Input().BindToTag(&input, "input"); err != nil {
			return nil, err
		}
		msg.Input().Release()

		nsID := input.NS
		if nsID == "" {
			return nil, common.NewSystemError("VALIDATION_ERROR", "arguments.ns is required")
		}

		// A namespace with data is destroyed only when the caller explicitly
		// confirms it. Stats is served by the static route, so this check
		// still works after the per-namespace handlers are removed. A
		// namespace that is already gone means a previous attempt finished
		// the delete, so a retry is a no-op.
		stats, err := svc.Namespace(nsID).Stats(ctx)
		if err != nil {
			if isNotFoundError(err) {
				return &abstract.Result{}, nil
			}
			return nil, mapBlobError(err)
		}
		if stats.BlobCount > 0 && input.Force != "true" {
			return nil, common.NewSystemError("NAMESPACE_NOT_EMPTY",
				fmt.Sprintf("namespace %q holds %d blob(s); pass force=true to delete it", nsID, stats.BlobCount)).
				WithOperation("DeleteNamespace").
				WithPath(nsID)
		}

		// Every step is retry-safe: handlers may already be gone, bindings
		// may already be deleted, and the namespace may already be deleted
		// after a partially failed earlier attempt.
		UnregisterBlobHandlers(registry, nsID)

		var firstErr error
		for _, op := range blobOps {
			opName := "system:blobs:" + nsID + ":" + op.Suffix
			if err := policyOp.DeleteBinding(ctx, opName); err != nil && !isNotFoundError(err) && firstErr == nil {
				firstErr = err
			}
		}
		if err := policyOp.ReloadPolicies(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
		if firstErr != nil {
			// Keep the data so a retry can finish the binding cleanup rather
			// than orphaning stale policies around a deleted namespace.
			return nil, common.SystemErrorFrom(firstErr).
				WithOperation("DeleteNamespace").
				WithPath(nsID).
				WithMessagef("remove policy bindings for namespace %q", nsID)
		}

		if err := svc.DeleteNamespace(ctx, nsID); err != nil {
			return nil, mapBlobError(err)
		}

		return &abstract.Result{}, nil
	}
}

func isNotFoundError(err error) bool {
	var systemErr *common.SystemError
	if errors.As(err, &systemErr) && (systemErr.Code == "NOT_FOUND" || strings.HasSuffix(systemErr.Code, "_NOT_FOUND")) {
		return true
	}
	var notFound *bserrors.NotFoundError
	return errors.As(err, &notFound)
}

// @note #blob-20261029-007 todo : List has no cursor, delimiter or truncation signal, and limit 0 returns everything
// @priority medium
// @tags #blobs #api #ergonomics
// @author claude
// @see #blob-20261029-021
//
// BlobListInput is {prefix, limit}; the store's List takes the same two values and the response is {blobs: [...]}. A namespace with many blobs comes back in one body, ordering is not specified here, and a caller who sets limit cannot tell whether more exist or fetch the next page. There is no delimiter either, so folder-style listings (keys containing '/') must download every key.
// Proposal: opaque cursor in the request, next_cursor/has_more in BlobListDocument, an optional delimiter returning common_prefixes, and a server-side maximum limit. Client side of the same gap: #blob-20261029-021.

func NewListBlobsHandler(svc blobutil.BlobStore) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		var input BlobListInput
		if err := msg.Input().BindToTag(&input, "input"); err != nil {
			return nil, err
		}
		msg.Input().Release()

		if input.NS == "" {
			return nil, common.NewSystemError("VALIDATION_ERROR", "namespace ID is required")
		}

		blobs, err := svc.Namespace(input.NS).List(ctx, input.Prefix, input.Limit)
		if err != nil {
			return nil, fmt.Errorf("list blobs: %w", err)
		}

		items := make([]BlobMetaView, len(blobs))
		for i := range blobs {
			items[i] = blobMetaView(&blobs[i])
		}

		return dispatch.NewDocumentResultFrom(&BlobListDocument{Blobs: items})
	}
}

func NewHeadBlobHandler(svc blobutil.BlobStore) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		var input BlobKeyInput
		if err := msg.Input().BindToTag(&input, "input"); err != nil {
			return nil, err
		}
		msg.Input().Release()

		meta, err := svc.Namespace(input.NS).Head(ctx, input.Key)
		if err != nil {
			return nil, mapBlobError(err)
		}

		view := blobMetaView(meta)
		return dispatch.NewDocumentResultFrom(&view)
	}
}

// @note #blob-20261029-005 issue : Empty (zero-byte) blobs cannot be stored
// @status resolved
// @priority medium
// @tags #blobs #ergonomics
// @author claude
// @see #blob-20261029-018
//
// NewUploadBlobHandler rejects len(payload) == 0 ("request body is required") and NewBeginUploadHandler rejects size <= 0, so neither path accepts an empty file (placeholders, .gitkeep, empty exports). The TS client sends every file at or below its 16 MiB threshold, including 0 bytes, down the direct path, so the caller just receives VALIDATION_ERROR.
// Fix: accept empty bodies on the direct path (a missing body and an empty one are different things), or document the limit and fail early in the client. Related client behaviour: #blob-20261029-018.
//
// Resolved 2026-12-14 by taking the second option: the blobs v1.3.6 volume
// writer refuses a blob with no chunks ("refusing to store empty blob"), so
// accepting an empty file would need an engine change. The direct handler now
// rejects an empty buffered payload and a zero-length BlobSource, begin
// rejects size <= 0, and both answer the stable ZERO_BYTE_BLOB_INVALID code.
// The TS client throws the same code from upload(), createUpload() and
// beginUpload() before dispatching. Covered by the upload tests in
// blobs_test.go, TestZeroByteResumableUploadRejected, and the client
// "zero-byte uploads" suite; documented in docs/guide/blobs.md.

func NewUploadBlobHandler(svc blobutil.BlobStore) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		var input BlobUploadInput
		if err := msg.Input().BindToTag(&input, "input"); err != nil {
			return nil, err
		}
		src, hasSource := runtimecontext.BlobSourceFromContext(ctx)
		payload := append([]byte(nil), input.Payload...)
		msg.Input().Release()

		if input.Key == "" {
			return nil, common.NewSystemError("VALIDATION_ERROR", "arguments.key is required")
		}
		if !hasSource && len(payload) == 0 {
			return nil, zeroByteBlobError()
		}
		if !hasSource && len(payload) > maxDirectUploadBytes {
			return nil, common.NewSystemError("VALIDATION_ERROR",
				fmt.Sprintf("direct upload exceeds %d byte limit; use the resumable upload protocol", maxDirectUploadBytes))
		}

		overwrite := input.Overwrite == "true"
		// The declared type is caller-controlled. Active web types are stored
		// as opaque bytes; an empty or invalid declaration lets the store
		// sniff the body.
		contentType := abstract.SanitizeUploadedContentType(input.ContentType)
		var body io.Reader

		if hasSource {
			// A transport-owned source (native file handle on the desktop, the
			// request body over HTTP) streams straight into the store. The
			// direct-upload cap is a buffered-body guard, not a store limit, so
			// it does not apply: nothing above the store holds the bytes.
			if src.Size() == 0 {
				return nil, zeroByteBlobError()
			}
			rc, err := src.Open()
			if err != nil {
				return nil, common.SystemErrorFrom(err).WithOperation("OpenBlobSource").WithPath(src.Name()).WithMessage("open blob source")
			}
			defer rc.Close()
			body = rc
			if contentType == "" {
				contentType = abstract.SanitizeUploadedContentType(src.ContentType())
			}
		} else {
			body = bytes.NewReader(payload)
		}

		// overwrite=false must be atomic: the Head and the write happen under
		// one per-key lock instead of racing another upload (#blob-20261029-006).
		ns := svc.Namespace(input.NS)
		var (
			meta *blobutil.BlobMeta
			err  error
		)
		if overwrite {
			meta, err = ns.Put(ctx, input.Key, contentType, body)
		} else {
			meta, err = ns.PutIfAbsent(ctx, input.Key, contentType, body, nil)
		}
		if err != nil {
			return nil, mapBlobError(err)
		}

		view := blobMetaView(meta)
		return dispatch.NewDocumentResultFrom(&view)
	}
}

// @note #blob-20261029-004 todo : Chunk uploads still copy their payloads; downloads now stream
// @status resolved
// @priority medium
// @tags #blobs #performance #ergonomics
// @author claude
// @see #blob-20261029-003
//
// Resolved for downloads: NewDownloadBlobHandler hands the store reader to the
// transport as Blob.Stream for both full and ranged responses instead of
// io.ReadAll into Blob.Data. HTTP writers copy with io.Copy and native save
// paths copy straight to disk, so memory per request no longer equals the blob
// size and an open-ended Range streams to EOF. Remaining: NewUploadChunkHandler
// still does append([]byte(nil), input.Payload...) (a chunk may be up to
// 256 MiB, times client concurrency), and every system:blobs:* route still gets
// the large body limit.

const (
	// httpStatusRangeNotSatisfiable avoids a fasthttp dependency in the service
	// layer; the HTTP transport maps the error's code to the same status.
	httpStatusRangeNotSatisfiable = 416
)

// errUnsatisfiableRange is the sentinel used internally by parseByteRange.
// It is never returned to callers directly: the handler wraps it in a
// RangeNotSatisfiableError so the transport can send Content-Range: bytes */N.
var errUnsatisfiableRange = errors.New("byte range is not satisfiable")

// RangeNotSatisfiableError reports a Range that cannot be served for a blob of
// Size bytes. It implements the transport's optional HTTPStatus/HTTPHeaders
// contract so a 416 response can carry the RFC-required
// "Content-Range: bytes */<size>" header.
type RangeNotSatisfiableError struct {
	Size int64
}

func (e *RangeNotSatisfiableError) Error() string {
	return fmt.Sprintf("requested byte range is not satisfiable for a %d-byte blob", e.Size)
}

// Unwrap exposes a stable SystemError code to the transport and to callers.
func (e *RangeNotSatisfiableError) Unwrap() error {
	return common.NewSystemError("RANGE_NOT_SATISFIABLE", e.Error()).WithCause(errUnsatisfiableRange)
}

func (e *RangeNotSatisfiableError) HTTPStatus() int { return httpStatusRangeNotSatisfiable }

func (e *RangeNotSatisfiableError) HTTPHeaders() map[string][]string {
	return map[string][]string{"Content-Range": {fmt.Sprintf("bytes */%d", e.Size)}}
}

// parseByteRange interprets a single-range HTTP Range header for a blob with
// size bytes. It returns an inclusive [start, end] window and partial=true when
// a slice should be served.
//
// Missing, malformed and multi-range headers are ignored: RFC 9110 permits
// serving the full representation in those cases, which is also what clients
// without range support expect. Only bytes=a-b, bytes=a- and bytes=-n are
// honoured. A start at or beyond the end of the blob is unsatisfiable.
func parseByteRange(header string, size int64) (start, end int64, partial bool, err error) {
	if header == "" || strings.Contains(header, ",") {
		return 0, 0, false, nil
	}
	spec, ok := strings.CutPrefix(strings.TrimSpace(header), "bytes=")
	if !ok {
		return 0, 0, false, nil
	}
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return 0, 0, false, nil
	}

	// A suffix range (bytes=-n) is measured from the end; every other form
	// starts at an explicit offset.
	if strings.HasPrefix(spec, "-") {
		n, convErr := strconv.ParseInt(spec[1:], 10, 64)
		if convErr != nil || n < 0 {
			return 0, 0, false, nil
		}
		// A zero-length suffix starts at the end of the blob, so it can
		// never be served — the same 416 as an explicit out-of-range start.
		if n == 0 || size <= 0 {
			return 0, 0, false, errUnsatisfiableRange
		}
		start = size - n
		if start < 0 {
			start = 0
		}
		end = size - 1
	} else {
		first, last, hasDash := strings.Cut(spec, "-")
		if !hasDash || first == "" {
			return 0, 0, false, nil
		}
		start, err = strconv.ParseInt(first, 10, 64)
		if err != nil || start < 0 {
			return 0, 0, false, nil
		}
		if size <= 0 || start >= size {
			return 0, 0, false, errUnsatisfiableRange
		}
		end = size - 1
		if last != "" {
			requestedEnd, convErr := strconv.ParseInt(last, 10, 64)
			if convErr != nil || requestedEnd < start {
				return 0, 0, false, nil
			}
			if requestedEnd < end {
				end = requestedEnd
			}
		}
	}

	return start, end, true, nil
}

func NewDownloadBlobHandler(svc blobutil.BlobStore) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		var input BlobDownloadInput
		if err := msg.Input().BindToTag(&input, "input"); err != nil {
			return nil, err
		}
		msg.Input().Release()

		ns := svc.Namespace(input.NS)
		meta, err := ns.Head(ctx, input.Key)
		if err != nil {
			return nil, mapBlobError(err)
		}
		if meta == nil {
			return nil, common.NewSystemError("NOT_FOUND", "blob metadata is unavailable").WithOperation("DownloadBlob").WithPath(input.Key)
		}

		lastModified := meta.UpdatedAt
		if lastModified.IsZero() {
			lastModified = meta.CreatedAt
		}
		if blobNotModified(input, meta.ETag, lastModified) {
			return &abstract.Result{Blob: abstract.Blob{
				NotModified:  true,
				ETag:         meta.ETag,
				LastModified: lastModified,
			}}, nil
		}

		start, end, partial, err := parseByteRange(input.Range, meta.Size)
		if err != nil {
			return nil, &RangeNotSatisfiableError{Size: meta.Size}
		}

		rc, err := ns.Get(ctx, input.Key)
		if err != nil {
			return nil, mapBlobError(err)
		}

		if partial {
			// The blobs store's readers are seekable in practice (chunkReader
			// resolves chunk offsets from the manifest), so jumping to the
			// requested offset never reads the skipped prefix. Fall back to
			// discarding for a foreign implementation that is not seekable.
			if sk, ok := rc.(io.Seeker); ok {
				if _, err := sk.Seek(start, io.SeekStart); err != nil {
					_ = rc.Close()
					return nil, common.SystemErrorFrom(err).WithOperation("SeekBlob").WithPath(input.Key).WithMessage("seek blob")
				}
			} else if _, err := io.CopyN(io.Discard, rc, start); err != nil {
				_ = rc.Close()
				return nil, common.SystemErrorFrom(err).WithOperation("SkipBlobPrefix").WithPath(input.Key).WithMessage("skip blob prefix")
			}

			// Stream the window instead of buffering it: media clients seek to
			// the middle of multi-gigabyte files and then play from there, so a
			// ranged response must stay bounded in memory regardless of how much
			// remains. The transport closes Release when the body is done.
			size := end - start + 1
			return &abstract.Result{
				Blob: abstract.Blob{
					Stream:       io.LimitReader(rc, size),
					ContentType:  meta.ContentType,
					Name:         meta.Key,
					ETag:         meta.ETag,
					LastModified: lastModified,
					Range:        &abstract.ByteRange{Start: start, End: end, Total: meta.Size},
					Size:         size,
					Release:      func() { _ = rc.Close() },
				},
			}, nil
		}

		// Full download: hand the store reader to the transport instead of
		// buffering the whole blob. Result.Release runs the hook, so HTTP
		// writers and native save-to-disk paths both close the reader when they
		// finish copying.
		return &abstract.Result{
			Blob: abstract.Blob{
				Stream:       rc,
				ContentType:  meta.ContentType,
				Name:         meta.Key,
				ETag:         meta.ETag,
				LastModified: lastModified,
				Size:         meta.Size,
				Release:      func() { _ = rc.Close() },
			},
		}, nil
	}
}

// blobNotModified evaluates the HTTP conditional request headers. If-None-Match
// wins over If-Modified-Since, and a weak validator matches the strong one
// because blob bodies are content-addressed.
func blobNotModified(input BlobDownloadInput, etag string, lastModified time.Time) bool {
	if noneMatch := strings.TrimSpace(input.IfNoneMatch); noneMatch != "" {
		if etag == "" {
			return false
		}
		if noneMatch == "*" {
			return true
		}
		for _, candidate := range strings.Split(noneMatch, ",") {
			candidate = strings.TrimSpace(candidate)
			candidate = strings.TrimPrefix(candidate, "W/")
			candidate = strings.Trim(candidate, `"`)
			if candidate != "" && candidate == etag {
				return true
			}
		}
		return false
	}
	if since := strings.TrimSpace(input.IfModifiedSince); since != "" && !lastModified.IsZero() {
		t, err := http.ParseTime(since)
		if err != nil {
			return false
		}
		return !lastModified.Truncate(time.Second).After(t)
	}
	return false
}

func NewUpdateBlobHandler(svc blobutil.BlobStore) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		var input BlobUpdateInput
		if err := msg.Input().BindToTag(&input, "input"); err != nil {
			return nil, err
		}
		msg.Input().Release()

		meta, err := svc.Namespace(input.NS).UpdateMetadata(ctx, input.Key, input.Custom)
		if err != nil {
			return nil, mapBlobError(err)
		}

		view := blobMetaView(meta)
		return dispatch.NewDocumentResultFrom(&view)
	}
}

func NewDeleteBlobHandler(svc blobutil.BlobStore) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		var input BlobKeyInput
		if err := msg.Input().BindToTag(&input, "input"); err != nil {
			return nil, err
		}
		msg.Input().Release()

		if _, err := svc.Namespace(input.NS).Head(ctx, input.Key); err != nil {
			return nil, mapBlobError(err)
		}

		if err := svc.Namespace(input.NS).Delete(ctx, input.Key); err != nil {
			return nil, mapBlobError(err)
		}

		return &abstract.Result{}, nil
	}
}

func NewRenameBlobHandler(svc blobutil.BlobStore) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		var input BlobRenameInput
		if err := msg.Input().BindToTag(&input, "input"); err != nil {
			return nil, err
		}
		msg.Input().Release()

		if input.NewKey == "" {
			return nil, common.NewSystemError("VALIDATION_ERROR", "payload.new_key is required")
		}
		if input.NewKey != input.Key {
			if err := ensureKeyWritable(ctx, svc, input.NS, input.NewKey, input.Overwrite == "true"); err != nil {
				return nil, err
			}
		}

		ns := svc.Namespace(input.NS)
		if err := ns.Rename(ctx, input.Key, input.NewKey); err != nil {
			return nil, mapBlobError(err)
		}

		meta, err := ns.Head(ctx, input.NewKey)
		if err != nil {
			return nil, mapBlobError(err)
		}
		view := blobMetaView(meta)
		return dispatch.NewDocumentResultFrom(&view)
	}
}

func NewStatsNamespaceHandler(svc blobutil.BlobStore) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		var input NsInput
		if err := msg.Input().BindToTag(&input, "input"); err != nil {
			return nil, err
		}
		msg.Input().Release()

		stats, err := svc.Namespace(input.NS).Stats(ctx)
		if err != nil {
			return nil, mapBlobError(err)
		}

		view := NamespaceStatsDocument{
			NamespaceID:   stats.NamespaceID,
			BlobCount:     stats.BlobCount,
			BytesStored:   stats.BytesStored,
			BytesPhysical: stats.BytesPhysical,
			ChunkCount:    stats.ChunkCount,
			DeadBytes:     stats.DeadBytes,
			DeadChunks:    stats.DeadChunks,
			SegmentCount:  stats.SegmentCount,
		}
		return dispatch.NewDocumentResultFrom(&view)
	}
}

func NewVerifyNamespaceHandler(svc blobutil.BlobStore) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		var input NsInput
		if err := msg.Input().BindToTag(&input, "input"); err != nil {
			return nil, err
		}
		msg.Input().Release()

		if err := svc.Namespace(input.NS).Verify(ctx); err != nil {
			return nil, mapBlobError(err)
		}

		view := model.NamespaceVerifyDocument{NamespaceID: input.NS, OK: true, Message: "ok"}
		return dispatch.NewDocumentResultFrom(&view)
	}
}

// NewCompactAllNamespacesHandler compacts every namespace that still holds
// dead chunks. It is the target of the seeded nightly maintenance schedule and
// is internal (no HTTP route). A failure in one namespace is recorded and does
// not stop the pass, so a single corrupt namespace cannot block reclamation for
// the rest.
func NewCompactAllNamespacesHandler(svc blobutil.BlobStore, logger *zap.Logger) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		namespaces, err := svc.ListNamespaces(ctx)
		if err != nil {
			return nil, mapBlobError(err)
		}

		view := model.CompactAllResultDocument{}
		for _, ns := range namespaces {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			stats, err := svc.Namespace(ns.ID).Stats(ctx)
			if err != nil {
				view.Failed++
				view.Failures = append(view.Failures, fmt.Sprintf("%s: stats: %v", ns.ID, err))
				logger.Warn("blobs: compact-all skipped namespace",
					zap.String("namespace", ns.ID), zap.Error(err))
				continue
			}
			if stats.DeadBytes == 0 && stats.DeadChunks == 0 {
				view.NamespacesSkipped++
				continue
			}

			result, err := svc.Namespace(ns.ID).Compact(ctx)
			if err != nil {
				view.Failed++
				view.Failures = append(view.Failures, fmt.Sprintf("%s: compact: %v", ns.ID, err))
				logger.Warn("blobs: compact-all failed for namespace",
					zap.String("namespace", ns.ID), zap.Error(err))
				continue
			}

			view.NamespacesCompacted++
			view.BlobsRemoved += result.BlobsRemoved
			view.ChunksRemoved += result.ChunksRemoved
			view.BytesFreed += result.BytesFreed
			view.SegmentsCompacted += result.SegmentsCompacted
			logger.Info("blobs: compacted namespace",
				zap.String("namespace", ns.ID),
				zap.Int64("blobs_removed", result.BlobsRemoved),
				zap.Int64("chunks_removed", result.ChunksRemoved),
				zap.Int64("bytes_freed", result.BytesFreed),
			)
		}

		return dispatch.NewDocumentResultFrom(&view)
	}
}

func NewCompactNamespaceHandler(svc blobutil.BlobStore) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		var input NsInput
		if err := msg.Input().BindToTag(&input, "input"); err != nil {
			return nil, err
		}
		msg.Input().Release()

		result, err := svc.Namespace(input.NS).Compact(ctx)
		if err != nil {
			return nil, mapBlobError(err)
		}

		view := model.CompactResultDocument{
			BlobsRemoved:      result.BlobsRemoved,
			ChunksRemoved:     result.ChunksRemoved,
			BytesFreed:        result.BytesFreed,
			SegmentsCompacted: result.SegmentsCompacted,
		}
		return dispatch.NewDocumentResultFrom(&view)
	}
}

// @note #blob-20261029-006 issue : overwrite=false is check-then-put, so concurrent uploads to one key silently overwrite each other
// @status resolved
// @priority medium
// @tags #blobs #correctness
// @author claude
// @see #blob-20261029-002
//
// ensureKeyWritable does Head, and the caller then does Put/PutCustom. Two requests that both see NOT_FOUND both succeed, the later one wins and neither receives ALREADY_EXISTS. The same applies at begin and again at complete (the repeated check narrows nothing). The contract "overwrite=false never replaces an existing blob" is therefore advisory under concurrency. Not exercised.
// Fix: an atomic put-if-absent (or a per-key lock) in the store / blobs library. Complete-time behaviour is in #blob-20261029-002.
//
// Resolved 2026-12-14: store/locks.go adds a striped per-(namespace,key) lock
// and store.Service.PutIfAbsent holds it across Head+Put, returning the new
// KeyAlreadyExistsError (mapped to ALREADY_EXISTS) to losers. The direct
// upload path and complete-time write use PutIfAbsent when overwrite is false;
// begin keeps the cheap advisory Head for early failure. Covered by
// TestPutIfAbsentHasOneWinner and the upload/complete tests in
// core/system/blobs.

// ensureKeyWritable enforces overwrite protection: unless overwrite is true,
// an existing key rejects the write with runtime.ErrAlreadyExists.
func ensureKeyWritable(ctx context.Context, svc blobutil.BlobStore, nsID, key string, overwrite bool) error {
	if key == "" {
		return common.NewSystemError("VALIDATION_ERROR", "blob key is required")
	}
	if overwrite {
		return nil
	}
	_, err := svc.Namespace(nsID).Head(ctx, key)
	if err == nil {
		return runtime.ErrAlreadyExists.WithCause(fmt.Errorf("blob key %q already exists", key))
	}
	var notFound *bserrors.NotFoundError
	if errors.As(err, &notFound) {
		return nil
	}
	return mapBlobError(err)
}

// blobMetaView maps store metadata into its typed wire shape, rendering
// timestamps as RFC3339 strings and omitting an untouched UpdatedAt.
func blobMetaView(m *blobutil.BlobMeta) BlobMetaView {
	view := BlobMetaView{
		Key:         m.Key,
		NamespaceID: m.NamespaceID,
		ContentType: m.ContentType,
		Size:        m.Size,
		CreatedAt:   m.CreatedAt.Format(time.RFC3339Nano),
		Custom:      m.Custom,
		ETag:        m.ETag,
	}
	if !m.UpdatedAt.IsZero() {
		updated := m.UpdatedAt.Format(time.RFC3339Nano)
		view.UpdatedAt = &updated
	}
	return view
}

// @note #blob-20261029-012 todo : Inconsistent error model across blob operations
// @status resolved
// @priority medium
// @tags #blobs #errors #ergonomics
// @author claude
// @see #blob-20261029-025
//
// mapBlobError covers head, upload, download, update, delete, rename, stats, verify and compact, but list, namespace create/delete and begin wrap with fmt.Errorf (untyped, surfaced as an internal error), and the NamespacedDispatcher hydrator does the same for an unknown namespace. A mistyped namespace is therefore not NOT_FOUND, and the client's read(), which returns undefined only on code NOT_FOUND, throws instead.
// Similar failures use different codes: VALIDATION_ERROR for bad parameters, INVALID_REQUEST for staging size/checksum/alignment problems. Some responses are ad hoc: rename answers {message: "renamed"} and verify {message: "ok"} with no declared output schema, so clients discard them, and verify offers no per-blob report (a CORRUPTION error is the only detail).
// Fix: one mapper for blobs, staging and the hydrator, a short code table in docs/guide/blobs.md, and structured outputs (rename returns the BlobMeta, verify returns a report). Client side: #blob-20261029-025.
//
// Resolved 2026-12-14: store/errors.go MapError is the single mapper (blobs
// errors, staging errors, KeyAlreadyExistsError, preserved SystemErrors) and
// is used by every handler, the staging manager and the hydrator; an unknown
// namespace is NOT_FOUND with operation ResolveBlobNamespace. Rename returns
// the new BlobMeta (with an overwrite modifier) and verify returns a
// NamespaceVerifyDocument {namespace_id, ok, message}; both are declared in
// registrations and the TS client. BlobMeta gained a content-hash ETag. The
// code table is in docs/guide/blobs.md and the transport maps
// NAMESPACE_NOT_EMPTY to 409 and QUOTA_EXCEEDED to 413. Covered by
// store/errors_test.go, the rename/verify tests, and the hydrator tests in
// store/dispatcher_test.go.

func mapBlobError(err error) error {
	return blobutil.MapError(err)
}

// @note #blob-20261029-013 issue : blobOps, the static registrations and the dispatcher rewrite disagree
// @priority low
// @tags #blobs #cruft
// @author claude
//
// blobOps seeds a binding for "admin" but RegisterBlobHandlers registers no admin handler, so that binding is dead. "compact" has no per-namespace op at all. The NamespacedDispatcher rewrites only the system:blobs:blob: prefix, so system:blobs:namespace:stats|verify|compact (static, rule=root) appear never to consult the per-namespace stats/verify bindings that SeedNamespaceBindings creates; a non-root user granted <ns>:stats could not use the client's stats() (from reading, not exercised). compact is also registered with intent=create although it is a maintenance operation, and every binding is seeded as "root", so each grant is a manual policy edit.
// Fix: make one op table the source of truth for registrations, bindings and rewrites.

type BlobOp struct {
	Suffix, RuleKey, Desc string
}

var blobOps = []BlobOp{
	{"list", "root", "List blobs"},
	{"head", "root", "Get blob metadata"},
	{"upload", "root", "Upload a blob"},
	{"download", "root", "Download a blob"},
	{"delete", "root", "Delete a blob"},
	{"update", "root", "Update blob metadata"},
	{"rename", "root", "Rename a blob"},
	{"stats", "root", "Get namespace stats"},
	{"verify", "root", "Verify namespace integrity"},
	{"begin", "root", "Begin a resumable blob upload"},
	{"chunk", "root", "Upload a chunk of a resumable blob upload"},
	{"complete", "root", "Complete a resumable blob upload"},
	{"progress", "root", "Report progress of a resumable blob upload"},
	{"abort", "root", "Abort a resumable blob upload"},
	{"admin", "root", "Administer blob namespace"},
}

func BlobOps() []BlobOp { return blobOps }

func SeedNamespaceBindings(ctx context.Context, policyOp abstract.BindingPolicyStore, nsID string, public bool) error {
	for _, op := range blobOps {
		opName := "system:blobs:" + nsID + ":" + op.Suffix
		if err := policyOp.EnsureBinding(ctx, opName, namespaceRuleKey(op, public)); err != nil {
			return common.SystemErrorFrom(err).
				WithOperation("SeedNamespaceBindings").
				WithPath(opName)
		}
	}
	if err := policyOp.ReloadPolicies(ctx); err != nil {
		return common.SystemErrorFrom(err).
			WithOperation("SeedNamespaceBindings").
			WithPath(nsID)
	}
	return nil
}

// namespaceRuleKey is the policy rule for one per-namespace operation. A
// public namespace exposes downloads to anonymous callers through the
// built-in "public" rule; every write and management operation stays root.
func namespaceRuleKey(op BlobOp, public bool) string {
	if public && op.Suffix == "download" {
		return "public"
	}
	return op.RuleKey
}

func RegisterBlobHandlers(registry abstract.Registry, svc blobutil.BlobStore, mgr *staging.Manager, nsID string) error {
	entries := []struct {
		suffix  string
		handler abstract.MessageHandler
	}{
		{"list", NewListBlobsHandler(svc)},
		{"head", NewHeadBlobHandler(svc)},
		{"upload", NewUploadBlobHandler(svc)},
		{"download", NewDownloadBlobHandler(svc)},
		{"delete", NewDeleteBlobHandler(svc)},
		{"update", NewUpdateBlobHandler(svc)},
		{"rename", NewRenameBlobHandler(svc)},
		{"stats", NewStatsNamespaceHandler(svc)},
		{"verify", NewVerifyNamespaceHandler(svc)},
		{"begin", NewBeginUploadHandler(svc, mgr)},
		{"chunk", NewUploadChunkHandler(svc, mgr)},
		{"complete", NewCompleteUploadHandler(svc, mgr)},
		{"progress", NewProgressUploadHandler(svc, mgr)},
		{"abort", NewAbortUploadHandler(svc, mgr)},
	}
	for _, e := range entries {
		name := "system:blobs:" + nsID + ":" + e.suffix
		if err := registry.RegisterHandler(name, e.handler, abstract.HandlerInfo{
			Name:        name,
			Description: fmt.Sprintf("%s in namespace %q", blobOpDesc(e.suffix), nsID),
			Enabled:     true,
		}); err != nil {
			return fmt.Errorf("register %s: %w", name, err)
		}
	}
	return nil
}

func UnregisterBlobHandlers(registry abstract.Registry, nsID string) {
	for _, op := range blobOps {
		registry.DeleteHandler("system:blobs:" + nsID + ":" + op.Suffix)
	}
}

func blobOpDesc(suffix string) string {
	for _, op := range blobOps {
		if op.Suffix == suffix {
			return op.Desc
		}
	}
	return suffix
}
