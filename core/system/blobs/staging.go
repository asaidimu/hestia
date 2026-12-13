package blobs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/asaidimu/blobs/staging"

	"github.com/asaidimu/go-anansi/v8/core/common"

	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/runtime"
	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
	blobutil "github.com/asaidimu/hestia/core/system/blobs/store"
)

// @note #blob-20261029-015 todo : Server limits are hard-coded and not discoverable by clients
// @priority low
// @tags #blobs #config #ergonomics
// @author claude
// @see #blob-20261029-018
//
// maxDirectUploadBytes (16 MiB), the default and maximum block sizes, and the idle-session reaper window (store/service.go: StartReaper(5 min, 6 h)) are constants. The TS client hard-codes DEFAULT_DIRECT_THRESHOLD = 16 MiB and an 8 MiB block size to match, and a threshold set above the server limit fails with VALIDATION_ERROR. After a session is reaped, progress() answers NOT_FOUND and ResumableUpload.run() ends in "error" with no attempt to begin a fresh session.
// Proposal: make the limits configuration, return them from begin (or a small capabilities route), and let the client restart on a NOT_FOUND session while the File is still available. See #blob-20261029-018 for the client's direct-path handling.

const (
	// defaultUploadBlockSize is used when the client does not request a specific
	// block size in the begin request. It balances per-chunk HTTP overhead
	// against the cost of re-uploading a chunk after a dropped connection.
	defaultUploadBlockSize = 8 << 20 // 8 MiB

	// maxUploadChunkBytes bounds a single chunk request body. Set above
	// defaultUploadBlockSize so a client-supplied custom block size still has
	// headroom.
	maxUploadChunkBytes = 256 << 20 // 256 MiB

	// maxDirectUploadBytes bounds the single-shot upload handler. Larger blobs
	// must use the resumable (staged) upload protocol.
	maxDirectUploadBytes = 16 << 20 // 16 MiB
)

// NewBeginUploadHandler starts a resumable upload session. The key is chosen
// by the caller and must not already exist unless ?overwrite=true.
func NewBeginUploadHandler(svc blobutil.BlobStore, mgr *staging.Manager) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		var input BlobBeginInput
		if err := msg.Input().BindToTag(&input, "input"); err != nil {
			return nil, err
		}
		msg.Input().Release()

		if input.NS == "" {
			return nil, common.NewSystemError("VALIDATION_ERROR", "arguments.ns is required")
		}
		key := input.Key
		if key == "" {
			return nil, common.NewSystemError("VALIDATION_ERROR", "payload.key is required")
		}
		size := input.Size
		if size <= 0 {
			return nil, common.NewSystemError("VALIDATION_ERROR", "payload.size must be greater than 0")
		}
		contentType := input.ContentType

		blockSize := input.BlockSize
		if blockSize < 0 || blockSize > size {
			return nil, common.NewSystemError("VALIDATION_ERROR", "payload.block_size must be between 0 and the file size")
		}

		bindings := svc.Bindings()
		if bindings == nil {
			return nil, common.NewSystemError("BLOBS_MISCONFIGURED", "staging bindings are not configured")
		}

		overwrite := input.Overwrite == "true"
		if err := ensureKeyWritable(ctx, svc, input.NS, key, overwrite); err != nil {
			return nil, err
		}

		if blockSize == 0 {
			blockSize = defaultUploadBlockSize
			if blockSize > size {
				blockSize = size
			}
		}

		sess, err := mgr.Begin(ctx, input.NS, key, staging.BeginOptions{
			ContentType:  contentType,
			ExpectedSize: size,
			BlockSize:    blockSize,
		})
		if err != nil {
			return nil, fmt.Errorf("begin upload: %w", err)
		}

		// Record who was authorised for what before handing the session id
		// out. Failing here discards the session: an unbound session could
		// never be completed (fail closed).
		if err := bindings.Put(blobutil.StageBinding{
			SessionID: sess.ID,
			Namespace: input.NS,
			Key:       key,
			Principal: runtime.GetUserID(ctx),
			Overwrite: overwrite,
		}); err != nil {
			_ = mgr.Abort(sess.ID)
			return nil, err
		}

		return dispatch.NewDocumentResultFrom(&UploadBeginDocument{
			SessionID: sess.ID,
			Key:       sess.Key,
			Offset:    sess.Offset,
			BlockSize: blockSize,
		})
	}
}

// stageBinding resolves and authorises a resumable session for the caller.
// A session id begun in another namespace, or by another principal, is
// reported as NOT_FOUND so a guessed id reveals nothing about where it
// belongs.
func stageBinding(svc blobutil.BlobStore, ctx context.Context, nsID, sessionID string) (blobutil.StageBinding, error) {
	bindings := svc.Bindings()
	if bindings == nil {
		return blobutil.StageBinding{}, common.NewSystemError("BLOBS_MISCONFIGURED", "staging bindings are not configured")
	}
	b, err := bindings.Get(sessionID)
	if err != nil {
		if errors.Is(err, blobutil.ErrStageBindingNotFound) {
			return blobutil.StageBinding{}, runtime.ErrNotFound.WithCause(err)
		}
		return blobutil.StageBinding{}, err
	}
	if b.Namespace != nsID || b.Principal != runtime.GetUserID(ctx) {
		return blobutil.StageBinding{}, runtime.ErrNotFound.
			WithMessagef("upload session %q not found", sessionID)
	}
	return b, nil
}

