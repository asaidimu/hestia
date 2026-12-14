package blobs_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	bserrors "github.com/asaidimu/blobs/errors"
	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/data"
	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/internal/testutil"
	runtimecontext "github.com/asaidimu/hestia/core/runtime/context"
	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
	"github.com/asaidimu/hestia/core/system/blobs"
	blobutil "github.com/asaidimu/hestia/core/system/blobs/store"
	"go.uber.org/zap"
)

func TestMain(m *testing.M) {
	_ = data.ConfigureDocumentFactory(data.DocumentFactoryConfig{}, zap.NewNop())
	m.Run()
}

// ── mocks ────────────────────────────────────────────────────────────────────

type mockBlobNamespace struct {
	blobutil.BlobNamespace
	headErr    error
	headMeta   *blobutil.BlobMeta
	absent     map[string]bool // keys Head reports NOT_FOUND; Rename removes the target
	getErr     error
	getData    []byte
	nonSeeking bool
	listErr    error
	listRes    []blobutil.BlobMeta
	renameErr  error
	statsRes   *blobutil.NamespaceStats
	statsErr   error
	compactRes *blobutil.CompactResult
	compactErr error
	verifyErr  error
}

func (m mockBlobNamespace) Head(_ context.Context, key string) (*blobutil.BlobMeta, error) {
	if m.absent != nil && m.absent[key] {
		return nil, &bserrors.NotFoundError{NamespaceID: "test-ns", Key: key}
	}
	if m.headErr != nil {
		return nil, m.headErr
	}
	if m.headMeta != nil {
		return m.headMeta, nil
	}
	return &blobutil.BlobMeta{Key: key, NamespaceID: "test-ns", ContentType: "text/plain", Size: int64(len(m.getData))}, nil
}

// seekableReadCloser keeps bytes.Reader's Seek method visible. io.NopCloser
// would hide it and silently force every test down the discard fallback.
type seekableReadCloser struct{ *bytes.Reader }

func (seekableReadCloser) Close() error { return nil }

// nonSeekingReader hides io.Seeker so the download handler's discard fallback
// is exercised as well as the seek path.
type nonSeekingReader struct{ io.Reader }

func (m mockBlobNamespace) Get(_ context.Context, _ string) (io.ReadCloser, error) {
	if m.getErr != nil {
		return nil, m.getErr
	}
	if m.nonSeeking {
		return io.NopCloser(nonSeekingReader{bytes.NewReader(m.getData)}), nil
	}
	return seekableReadCloser{bytes.NewReader(m.getData)}, nil
}

func (m mockBlobNamespace) List(_ context.Context, _ string, _ int) ([]blobutil.BlobMeta, error) {
	return m.listRes, m.listErr
}

func (m mockBlobNamespace) Put(_ context.Context, key, contentType string, r io.Reader) (*blobutil.BlobMeta, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if contentType == "" {
		contentType = "text/plain"
	}
	return &blobutil.BlobMeta{Key: key, NamespaceID: "test-ns", ContentType: contentType, Size: int64(len(data))}, nil
}

func (m mockBlobNamespace) PutCustom(ctx context.Context, key, contentType string, r io.Reader, _ map[string]string) (*blobutil.BlobMeta, error) {
	return m.Put(ctx, key, contentType, r)
}

// PutIfAbsent mirrors the store's contract: write only when Head reports
// NOT_FOUND for the key.
func (m mockBlobNamespace) PutIfAbsent(ctx context.Context, key, contentType string, r io.Reader, _ map[string]string) (*blobutil.BlobMeta, error) {
	if _, err := m.Head(ctx, key); err == nil {
		return nil, &blobutil.KeyAlreadyExistsError{NamespaceID: "test-ns", Key: key}
	} else {
		var notFound *bserrors.NotFoundError
		if !errors.As(err, &notFound) {
			return nil, err
		}
	}
	return m.Put(ctx, key, contentType, r)
}

func (m mockBlobNamespace) UpdateMetadata(_ context.Context, key string, custom map[string]string) (*blobutil.BlobMeta, error) {
	return &blobutil.BlobMeta{Key: key, NamespaceID: "test-ns", ContentType: "text/plain", Custom: custom}, nil
}

func (m mockBlobNamespace) Rename(_ context.Context, _, newKey string) error {
	if m.renameErr != nil {
		return m.renameErr
	}
	delete(m.absent, newKey)
	return nil
}

func (m mockBlobNamespace) Stats(_ context.Context) (*blobutil.NamespaceStats, error) {
	return m.statsRes, m.statsErr
}

func (m mockBlobNamespace) Compact(_ context.Context) (*blobutil.CompactResult, error) {
	return m.compactRes, m.compactErr
}

func (m mockBlobNamespace) Verify(_ context.Context) error {
	return m.verifyErr
}

type mockBlobStore struct {
	blobutil.BlobStore
	ns           mockBlobNamespace
	namespaceErr error
	bindings     *blobutil.StageBindings
}

func (m mockBlobStore) Namespace(_ string) blobutil.BlobNamespace {
	return m.ns
}

func (m mockBlobStore) Bindings() *blobutil.StageBindings {
	return m.bindings
}

type testMessage struct {
	ctx   context.Context
	input data.Documenter
}

func (m testMessage) ID() string                               { return "" }
func (m testMessage) Name() string                             { return "" }
func (m testMessage) Context() context.Context                 { return m.ctx }
func (m testMessage) Input() data.Documenter                   { return m.input }
func (m testMessage) InputChannel() <-chan abstract.StreamItem { return nil }
func (m testMessage) BlobInputChannel() <-chan abstract.Blob   { return nil }
func (m testMessage) TenantID() string                         { return "" }
func (m testMessage) TraceID() string                          { return "" }
func (m testMessage) RequestID() string                        { return "" }
func (m testMessage) SourceIP() string                         { return "" }
func (m testMessage) UserAgent() string                        { return "" }
func (m testMessage) ResourceID() string                       { return "" }
func (m testMessage) SessionID() string                        { return "" }

