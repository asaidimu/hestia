package blobs_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"go.uber.org/zap"

	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/internal/testutil"
	runtimecontext "github.com/asaidimu/hestia/core/runtime/context"
	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
	"github.com/asaidimu/hestia/core/system/blobs"
	blobutil "github.com/asaidimu/hestia/core/system/blobs/store"
)

// newStagingStore builds a real blob store (index + staging + bindings) in a
// temp dir with one namespace.
func newStagingStore(t *testing.T, ns string) *blobutil.Service {
	t.Helper()
	svc, err := blobutil.NewService(t.TempDir(), zap.NewNop())
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	if err := svc.CreateNamespace(context.Background(), ns, ns); err != nil {
		t.Fatalf("CreateNamespace(%s): %v", ns, err)
	}
	return svc
}

func principalCtx(userID string) context.Context {
	return runtimecontext.ContextWithClaims(context.Background(), &abstract.Claims{UserID: userID})
}

func beginUpload(t *testing.T, svc *blobutil.Service, ctx context.Context, ns, key string, size int64, overwrite bool) string {
	t.Helper()
	h := blobs.NewBeginUploadHandler(svc, svc.Staging())
	input := fmt.Sprintf(`{
		"arguments": {"ns": %q},
		"modifiers": {"overwrite": %q},
		"payload": {"key": %q, "size": %d, "content_type": "text/plain"}
	}`, ns, fmt.Sprintf("%t", overwrite), key, size)

	res, err := h(ctx, testMessage{ctx: ctx, input: testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.BlobBeginInput]("input", true), input)})
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	sid, _ := res.Document.GetString("session_id")
	if sid == "" {
		t.Fatalf("begin: missing session_id, doc=%v", res.Document.ToMap())
	}
	return sid
}

func writeChunk(t *testing.T, svc *blobutil.Service, ctx context.Context, ns, sessionID string, offset int64, body string) error {
	t.Helper()
	h := blobs.NewUploadChunkHandler(svc, svc.Staging())
	input := fmt.Sprintf(`{
		"arguments": {"ns": %q},
		"context": {"session_id": %q, "offset": "%d"},
		"payload": %q
	}`, ns, sessionID, offset, body)

	_, err := h(ctx, testMessage{ctx: ctx, input: testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.BlobChunkInput]("input", true), input)})
	return err
}

func completeUpload(t *testing.T, svc *blobutil.Service, ctx context.Context, ns, sessionID string) error {
	t.Helper()
	h := blobs.NewCompleteUploadHandler(svc, svc.Staging())
	input := fmt.Sprintf(`{"arguments": {"ns": %q}, "context": {"session_id": %q}}`, ns, sessionID)
	_, err := h(ctx, testMessage{ctx: ctx, input: testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.BlobCompleteInput]("input", true), input)})
	return err
}

func TestCompleteUploadUsesBeginOverwrite(t *testing.T) {
	ctx := principalCtx("user-1")
	svc := newStagingStore(t, "ns1")
	if _, err := svc.Namespace("ns1").Put(ctx, "existing.bin", "text/plain", strings.NewReader("old")); err != nil {
		t.Fatalf("seed blob: %v", err)
	}

	// begin authorised overwrite=true; the complete call repeats no modifier.
	sid := beginUpload(t, svc, ctx, "ns1", "existing.bin", 3, true)
	if err := writeChunk(t, svc, ctx, "ns1", sid, 0, "bmV3"); err != nil {
		t.Fatalf("chunk: %v", err)
	}
	if err := completeUpload(t, svc, ctx, "ns1", sid); err != nil {
		t.Fatalf("complete should honour begin's overwrite=true: %v", err)
	}

	rc, err := svc.Namespace("ns1").Get(ctx, "existing.bin")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer rc.Close()
	buf := make([]byte, 16)
	n, _ := rc.Read(buf)
	if string(buf[:n]) != "new" {
		t.Fatalf("content = %q, want new", buf[:n])
	}
}