// NewUploadChunkHandler writes a chunk of a staged upload. The chunk's raw
// bytes are the request payload; its logical offset and optional integrity
// check travel as headers.
func NewUploadChunkHandler(svc blobutil.BlobStore, mgr *staging.Manager) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		var input BlobChunkInput
		if err := msg.Input().BindToTag(&input, "input"); err != nil {
			return nil, err
		}
		payload := append([]byte(nil), input.Payload...)
		msg.Input().Release()

		sessionID := input.SessionID
		if sessionID == "" {
			return nil, common.NewSystemError("VALIDATION_ERROR", "X-Session-ID header is required")
		}
		if _, err := stageBinding(svc, ctx, input.NS, sessionID); err != nil {
			return nil, err
		}
		offset, err := strconv.ParseInt(input.Offset, 10, 64)
		if err != nil || offset < 0 {
			return nil, common.NewSystemError("VALIDATION_ERROR", "X-Offset header must be a non-negative integer")
		}

		if len(payload) == 0 {
			return nil, common.NewSystemError("VALIDATION_ERROR", "chunk request body is required")
		}
		if len(payload) > maxUploadChunkBytes {
			return nil, common.NewSystemError("VALIDATION_ERROR",
				fmt.Sprintf("chunk exceeds %d byte limit", maxUploadChunkBytes))
		}

		total, err := mgr.WriteChunk(ctx, sessionID, offset, bytes.NewReader(payload), input.SHA256)
		if err != nil {
			if errors.Is(err, staging.ErrSessionNotFound) || errors.Is(err, staging.ErrInvalidSessionID) {
				// The session was reaped or aborted elsewhere; drop the
				// orphaned binding so the id cannot be revived by a reuse.
				_ = svc.Bindings().Delete(sessionID)
			}
			return nil, mapStagingError(err)
		}

		return dispatch.NewDocumentResultFrom(&UploadChunkDocument{Total: total})
	}
}

// @note #blob-20261029-001 issue : Upload sessions are not bound to the authorised namespace or to the principal that began them
// @status resolved
// @priority high
// @tags #blobs #security #authz
// @author claude
// @assignee opencode
// @see #blob-20261029-002
//
// Policy is resolved from arguments.ns (the NamespacedDispatcher rewrites system:blobs:blob:* to system:blobs:<ns>:*), but chunk, progress, abort and complete act on the session id alone. complete finalises into cu.NamespaceID/cu.Key, the others never compare the session's namespace with input.NS, and nothing records which principal ran begin. A caller allowed to complete (or abort, or write chunks) in namespace A can name a session id begun in namespace B, so the session id is the only capability. Not exercised by a test; verify before fixing.
// Fix: store namespace (and principal) on the session at begin and reject any mismatch with NOT_FOUND, so a wrong id leaks nothing. See #blob-20261029-002 for the other complete-time hazard.
// Resolved: begin writes a StageBinding {namespace, key, principal, overwrite} to a Hestia-owned JSON sidecar (<dataDir>/stage-bindings, see core/system/blobs/store/bindings.go). Every staging handler resolves that binding before touching the session and answers NOT_FOUND on namespace or principal mismatch; complete additionally cross-checks cu.NamespaceID/cu.Key. Bindings are deleted on complete/abort and when the staging session is already gone. Covered by TestStagingRejectsCrossNamespaceSession and TestStagingRejectsOtherPrincipal.

// @note #blob-20261029-002 issue : complete without overwrite aborts the finished session and discards every uploaded byte
// @status resolved
// @priority high
// @tags #blobs #data-loss
// @author claude
// @assignee opencode
// @see #blob-20261029-001
// @see #blob-20261029-016
//
// overwrite is a per-call modifier at begin AND at complete, and the session does not remember it. If begin ran with overwrite=true and complete omits it (or the key appeared in the meantime), ensureKeyWritable fails and this handler calls mgr.Abort(sessionID), deleting a possibly multi-GiB upload because of a flag mismatch.
// Fix: persist overwrite on the session at begin and ignore the complete-time value; on ALREADY_EXISTS at complete leave the session intact so the caller can retry or rename. The client side of the same hazard is #blob-20261029-016.
// Resolved: the binding records begin's overwrite decision and complete ignores the complete-time modifier. On ALREADY_EXISTS complete returns the error without aborting, so the session, bytes and binding survive for a retry or rename. Covered by TestCompleteUploadUsesBeginOverwrite and TestCompleteUploadConflictKeepsSession; the client side is fixed under #blob-20261029-016.