// ── tests ────────────────────────────────────────────────────────────────────

func TestPolicyBindings(t *testing.T) {
	bindings := blobs.Policies()
	if len(bindings) == 0 {
		t.Fatal("Policies() returned empty slice")
	}

	expected := map[string]string{
		"system:blobs:namespace:list":        "root",
		"system:blobs:namespace:create":      "root",
		"system:blobs:namespace:delete":      "root",
		"system:blobs:namespace:stats":       "root",
		"system:blobs:namespace:verify":      "root",
		"system:blobs:namespace:compact":     "root",
		"system:blobs:namespace:compact:all": "public",
		"system:blobs:blob:list":             "root",
		"system:blobs:blob:head":             "root",
		"system:blobs:blob:upload":           "root",
		"system:blobs:blob:download":         "root",
		"system:blobs:blob:delete":           "root",
		"system:blobs:blob:update":           "root",
		"system:blobs:blob:rename":           "root",
		"system:blobs:blob:begin":            "root",
		"system:blobs:blob:chunk":            "root",
		"system:blobs:blob:complete":         "root",
		"system:blobs:blob:progress":         "root",
		"system:blobs:blob:abort":            "root",
	}

	if len(bindings) != len(expected) {
		t.Errorf("got %d bindings, want %d", len(bindings), len(expected))
	}

	for _, b := range bindings {
		want, ok := expected[b.Name]
		if !ok {
			t.Errorf("unexpected binding %q", b.Name)
			continue
		}
		if b.RuleKey != want {
			t.Errorf("%s ruleKey = %q, want %q", b.Name, b.RuleKey, want)
		}
	}
}

func TestMapBlobError(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name string
		err  error
		code string
	}{
		{name: "not found", err: &bserrors.NotFoundError{NamespaceID: "ns", Key: "k"}, code: "NOT_FOUND"},
		{name: "already exists", err: &bserrors.AlreadyExistsError{NamespaceID: "ns"}, code: "ALREADY_EXISTS"},
		{name: "unknown", err: io.EOF, code: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.BlobKeyInput]("input", true), `{
				"arguments": {
					"ns":  "test-ns",
					"key": "test-key"
				}
			}`)
			store := mockBlobStore{ns: mockBlobNamespace{headErr: tt.err}}
			handler := blobs.NewHeadBlobHandler(store)
			msg := testMessage{ctx: ctx, input: input}

			_, err := handler(ctx, msg)
			if err == nil {
				t.Fatal("expected error, got nil")
			}

			if tt.code == "" {
				if !errors.Is(err, tt.err) {
					t.Errorf("expected error to wrap %v, got %v", tt.err, err)
				}
				return
			}

			var sysErr *common.SystemError
			if !errors.As(err, &sysErr) {
				t.Fatalf("expected *common.SystemError, got %T", err)
			}
			if sysErr.Code != tt.code {
				t.Errorf("Code = %q, want %q", sysErr.Code, tt.code)
			}
		})
	}
}

func TestListBlobsHandler(t *testing.T) {
	ctx := context.Background()

	store := mockBlobStore{
		ns: mockBlobNamespace{
			listRes: []blobutil.BlobMeta{
				{Key: "a.txt", NamespaceID: "ns1", ContentType: "text/plain", Size: 10},
			},
		},
	}
	handler := blobs.NewListBlobsHandler(store)
	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.BlobListInput]("input", true), `{
		"arguments": { "ns": "ns1" }
	}`)
	msg := testMessage{ctx: ctx, input: input}

	result, err := handler(ctx, msg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Document == nil {
		t.Fatal("expected non-nil Document")
	}

	raw, err := result.Document.Get("blobs")
	if err != nil {
		t.Fatalf("expected 'blobs' key: %v", err)
	}
	items, ok := raw.([]any)
	if !ok {
		t.Fatalf("expected []any, got %T", raw)
	}
	if len(items) != 1 {
		t.Fatalf("expected 1 blob, got %d", len(items))
	}
	first, ok := items[0].(map[string]any)
	if !ok {
		t.Fatalf("expected map entry, got %T", items[0])
	}
	if first["key"] != "a.txt" {
		t.Errorf("entry key = %v, want %q", first["key"], "a.txt")
	}
}

func TestUploadBlobHandler(t *testing.T) {
	ctx := context.Background()
	store := mockBlobStore{ns: mockBlobNamespace{
		headErr: &bserrors.NotFoundError{NamespaceID: "test-ns", Key: "a.txt"},
	}}
	handler := blobs.NewUploadBlobHandler(store)

	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.BlobUploadInput]("input", true), `{
		"arguments": {"ns": "test-ns", "key": "a.txt"},
		"context": {"content_type": "text/plain"},
		"payload": "aGVsbG8gd29ybGQ="
	}`)
	msg := testMessage{ctx: ctx, input: input}

	result, err := handler(ctx, msg)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if result == nil || result.Document == nil {
		t.Fatal("expected non-nil result document")
	}
	ct, _ := result.Document.GetString("content_type")
	if ct != "text/plain" {
		t.Errorf("content_type = %q, want %q", ct, "text/plain")
	}
	size, _ := result.Document.GetOr("size", int64(0)).(int64)
	if size != int64(len("hello world")) {
		t.Errorf("size = %d, want %d", size, len("hello world"))
	}
}