func TestCompleteUploadConflictKeepsSession(t *testing.T) {
	ctx := principalCtx("user-1")
	svc := newStagingStore(t, "ns1")

	sid := beginUpload(t, svc, ctx, "ns1", "later.bin", 3, false)
	if err := writeChunk(t, svc, ctx, "ns1", sid, 0, "bmV3"); err != nil {
		t.Fatalf("chunk: %v", err)
	}

	// The key appears after begin, so complete must fail without destroying
	// the uploaded bytes.
	if _, err := svc.Namespace("ns1").Put(ctx, "later.bin", "text/plain", strings.NewReader("old")); err != nil {
		t.Fatalf("seed blob: %v", err)
	}
	err := completeUpload(t, svc, ctx, "ns1", sid)
	if err == nil {
		t.Fatal("expected complete to fail with ALREADY_EXISTS")
	}
	if code := common.SystemErrorFrom(err).Code; code != "ALREADY_EXISTS" {
		t.Fatalf("code = %q, want ALREADY_EXISTS (err: %v)", code, err)
	}

	// Session and bindings must survive so the caller can retry or rename.
	progress := blobs.NewProgressUploadHandler(svc, svc.Staging())
	res, err := progress(ctx, testMessage{ctx: ctx, input: testutil.InputDoc(t,
		dispatch.SchemaFromTypeWithTag[blobs.BlobProgressInput]("input", true),
		fmt.Sprintf(`{"arguments": {"ns": "ns1"}, "modifiers": {"session_id": %q}}`, sid))})
	if err != nil {
		t.Fatalf("progress after conflict: %v", err)
	}
	totalAny, _ := res.Document.Get("total")
	total, _ := totalAny.(int64)
	if total != 3 {
		t.Fatalf("expected staged bytes to survive, total=%v", totalAny)
	}
}

func TestStagingRejectsCrossNamespaceSession(t *testing.T) {
	ctx := principalCtx("user-1")
	svc := newStagingStore(t, "ns1")
	if err := svc.CreateNamespace(context.Background(), "ns2", "ns2"); err != nil {
		t.Fatalf("CreateNamespace(ns2): %v", err)
	}

	sid := beginUpload(t, svc, ctx, "ns1", "cross.bin", 3, true)

	err := writeChunk(t, svc, ctx, "ns2", sid, 0, "bmV3")
	if err == nil {
		t.Fatal("expected chunk in another namespace to be rejected")
	}
	if code := common.SystemErrorFrom(err).Code; code != "NOT_FOUND" {
		t.Fatalf("chunk code = %q, want NOT_FOUND (err: %v)", code, err)
	}
	if err := completeUpload(t, svc, ctx, "ns2", sid); err == nil {
		t.Fatal("expected complete in another namespace to be rejected")
	}

	// The same session still works in its own namespace.
	if err := writeChunk(t, svc, ctx, "ns1", sid, 0, "bmV3"); err != nil {
		t.Fatalf("chunk in owning namespace: %v", err)
	}
}

func TestStagingRejectsOtherPrincipal(t *testing.T) {
	owner := principalCtx("user-1")
	other := principalCtx("user-2")
	svc := newStagingStore(t, "ns1")

	sid := beginUpload(t, svc, owner, "ns1", "owned.bin", 3, true)

	err := writeChunk(t, svc, other, "ns1", sid, 0, "bmV3")
	if err == nil {
		t.Fatal("expected chunk from another principal to be rejected")
	}
	if code := common.SystemErrorFrom(err).Code; code != "NOT_FOUND" {
		t.Fatalf("code = %q, want NOT_FOUND (err: %v)", code, err)
	}
}

func TestZeroByteResumableUploadRejected(t *testing.T) {
	ctx := principalCtx("user-1")
	svc := newStagingStore(t, "ns1")

	h := blobs.NewBeginUploadHandler(svc, svc.Staging())
	input := `{
		"arguments": {"ns": "ns1"},
		"payload": {"key": "empty.bin", "size": 0, "content_type": "text/plain"}
	}`
	_, err := h(ctx, testMessage{ctx: ctx, input: testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.BlobBeginInput]("input", true), input)})
	if err == nil {
		t.Fatal("expected a zero-byte begin to be rejected")
	}
	if code := common.SystemErrorFrom(err).Code; code != "ZERO_BYTE_BLOB_INVALID" {
		t.Fatalf("code = %q, want ZERO_BYTE_BLOB_INVALID (err: %v)", code, err)
	}
}