// NewCompleteUploadHandler finalizes a staged upload and streams it straight
// into the blob store's chunking pipeline in a single pass.
func NewCompleteUploadHandler(svc blobutil.BlobStore, mgr *staging.Manager) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		var input BlobCompleteInput
		if err := msg.Input().BindToTag(&input, "input"); err != nil {
			return nil, err
		}
		msg.Input().Release()

		sessionID := input.SessionID
		if sessionID == "" {
			return nil, common.NewSystemError("VALIDATION_ERROR", "X-Session-ID header is required")
		}

		// The overwrite decision and target are the ones authorised at begin;
		// a modifier repeated at complete is ignored. See #blob-20261029-002.
		binding, err := stageBinding(svc, ctx, input.NS, sessionID)
		if err != nil {
			return nil, err
		}

		cu, err := mgr.Complete(ctx, sessionID)
		if err != nil {
			return nil, mapStagingError(err)
		}
		defer cu.Close()

		if cu.NamespaceID != binding.Namespace || cu.Key != binding.Key {
			return nil, runtime.ErrNotFound.
				WithMessagef("upload session %q does not match its recorded target", sessionID)
		}

		if !binding.Overwrite {
			if err := ensureKeyWritable(ctx, svc, binding.Namespace, binding.Key, false); err != nil {
				// Deliberately keep the session and its bytes: the caller can
				// retry (e.g. after renaming or choosing overwrite at begin)
				// instead of losing a possibly multi-GiB upload to a flag
				// mismatch.
				return nil, err
			}
		}

		meta, err := svc.Namespace(binding.Namespace).PutCustom(ctx, binding.Key, cu.ContentType, cu, cu.Custom)
		if err != nil {
			return nil, mapBlobError(err)
		}
		cu.Finalize()
		_ = svc.Bindings().Delete(sessionID)

		view := blobMetaView(meta)
		return dispatch.NewDocumentResultFrom(&view)
	}
}

// NewProgressUploadHandler reports which byte ranges have already been
// received for a session, so an interrupted upload can resume.
func NewProgressUploadHandler(svc blobutil.BlobStore, mgr *staging.Manager) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		var input BlobProgressInput
		if err := msg.Input().BindToTag(&input, "input"); err != nil {
			return nil, err
		}
		msg.Input().Release()

		sessionID := input.SessionID
		if sessionID == "" {
			return nil, common.NewSystemError("VALIDATION_ERROR", "?session_id= query parameter is required")
		}
		if _, err := stageBinding(svc, ctx, input.NS, sessionID); err != nil {
			return nil, err
		}

		ranges, err := mgr.Ranges(sessionID)
		if err != nil {
			return nil, mapStagingError(err)
		}
		blockSize, _ := mgr.BlockSize(sessionID)
		expectedSize, _ := mgr.ExpectedSize(sessionID)

		items := make([]ByteRange, len(ranges))
		var total int64
		for i, r := range ranges {
			items[i] = ByteRange{Start: r.Start, End: r.End}
			total += r.End - r.Start
		}

		return dispatch.NewDocumentResultFrom(&UploadProgressDocument{
			Total:        total,
			Ranges:       items,
			BlockSize:    blockSize,
			ExpectedSize: expectedSize,
		})
	}
}

// NewAbortUploadHandler discards a staged upload's data and metadata.
func NewAbortUploadHandler(svc blobutil.BlobStore, mgr *staging.Manager) abstract.MessageHandler {
	return func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
		var input BlobAbortInput
		if err := msg.Input().BindToTag(&input, "input"); err != nil {
			return nil, err
		}
		msg.Input().Release()

		sessionID := input.SessionID
		if sessionID == "" {
			return nil, common.NewSystemError("VALIDATION_ERROR", "X-Session-ID header is required")
		}
		if _, err := stageBinding(svc, ctx, input.NS, sessionID); err != nil {
			return nil, err
		}
		if err := mgr.Abort(sessionID); err != nil {
			if errors.Is(err, staging.ErrSessionNotFound) || errors.Is(err, staging.ErrInvalidSessionID) {
				_ = svc.Bindings().Delete(sessionID)
			}
			return nil, mapStagingError(err)
		}
		_ = svc.Bindings().Delete(sessionID)
		return &abstract.Result{}, nil
	}
}

func mapStagingError(err error) error {
	switch {
	case errors.Is(err, staging.ErrSessionNotFound),
		errors.Is(err, staging.ErrInvalidSessionID):
		return runtime.ErrNotFound.WithCause(err)
	case errors.Is(err, staging.ErrSizeMismatch),
		errors.Is(err, staging.ErrIncompleteUpload),
		errors.Is(err, staging.ErrBlockAlignment),
		errors.Is(err, staging.ErrPieceCountMismatch),
		errors.Is(err, staging.ErrPieceHashMismatch),
		errors.Is(err, staging.ErrChecksumMismatch):
		return common.NewSystemError("INVALID_REQUEST", err.Error()).WithCause(err)
	default:
		return fmt.Errorf("staging: %w", err)
	}
}