func TestUploadBlobHandlerRejectsExistingKey(t *testing.T) {
	ctx := context.Background()
	store := mockBlobStore{ns: mockBlobNamespace{}} // Head succeeds → key exists
	handler := blobs.NewUploadBlobHandler(store)

	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.BlobUploadInput]("input", true), `{
		"arguments": {"ns": "test-ns", "key": "a.txt"},
		"payload": "aGVsbG8gd29ybGQ="
	}`)

	_, err := handler(ctx, testMessage{ctx: ctx, input: input})
	if err == nil {
		t.Fatal("expected error for existing key without overwrite")
	}
	var sysErr *common.SystemError
	if !errors.As(err, &sysErr) || sysErr.Code != "ALREADY_EXISTS" {
		t.Errorf("expected ALREADY_EXISTS, got %v", err)
	}
}

func TestUploadBlobHandlerOverwriteAllowsExistingKey(t *testing.T) {
	ctx := context.Background()
	store := mockBlobStore{ns: mockBlobNamespace{}} // Head succeeds → key exists
	handler := blobs.NewUploadBlobHandler(store)

	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.BlobUploadInput]("input", true), `{
		"arguments": {"ns": "test-ns", "key": "a.txt"},
		"modifiers": {"overwrite": "true"},
		"payload": "aGVsbG8gd29ybGQ="
	}`)

	result, err := handler(ctx, testMessage{ctx: ctx, input: input})
	if err != nil {
		t.Fatalf("upload with overwrite: %v", err)
	}
	if result == nil || result.Document == nil {
		t.Fatal("expected non-nil result document")
	}
}

func TestUploadBlobHandlerRejectsEmptyPayload(t *testing.T) {
	ctx := context.Background()
	store := mockBlobStore{ns: mockBlobNamespace{
		headErr: &bserrors.NotFoundError{NamespaceID: "test-ns", Key: "empty.txt"},
	}}
	handler := blobs.NewUploadBlobHandler(store)

	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.BlobUploadInput]("input", true), `{
		"arguments": {"ns": "test-ns", "key": "empty.txt"}
	}`)
	msg := testMessage{ctx: ctx, input: input}

	_, err := handler(ctx, msg)
	if err == nil {
		t.Fatal("expected a zero-byte upload to be rejected")
	}
	var sysErr *common.SystemError
	if !errors.As(err, &sysErr) || sysErr.Code != "ZERO_BYTE_BLOB_INVALID" {
		t.Errorf("expected ZERO_BYTE_BLOB_INVALID, got %v", err)
	}
}

// streamBlobSource is a transport-owned source (native file handle) used to
// prove the upload handler bypasses the buffered payload path.
type streamBlobSource struct {
	name        string
	contentType string
	data        []byte
	closed      *bool
}

func (s streamBlobSource) Name() string        { return s.name }
func (s streamBlobSource) Size() int64         { return int64(len(s.data)) }
func (s streamBlobSource) ContentType() string { return s.contentType }

func (s streamBlobSource) Open() (io.ReadCloser, error) {
	rc := io.NopCloser(bytes.NewReader(s.data))
	if s.closed == nil {
		return rc, nil
	}
	return &notifyingReadCloser{ReadCloser: rc, closed: s.closed}, nil
}

type notifyingReadCloser struct {
	io.ReadCloser
	closed *bool
}

func (n *notifyingReadCloser) Close() error {
	*n.closed = true
	return n.ReadCloser.Close()
}

func TestUploadBlobHandlerStreamsBlobSource(t *testing.T) {
	ctx := context.Background()
	store := mockBlobStore{ns: mockBlobNamespace{}}
	handler := blobs.NewUploadBlobHandler(store)

	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.BlobUploadInput]("input", true), `{
		"arguments": {"ns": "test-ns", "key": "picked.bin"},
		"modifiers": {"overwrite": "true"}
	}`)

	var closed bool
	src := streamBlobSource{
		name:        "picked.bin",
		contentType: "application/x-test",
		data:        []byte("bytes from the native file handle"),
		closed:      &closed,
	}
	ctx = runtimecontext.ContextWithBlobSource(ctx, src)

	result, err := handler(ctx, testMessage{ctx: ctx, input: input})
	if err != nil {
		t.Fatalf("stream upload: %v", err)
	}
	if result == nil || result.Document == nil {
		t.Fatal("expected a result document")
	}
	ct, _ := result.Document.GetString("content_type")
	if ct != "application/x-test" {
		t.Errorf("content type = %q, want the source type", ct)
	}
	size, _ := result.Document.GetInt("size")
	if int64(size) != int64(len(src.data)) {
		t.Errorf("size = %v, want %d", size, len(src.data))
	}
	if !closed {
		t.Error("expected the source reader to be closed")
	}
}

func TestRenameBlobHandler(t *testing.T) {
	ctx := context.Background()
	store := mockBlobStore{ns: mockBlobNamespace{
		absent: map[string]bool{"new.txt": true},
	}}
	handler := blobs.NewRenameBlobHandler(store)

	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.BlobRenameInput]("input", true), `{
		"arguments": {"ns": "test-ns", "key": "old.txt"},
		"payload": {"new_key": "new.txt"}
	}`)
	msg := testMessage{ctx: ctx, input: input}

	result, err := handler(ctx, msg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil || result.Document == nil {
		t.Fatal("expected non-nil result document")
	}
	key, _ := result.Document.GetString("key")
	if key != "new.txt" {
		t.Errorf("key = %q, want %q", key, "new.txt")
	}
}

func TestRenameBlobHandlerRejectsExistingTarget(t *testing.T) {
	ctx := context.Background()
	store := mockBlobStore{ns: mockBlobNamespace{}} // Head succeeds → target exists
	handler := blobs.NewRenameBlobHandler(store)

	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.BlobRenameInput]("input", true), `{
		"arguments": {"ns": "test-ns", "key": "old.txt"},
		"payload": {"new_key": "new.txt"}
	}`)
	_, err := handler(ctx, testMessage{ctx: ctx, input: input})
	var sysErr *common.SystemError
	if !errors.As(err, &sysErr) || sysErr.Code != "ALREADY_EXISTS" {
		t.Fatalf("expected ALREADY_EXISTS, got %v", err)
	}
}

func TestRenameBlobHandlerOverwriteAllowsExistingTarget(t *testing.T) {
	ctx := context.Background()
	store := mockBlobStore{ns: mockBlobNamespace{}} // Head succeeds → target exists
	handler := blobs.NewRenameBlobHandler(store)

	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.BlobRenameInput]("input", true), `{
		"arguments": {"ns": "test-ns", "key": "old.txt"},
		"modifiers": {"overwrite": "true"},
		"payload": {"new_key": "new.txt"}
	}`)
	if _, err := handler(ctx, testMessage{ctx: ctx, input: input}); err != nil {
		t.Fatalf("rename with overwrite: %v", err)
	}
}

func TestRenameBlobHandlerError(t *testing.T) {
	ctx := context.Background()
	store := mockBlobStore{ns: mockBlobNamespace{
		absent:    map[string]bool{"new.txt": true},
		renameErr: io.EOF,
	}}
	handler := blobs.NewRenameBlobHandler(store)

	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.BlobRenameInput]("input", true), `{
		"arguments": {"ns": "test-ns", "key": "old.txt"},
		"payload": {"new_key": "new.txt"}
	}`)
	_, err := handler(ctx, testMessage{ctx: ctx, input: input})
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, io.EOF) {
		t.Errorf("expected wrapped EOF, got %v", err)
	}
}

func TestStatsNamespaceHandler(t *testing.T) {
	ctx := context.Background()
	stats := &blobutil.NamespaceStats{
		NamespaceID:   "test-ns",
		BlobCount:     5,
		BytesStored:   1024,
		BytesPhysical: 2048,
		ChunkCount:    10,
		DeadBytes:     128,
		DeadChunks:    2,
		SegmentCount:  3,
	}
	store := mockBlobStore{ns: mockBlobNamespace{statsRes: stats}}
	handler := blobs.NewStatsNamespaceHandler(store)

	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.NsInput]("input", true), `{
		"arguments": {"ns": "test-ns"}
	}`)
	msg := testMessage{ctx: ctx, input: input}

	result, err := handler(ctx, msg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil || result.Document == nil {
		t.Fatal("expected non-nil result document")
	}
	blobs_count, _ := result.Document.GetOr("blob_count", int64(0)).(int64)
	if blobs_count != 5 {
		t.Errorf("blob_count = %d, want 5", blobs_count)
	}
	stored, _ := result.Document.GetOr("bytes_stored", int64(0)).(int64)
	if stored != 1024 {
		t.Errorf("bytes_stored = %d, want 1024", stored)
	}
}

func TestStatsNamespaceHandlerError(t *testing.T) {
	ctx := context.Background()
	store := mockBlobStore{ns: mockBlobNamespace{statsErr: io.EOF}}
	handler := blobs.NewStatsNamespaceHandler(store)

	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.NsInput]("input", true), `{
		"arguments": {"ns": "test-ns"}
	}`)
	_, err := handler(ctx, testMessage{ctx: ctx, input: input})
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, io.EOF) {
		t.Errorf("expected wrapped EOF, got %v", err)
	}
}

func TestVerifyNamespaceHandler(t *testing.T) {
	ctx := context.Background()
	store := mockBlobStore{ns: mockBlobNamespace{}}
	handler := blobs.NewVerifyNamespaceHandler(store)

	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.NsInput]("input", true), `{
		"arguments": {"ns": "test-ns"}
	}`)
	msg := testMessage{ctx: ctx, input: input}

	result, err := handler(ctx, msg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil || result.Document == nil {
		t.Fatal("expected non-nil result document")
	}
	ns, _ := result.Document.GetString("namespace_id")
	if ns != "test-ns" {
		t.Errorf("namespace_id = %q, want %q", ns, "test-ns")
	}
	ok, _ := result.Document.GetBool("ok")
	if !ok {
		t.Error("ok = false, want true")
	}
}

func TestVerifyNamespaceHandlerCorruption(t *testing.T) {
	ctx := context.Background()
	store := mockBlobStore{ns: mockBlobNamespace{verifyErr: &bserrors.CorruptionError{SegmentID: "seg1", Offset: 0, Detail: "bad checksum"}}}
	handler := blobs.NewVerifyNamespaceHandler(store)

	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.NsInput]("input", true), `{
		"arguments": {"ns": "test-ns"}
	}`)
	_, err := handler(ctx, testMessage{ctx: ctx, input: input})
	if err == nil {
		t.Fatal("expected error")
	}
	var sysErr *common.SystemError
	if !errors.As(err, &sysErr) || sysErr.Code != "CORRUPTION" {
		t.Errorf("expected CORRUPTION, got %v", err)
	}
}

func TestCompactNamespaceHandler(t *testing.T) {
	ctx := context.Background()
	res := &blobutil.CompactResult{
		BlobsRemoved:      2,
		ChunksRemoved:     5,
		BytesFreed:        1024,
		SegmentsCompacted: 1,
	}
	store := mockBlobStore{ns: mockBlobNamespace{compactRes: res}}
	handler := blobs.NewCompactNamespaceHandler(store)

	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.NsInput]("input", true), `{
		"arguments": {"ns": "test-ns"}
	}`)
	msg := testMessage{ctx: ctx, input: input}

	result, err := handler(ctx, msg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil || result.Document == nil {
		t.Fatal("expected non-nil result document")
	}
	freed, _ := result.Document.GetOr("bytes_freed", int64(0)).(int64)
	if freed != 1024 {
		t.Errorf("bytes_freed = %d, want 1024", freed)
	}
	removed, _ := result.Document.GetOr("blobs_removed", int64(0)).(int64)
	if removed != 2 {
		t.Errorf("blobs_removed = %d, want 2", removed)
	}
}

func TestCompactNamespaceHandlerError(t *testing.T) {
	ctx := context.Background()
	store := mockBlobStore{ns: mockBlobNamespace{compactErr: io.EOF}}
	handler := blobs.NewCompactNamespaceHandler(store)

	input := testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.NsInput]("input", true), `{
		"arguments": {"ns": "test-ns"}
	}`)
	_, err := handler(ctx, testMessage{ctx: ctx, input: input})
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, io.EOF) {
		t.Errorf("expected wrapped EOF, got %v", err)
	}
}

// ── download / byte ranges ───────────────────────────────────────────────────

func downloadInput(t *testing.T, rangeHeader string) data.Documenter {
	t.Helper()
	body := `{"arguments":{"ns":"test-ns","key":"test-key"},"context":{`
	if rangeHeader != "" {
		body += fmt.Sprintf(`"range":%q`, rangeHeader)
	}
	body += `}}`
	return testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.BlobDownloadInput]("input", true), body)
}

func TestDownloadBlobHandlerRange(t *testing.T) {
	ctx := context.Background()
	payload := bytes.Repeat([]byte("0123456789"), 25) // 250 bytes

	tests := []struct {
		name       string
		rangeHdr   string
		nonSeeking bool
		wantStart  int64
		wantEnd    int64
		wantData   []byte
		wantFull   bool
	}{
		{name: "no header", wantFull: true, wantData: payload},
		{name: "explicit start and end", rangeHdr: "bytes=0-99", wantStart: 0, wantEnd: 99, wantData: payload[0:100]},
		{name: "open ended", rangeHdr: "bytes=200-", wantStart: 200, wantEnd: 249, wantData: payload[200:]},
		{name: "suffix", rangeHdr: "bytes=-10", wantStart: 240, wantEnd: 249, wantData: payload[240:]},
		{name: "larger suffix than blob", rangeHdr: "bytes=-1000", wantStart: 0, wantEnd: 249, wantData: payload},
		{name: "non-seekable reader", rangeHdr: "bytes=10-19", nonSeeking: true, wantStart: 10, wantEnd: 19, wantData: payload[10:20]},
		{name: "malformed end", rangeHdr: "bytes=5-2", wantFull: true, wantData: payload},
		{name: "multi-range ignored", rangeHdr: "bytes=0-9,20-29", wantFull: true, wantData: payload},
		{name: "garbage ignored", rangeHdr: "garbage", wantFull: true, wantData: payload},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := mockBlobStore{ns: mockBlobNamespace{getData: payload, nonSeeking: tt.nonSeeking}}
			result, err := blobs.NewDownloadBlobHandler(store)(ctx, testMessage{ctx: ctx, input: downloadInput(t, tt.rangeHdr)})
			if err != nil {
				t.Fatalf("download: %v", err)
			}
			got, readErr := io.ReadAll(result.Blob.Reader())
			result.Release()
			if readErr != nil {
				t.Fatalf("read blob: %v", readErr)
			}
			if !bytes.Equal(got, tt.wantData) {
				t.Fatalf("data length = %d, want %d", len(got), len(tt.wantData))
			}
			if tt.wantFull {
				if result.Blob.Range != nil {
					t.Fatalf("expected full response, got range %+v", result.Blob.Range)
				}
				return
			}
			r := result.Blob.Range
			if r == nil {
				t.Fatal("expected a partial range, got nil")
			}
			if r.Start != tt.wantStart || r.End != tt.wantEnd || r.Total != int64(len(payload)) {
				t.Errorf("range = %+v, want [%d,%d] total %d", r, tt.wantStart, tt.wantEnd, len(payload))
			}
		})
	}
}

func TestDownloadBlobHandlerUnsatisfiableRange(t *testing.T) {
	ctx := context.Background()
	payload := bytes.Repeat([]byte("x"), 250)
	for _, hdr := range []string{"bytes=250-", "bytes=999-1000", "bytes=-0"} {
		t.Run(hdr, func(t *testing.T) {
			store := mockBlobStore{ns: mockBlobNamespace{getData: payload}}
			_, err := blobs.NewDownloadBlobHandler(store)(ctx, testMessage{ctx: ctx, input: downloadInput(t, hdr)})
			var rangeErr *blobs.RangeNotSatisfiableError
			if !errors.As(err, &rangeErr) {
				t.Fatalf("expected *RangeNotSatisfiableError, got %v", err)
			}
			if rangeErr.Size != int64(len(payload)) {
				t.Errorf("Size = %d, want %d", rangeErr.Size, len(payload))
			}
			var sysErr *common.SystemError
			if !errors.As(err, &sysErr) || sysErr.Code != "RANGE_NOT_SATISFIABLE" {
				t.Errorf("expected RANGE_NOT_SATISFIABLE SystemError, got %v", err)
			}
		})
	}
}

func TestDownloadBlobHandlerStreamsRanges(t *testing.T) {
	ctx := context.Background()
	payload := bytes.Repeat([]byte("a"), 4096)

	store := mockBlobStore{ns: mockBlobNamespace{getData: payload}}
	result, err := blobs.NewDownloadBlobHandler(store)(ctx, testMessage{ctx: ctx, input: downloadInput(t, "bytes=0-")})
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	defer result.Release()

	// Open-ended ranges must stream all the way to EOF instead of buffering a
	// fixed window: GStreamer/WebKit treat a short 206 as the end of the file
	// and report a truncated duration.
	if result.Blob.Data != nil {
		t.Fatalf("expected a streamed range, got %d buffered bytes", len(result.Blob.Data))
	}
	if result.Blob.Stream == nil {
		t.Fatal("expected a range stream, got nil")
	}
	if result.Blob.Size != int64(len(payload)) {
		t.Errorf("stream size = %d, want %d", result.Blob.Size, len(payload))
	}
	if r := result.Blob.Range; r == nil || r.Start != 0 || r.End != int64(len(payload))-1 || r.Total != int64(len(payload)) {
		t.Errorf("range = %+v, want [0,%d] total %d", r, len(payload)-1, len(payload))
	}
	got, err := io.ReadAll(result.Blob.Reader())
	if err != nil {
		t.Fatalf("read stream: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("stream length = %d, want %d", len(got), len(payload))
	}
}

func conditionalDownloadInput(t *testing.T, contextJSON string) data.Documenter {
	t.Helper()
	body := `{"arguments":{"ns":"test-ns","key":"test-key"},"context":` + contextJSON + `}`
	return testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.BlobDownloadInput]("input", true), body)
}

func TestDownloadBlobHandlerNotModifiedETag(t *testing.T) {
	ctx := context.Background()
	modified := time.Date(2026, 12, 13, 10, 30, 0, 0, time.UTC)
	meta := &blobutil.BlobMeta{
		Key:         "test-key",
		NamespaceID: "test-ns",
		ContentType: "text/plain",
		Size:        5,
		ETag:        "abc123",
		CreatedAt:   modified,
		UpdatedAt:   modified,
	}
	store := mockBlobStore{ns: mockBlobNamespace{headMeta: meta}}

	result, err := blobs.NewDownloadBlobHandler(store)(ctx, testMessage{ctx: ctx,
		input: conditionalDownloadInput(t, `{"if_none_match":"\"abc123\""}`)})
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	if !result.Blob.NotModified {
		t.Fatal("expected a 304 for a matching ETag")
	}
	if result.Blob.Data != nil || result.Blob.Stream != nil {
		t.Error("304 response must not carry a body")
	}
	if result.Blob.ETag != "abc123" {
		t.Errorf("ETag = %q, want abc123", result.Blob.ETag)
	}
}

func TestDownloadBlobHandlerNotModifiedWeakETag(t *testing.T) {
	ctx := context.Background()
	meta := &blobutil.BlobMeta{Key: "test-key", Size: 5, ETag: "abc123"}
	store := mockBlobStore{ns: mockBlobNamespace{headMeta: meta}}

	result, err := blobs.NewDownloadBlobHandler(store)(ctx, testMessage{ctx: ctx,
		input: conditionalDownloadInput(t, `{"if_none_match":"W/\"abc123\""}`)})
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	if !result.Blob.NotModified {
		t.Fatal("expected a 304 for a matching weak ETag")
	}
}

func TestDownloadBlobHandlerIfModifiedSince(t *testing.T) {
	ctx := context.Background()
	modified := time.Date(2026, 12, 13, 10, 30, 0, 0, time.UTC)
	meta := &blobutil.BlobMeta{Key: "test-key", Size: 5, CreatedAt: modified, UpdatedAt: modified}
	store := mockBlobStore{ns: mockBlobNamespace{headMeta: meta}}

	result, err := blobs.NewDownloadBlobHandler(store)(ctx, testMessage{ctx: ctx,
		input: conditionalDownloadInput(t, `{"if_modified_since":"Sun, 13 Dec 2026 10:30:00 GMT"}`)})
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	if !result.Blob.NotModified {
		t.Fatal("expected a 304 when the blob is not newer than If-Modified-Since")
	}
}

func TestDownloadBlobHandlerConditionalMissReturnsBody(t *testing.T) {
	ctx := context.Background()
	payload := []byte("hello")
	meta := &blobutil.BlobMeta{Key: "test-key", Size: int64(len(payload)), ETag: "abc123"}
	store := mockBlobStore{ns: mockBlobNamespace{headMeta: meta, getData: payload}}

	result, err := blobs.NewDownloadBlobHandler(store)(ctx, testMessage{ctx: ctx,
		input: conditionalDownloadInput(t, `{"if_none_match":"\"other\""}`)})
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	defer result.Release()
	if result.Blob.NotModified {
		t.Fatal("expected a full body for a non-matching ETag")
	}
	got, readErr := io.ReadAll(result.Blob.Reader())
	if readErr != nil {
		t.Fatalf("read blob: %v", readErr)
	}
	if !bytes.Equal(got, payload) {
		t.Errorf("body = %q, want %q", got, payload)
	}
	if result.Blob.Name != "test-key" || result.Blob.ETag != "abc123" {
		t.Errorf("metadata = name %q etag %q", result.Blob.Name, result.Blob.ETag)
	}
}

// ── namespace lifecycle mocks ───────────────────────────────────────────────

type trackingPolicy struct {
	ensureErr error
	deleteErr error
	reloadErr error
	bindings  map[string]string
	deleted   []string
}

func (p *trackingPolicy) EnsureBinding(_ context.Context, name, ruleKey string) error {
	if p.ensureErr != nil {
		return p.ensureErr
	}
	if p.bindings == nil {
		p.bindings = make(map[string]string)
	}
	p.bindings[name] = ruleKey
	return nil
}

func (p *trackingPolicy) DeleteBinding(_ context.Context, name string) error {
	p.deleted = append(p.deleted, name)
	if p.deleteErr != nil {
		return p.deleteErr
	}
	delete(p.bindings, name)
	return nil
}

func (p *trackingPolicy) ReloadPolicies(context.Context) error { return p.reloadErr }

type trackingRegistry struct {
	registerErr error
	handlers    map[string]bool
	deleted     []string
}

func (r *trackingRegistry) RegisterHandler(name string, _ abstract.MessageHandler, _ abstract.HandlerInfo) error {
	if r.registerErr != nil {
		return r.registerErr
	}
	if r.handlers == nil {
		r.handlers = make(map[string]bool)
	}
	r.handlers[name] = true
	return nil
}

func (r *trackingRegistry) GetHandler(string) (abstract.MessageHandler, error) {
	return nil, errors.New("not implemented")
}

func (r *trackingRegistry) DeleteHandler(name string) error {
	r.deleted = append(r.deleted, name)
	delete(r.handlers, name)
	return nil
}

func (r *trackingRegistry) ListHandlers() []abstract.HandlerInfo { return nil }

func (r *trackingRegistry) SetHandlerEnabled(string, bool) error { return nil }

type lifecycleStore struct {
	blobutil.BlobStore
	createErr error
	getErr    error
	deleteErr error
	info      *blobutil.BlobNamespaceInfo
	stats     *blobutil.NamespaceStats
	statsErr  error
	created   []string
	deleted   []string
}

func (s *lifecycleStore) CreateNamespace(_ context.Context, nsID, _ string, _ ...blobutil.NamespaceOption) error {
	if s.createErr != nil {
		return s.createErr
	}
	s.created = append(s.created, nsID)
	return nil
}

func (s *lifecycleStore) GetNamespace(_ context.Context, nsID string) (*blobutil.BlobNamespaceInfo, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	if s.info != nil {
		return s.info, nil
	}
	return &blobutil.BlobNamespaceInfo{ID: nsID}, nil
}

func (s *lifecycleStore) DeleteNamespace(_ context.Context, nsID string) error {
	s.deleted = append(s.deleted, nsID)
	return s.deleteErr
}

func (s *lifecycleStore) Namespace(string) blobutil.BlobNamespace {
	return mockBlobNamespace{statsRes: s.stats, statsErr: s.statsErr}
}

func nsCreateInput(t *testing.T, body string) data.Documenter {
	t.Helper()
	return testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.NsCreateInput]("input", true), body)
}

func nsDeleteInput(t *testing.T, body string) data.Documenter {
	t.Helper()
	return testutil.InputDoc(t, dispatch.SchemaFromTypeWithTag[blobs.NsDeleteInput]("input", true), body)
}

func TestCreateNamespaceValidatesID(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name string
		body string
	}{
		{name: "missing", body: `{"arguments": {}}`},
		{name: "reserved blob", body: `{"arguments": {"ns": "blob"}, "payload": {"display_name": "Blob"}}`},
		{name: "reserved namespace", body: `{"arguments": {"ns": "namespace"}}`},
		{name: "uppercase", body: `{"arguments": {"ns": "Team-A"}}`},
		{name: "space", body: `{"arguments": {"ns": "team a"}}`},
		{name: "slash", body: `{"arguments": {"ns": "team/a"}}`},
		{name: "leading dash", body: `{"arguments": {"ns": "-team"}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &lifecycleStore{}
			policy := &trackingPolicy{}
			registry := &trackingRegistry{}
			handler := blobs.NewCreateNamespaceHandler(store, nil, policy, registry)
			_, err := handler(ctx, testMessage{ctx: ctx, input: nsCreateInput(t, tt.body)})
			if err == nil {
				t.Fatal("expected the namespace id to be rejected")
			}
			if code := common.SystemErrorFrom(err).Code; code != "VALIDATION_ERROR" {
				t.Errorf("code = %q, want VALIDATION_ERROR (%v)", code, err)
			}
			if len(store.created) != 0 {
				t.Errorf("invalid id reached the store: %v", store.created)
			}
		})
	}
}

func TestCreateNamespaceSeedsPublicDownloadOnly(t *testing.T) {
	ctx := context.Background()
	store := &lifecycleStore{info: &blobutil.BlobNamespaceInfo{ID: "team-a", Public: true}}
	policy := &trackingPolicy{}
	registry := &trackingRegistry{}
	handler := blobs.NewCreateNamespaceHandler(store, nil, policy, registry)

	result, err := handler(ctx, testMessage{ctx: ctx, input: nsCreateInput(t,
		`{"arguments": {"ns": "team-a"}, "payload": {"display_name": "Team A", "public": true}}`)})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	defer result.Release()

	if got := policy.bindings["system:blobs:team-a:download"]; got != "public" {
		t.Errorf("download rule = %q, want public", got)
	}
	for _, op := range []string{"upload", "delete", "rename", "stats", "verify"} {
		if got := policy.bindings["system:blobs:team-a:"+op]; got != "root" {
			t.Errorf("%s rule = %q, want root", op, got)
		}
	}
	if len(registry.handlers) == 0 {
		t.Error("no per-namespace handlers registered")
	}
	public, _ := result.Document.GetBool("public")
	if !public {
		t.Error("response public = false, want true")
	}
}

func TestCreateNamespaceRollsBackOnFailure(t *testing.T) {
	ctx := context.Background()
	store := &lifecycleStore{}
	policy := &trackingPolicy{ensureErr: common.NewSystemError("POLICY_UNAVAILABLE", "policy backend down")}
	registry := &trackingRegistry{}
	handler := blobs.NewCreateNamespaceHandler(store, nil, policy, registry)

	_, err := handler(ctx, testMessage{ctx: ctx, input: nsCreateInput(t,
		`{"arguments": {"ns": "team-a"}, "payload": {"display_name": "Team A"}}`)})
	if err == nil {
		t.Fatal("expected create to fail")
	}
	if code := common.SystemErrorFrom(err).Code; code != "POLICY_UNAVAILABLE" {
		t.Errorf("code = %q, want POLICY_UNAVAILABLE (%v)", code, err)
	}
	if len(store.created) != 1 || store.created[0] != "team-a" {
		t.Fatalf("created = %v, want [team-a]", store.created)
	}
	if len(store.deleted) != 1 || store.deleted[0] != "team-a" {
		t.Errorf("compensation did not delete the namespace: %v", store.deleted)
	}
	if len(policy.deleted) == 0 {
		t.Error("compensation did not remove namespace bindings")
	}
	if len(registry.deleted) != len(blobs.BlobOps()) {
		t.Errorf("compensation removed %d handlers, want %d", len(registry.deleted), len(blobs.BlobOps()))
	}
}

func TestDeleteNamespaceRefusesNonEmptyWithoutForce(t *testing.T) {
	ctx := context.Background()
	store := &lifecycleStore{stats: &blobutil.NamespaceStats{NamespaceID: "team-a", BlobCount: 2}}
	policy := &trackingPolicy{}
	registry := &trackingRegistry{}
	handler := blobs.NewDeleteNamespaceHandler(store, policy, registry)

	_, err := handler(ctx, testMessage{ctx: ctx, input: nsDeleteInput(t, `{"arguments": {"ns": "team-a"}}`)})
	if err == nil {
		t.Fatal("expected a non-empty delete without force to fail")
	}
	if code := common.SystemErrorFrom(err).Code; code != "NAMESPACE_NOT_EMPTY" {
		t.Errorf("code = %q, want NAMESPACE_NOT_EMPTY (%v)", code, err)
	}
	if len(store.deleted) != 0 {
		t.Errorf("namespace deleted despite refusing: %v", store.deleted)
	}
}

func TestDeleteNamespaceForceRemovesNonEmpty(t *testing.T) {
	ctx := context.Background()
	store := &lifecycleStore{stats: &blobutil.NamespaceStats{NamespaceID: "team-a", BlobCount: 2}}
	policy := &trackingPolicy{}
	registry := &trackingRegistry{}
	handler := blobs.NewDeleteNamespaceHandler(store, policy, registry)

	_, err := handler(ctx, testMessage{ctx: ctx, input: nsDeleteInput(t,
		`{"arguments": {"ns": "team-a"}, "modifiers": {"force": "true"}}`)})
	if err != nil {
		t.Fatalf("force delete: %v", err)
	}
	if len(store.deleted) != 1 || store.deleted[0] != "team-a" {
		t.Errorf("deleted = %v, want [team-a]", store.deleted)
	}
	if len(policy.deleted) != len(blobs.BlobOps()) {
		t.Errorf("removed %d bindings, want %d", len(policy.deleted), len(blobs.BlobOps()))
	}
	if len(registry.deleted) != len(blobs.BlobOps()) {
		t.Errorf("removed %d handlers, want %d", len(registry.deleted), len(blobs.BlobOps()))
	}
}

func TestDeleteNamespaceEmptyNeedsNoForce(t *testing.T) {
	ctx := context.Background()
	store := &lifecycleStore{stats: &blobutil.NamespaceStats{NamespaceID: "team-a"}}
	handler := blobs.NewDeleteNamespaceHandler(store, &trackingPolicy{}, &trackingRegistry{})

	if _, err := handler(ctx, testMessage{ctx: ctx, input: nsDeleteInput(t, `{"arguments": {"ns": "team-a"}}`)}); err != nil {
		t.Fatalf("delete empty namespace: %v", err)
	}
	if len(store.deleted) != 1 {
		t.Errorf("deleted = %v, want [team-a]", store.deleted)
	}
}

func TestDeleteNamespaceMissingIsNoop(t *testing.T) {
	ctx := context.Background()
	store := &lifecycleStore{statsErr: &bserrors.NotFoundError{NamespaceID: "ghost"}}
	handler := blobs.NewDeleteNamespaceHandler(store, &trackingPolicy{}, &trackingRegistry{})

	if _, err := handler(ctx, testMessage{ctx: ctx, input: nsDeleteInput(t, `{"arguments": {"ns": "ghost"}}`)}); err != nil {
		t.Fatalf("deleting a missing namespace should converge: %v", err)
	}
	if len(store.deleted) != 0 {
		t.Errorf("deleted = %v, want no store delete", store.deleted)
	}
}

func TestDeleteNamespaceToleratesMissingBindings(t *testing.T) {
	ctx := context.Background()
	store := &lifecycleStore{stats: &blobutil.NamespaceStats{NamespaceID: "team-a"}}
	policy := &trackingPolicy{deleteErr: &bserrors.NotFoundError{NamespaceID: "team-a"}}
	handler := blobs.NewDeleteNamespaceHandler(store, policy, &trackingRegistry{})

	if _, err := handler(ctx, testMessage{ctx: ctx, input: nsDeleteInput(t, `{"arguments": {"ns": "team-a"}}`)}); err != nil {
		t.Fatalf("missing bindings should be tolerated: %v", err)
	}
	if len(store.deleted) != 1 {
		t.Errorf("namespace not deleted after tolerated missing bindings: %v", store.deleted)
	}
}
