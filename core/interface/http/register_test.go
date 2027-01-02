package http

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"sync"
	"testing"

	"github.com/asaidimu/go-anansi/v8/core/data"
	"github.com/asaidimu/go-anansi/v8/core/document"
	"github.com/asaidimu/go-anansi/v8/core/schema/definition"
	"go.uber.org/zap"

	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/runtime"
	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
)

func TestMain(m *testing.M) {
	_ = data.ConfigureDocumentFactory(data.DocumentFactoryConfig{}, zap.NewNop())
	os.Exit(m.Run())
}

type mockTransport struct {
	mu       sync.Mutex
	handlers map[string]Handler
}

func newMockTransport() *mockTransport {
	return &mockTransport{handlers: make(map[string]Handler)}
}

func (m *mockTransport) Handle(pattern string, handler Handler, _ ...RouteOption) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.handlers[pattern] = handler
}

func (m *mockTransport) Start() error                     { return nil }
func (m *mockTransport) Shutdown(_ context.Context) error { return nil }

type mockDispatcher struct {
	sendFn func(abstract.Message) (*abstract.Result, error)
}

func (m *mockDispatcher) Send(ctx context.Context, msg abstract.Message, onComplete abstract.CompletionFunc) error {
	if m.sendFn != nil {
		res, err := m.sendFn(msg)
		abstract.Complete(onComplete, ctx, res, err)
		return nil
	}
	abstract.Complete(onComplete, ctx, &abstract.Result{}, nil)
	return nil
}

func mustPool(t *testing.T, s *definition.Schema) *document.DocumentPool {
	t.Helper()
	p, err := document.NewDocumentPool(s)
	if err != nil {
		t.Fatalf("NewDocumentPool: %v", err)
	}
	return p
}

// TestBuildDoc_ContextLiftFromHeaders pins the transport-context contract:
// fields declared under input:"context.*" are lifted from request headers,
// standard spelling first (Content-Type), then the X-prefixed custom form
// (X-Session-ID), matched case-insensitively. Undeclared headers are ignored.
func TestBuildDoc_ContextLiftFromHeaders(t *testing.T) {
	type chunkInput struct {
		ContentType string `input:"context.content_type"`
		SessionID   string `input:"context.session_id"`
		SHA256      string `input:"context.chunk_sha256"`
	}
	input := runtime.Input{
		Schema: dispatch.SchemaFromTypeWithTag[chunkInput]("input", true),
	}

	req := Request{
		Headers: map[string][]string{
			"Content-Type":   {"application/octet-stream"},
			"X-SESSION-ID":   {"upload-42"}, // non-canonical casing must still match
			"X-Chunk-SHA256": {"deadbeef"},
			"X-Ignored":      {"nope"}, // not declared in the schema
		},
	}

	doc, err := buildDoc(context.Background(), req, input, mustPool(t, input.Schema))
	if err != nil {
		t.Fatalf("buildDoc: %v", err)
	}
	ct, _ := doc.GetString("context.content_type")
	sid, _ := doc.GetString("context.session_id")
	sha, _ := doc.GetString("context.chunk_sha256")
	if ct != "application/octet-stream" {
		t.Fatalf("content_type = %q, want standard header lifted", ct)
	}
	if sid != "upload-42" {
		t.Fatalf("session_id = %q, want X-prefixed lift with case-insensitive match", sid)
	}
	if sha != "deadbeef" {
		t.Fatalf("chunk_sha256 = %q, want lifted from X-Chunk-SHA256", sha)
	}
}

// TestBuildDoc_RangeHeader pins the blob-download plumbing: a context.range
// field is filled from the standard Range request header (and its X- form).
func TestBuildDoc_RangeHeader(t *testing.T) {
	type downloadInput struct {
		Range string `input:"context.range"`
	}
	input := runtime.Input{
		Schema: dispatch.SchemaFromTypeWithTag[downloadInput]("input", true),
	}
	req := Request{Headers: map[string][]string{"Range": {"bytes=0-99"}}}
	doc, err := buildDoc(context.Background(), req, input, mustPool(t, input.Schema))
	if err != nil {
		t.Fatalf("buildDoc: %v", err)
	}
	if got, _ := doc.GetString("context.range"); got != "bytes=0-99" {
		t.Fatalf("context.range = %q, want bytes=0-99", got)
	}

	req = Request{Headers: map[string][]string{"X-Range": {"bytes=-10"}}}
	doc, err = buildDoc(context.Background(), req, input, mustPool(t, input.Schema))
	if err != nil {
		t.Fatalf("buildDoc: %v", err)
	}
	if got, _ := doc.GetString("context.range"); got != "bytes=-10" {
		t.Fatalf("context.range = %q, want bytes=-10", got)
	}
}

func TestBuildDoc_PathParams(t *testing.T) {
	type userGetInput struct {
		UserID string `input:"arguments.user_id"`
	}
	input := runtime.Input{
		Schema: dispatch.SchemaFromTypeWithTag[userGetInput]("input", true),
	}

	req := Request{
		PathParams: map[string]string{"user_id": "abc-123"},
	}

	doc, err := buildDoc(context.Background(), req, input, mustPool(t, input.Schema))
	if err != nil {
		t.Fatalf("buildDoc: %v", err)
	}
	userID, _ := doc.GetString("arguments.user_id")
	if userID != "abc-123" {
		t.Fatalf("expected user_id=abc-123, got %q", userID)
	}
}

func TestBuildDoc_PayloadObject(t *testing.T) {
	type renameInput struct {
		Payload map[string]any `input:"payload"`
	}
	input := runtime.Input{
		Schema: dispatch.SchemaFromTypeWithTag[renameInput]("input", true),
	}

	req := Request{
		Body: []byte(`{"name": "New Name"}`),
	}

	doc, err := buildDoc(context.Background(), req, input, mustPool(t, input.Schema))
	if err != nil {
		t.Fatalf("buildDoc: %v", err)
	}
	payload, ok := doc.GetOr("payload", nil).(map[string]any)
	if !ok {
		t.Fatal("expected payload as map[string]any")
	}
	if payload["name"] != "New Name" {
		t.Fatalf("expected name=New Name, got %v", payload["name"])
	}
}

func TestBuildDoc_PayloadBytes(t *testing.T) {
	type uploadInput struct {
		Payload []byte `input:"payload"`
	}
	input := runtime.Input{
		Schema: dispatch.SchemaFromTypeWithTag[uploadInput]("input", true),
	}

	req := Request{
		Body: []byte("raw data"),
	}

	doc, err := buildDoc(context.Background(), req, input, mustPool(t, input.Schema))
	if err != nil {
		t.Fatalf("buildDoc: %v", err)
	}
	payload := doc.GetOr("payload", nil)
	b, ok := payload.([]byte)
	if !ok {
		t.Fatalf("expected payload as []byte, got %T", payload)
	}
	if string(b) != "raw data" {
		t.Fatalf("expected 'raw data', got %s", string(b))
	}
}

func TestBuildDoc_Modifiers(t *testing.T) {
	type notifyInput struct {
		Email string `input:"modifiers.email"`
	}
	input := runtime.Input{
		Schema: dispatch.SchemaFromTypeWithTag[notifyInput]("input", true),
	}

	req := Request{
		Query: map[string][]string{"email": {"a@b.com"}},
	}

	doc, err := buildDoc(context.Background(), req, input, mustPool(t, input.Schema))
	if err != nil {
		t.Fatalf("buildDoc: %v", err)
	}
	email, _ := doc.GetString("modifiers.email")
	if email != "a@b.com" {
		t.Fatalf("expected email=a@b.com, got %q", email)
	}
}

func TestBuildDoc_RequiredPayloadFields(t *testing.T) {
	type createInput struct {
		Name string `input:"payload.name" anansi:"required=true"`
	}
	input := runtime.Input{
		Schema: dispatch.SchemaFromTypeWithTag[createInput]("input", true),
	}

	// The flat HTTP body is translated into the payload section and satisfies
	// the schema's required payload/name fields.
	doc, err := buildDoc(context.Background(), Request{Body: []byte(`{"name":"key"}`)}, input, mustPool(t, input.Schema))
	if err != nil {
		t.Fatalf("buildDoc: %v", err)
	}
	if got, _ := doc.GetString("payload.name"); got != "key" {
		t.Fatalf("payload.name = %q, want key", got)
	}

	// A missing required leaf under payload must still be rejected.
	if _, err := buildDoc(context.Background(), Request{Body: []byte(`{}`)}, input, mustPool(t, input.Schema)); err == nil {
		t.Fatal("expected missing required payload field error")
	}

	// An absent body must be rejected rather than reported as a missing envelope.
	if _, err := buildDoc(context.Background(), Request{}, input, mustPool(t, input.Schema)); err == nil {
		t.Fatal("expected missing payload error for empty request")
	}
}

func TestBuildDoc_DecodeError(t *testing.T) {
	type loginInput struct {
		Payload map[string]any `input:"payload"`
	}
	input := runtime.Input{
		Schema: dispatch.SchemaFromTypeWithTag[loginInput]("input", true),
	}

	req := Request{
		Body: []byte(`{"email": `),
	}

	_, err := buildDoc(context.Background(), req, input, mustPool(t, input.Schema))
	if err == nil {
		t.Fatal("expected decode error for malformed body")
	}
}

func TestBuildDoc_ArgsOnlyWhenDeclared(t *testing.T) {
	type createInput struct {
		Payload map[string]any `input:"payload"`
	}
	input := runtime.Input{
		Schema: dispatch.SchemaFromTypeWithTag[createInput]("input", true),
	}

	req := Request{
		PathParams: map[string]string{"user_id": "abc-123"},
		Body:       []byte(`{"name": "New Name"}`),
	}

	doc, err := buildDoc(context.Background(), req, input, mustPool(t, input.Schema))
	if err != nil {
		t.Fatalf("buildDoc: %v", err)
	}
	if doc.HasKey("arguments") {
		t.Fatal("arguments should not be emitted when the schema does not declare it")
	}
	if !doc.HasKey("payload") {
		t.Fatal("expected payload field")
	}
}

func TestSerializeResponse_Create(t *testing.T) {
	doc := document.NewRecordView(map[string]any{"email": "a@b.com"})
	result := &abstract.Result{Document: doc}
	output := &definition.Schema{
		BaseSchema: definition.BaseSchema{
			Fields: map[definition.FieldId]definition.Field{
				"document": {FieldProperties: definition.FieldProperties{Type: definition.FieldTypeObject}},
			},
		},
	}
	resp := serializeResponse(context.Background(), result, output, abstract.Create, "/api/users")
	if resp.Status != 201 {
		t.Fatalf("expected 201, got %d", resp.Status)
	}
}

// The serializer must hand the already-sanitized documents to the response and
// let the transport release them after the body is written. The handler's
// deferred result.Release() runs before the transport writes (see Register), so
// the body has to stay valid after it.
func TestSerializeResponse_TransfersDocumentOwnership(t *testing.T) {
	doc := document.NewRecordView(map[string]any{"email": "a@b.com"})
	result := &abstract.Result{Document: doc}
	output := &definition.Schema{
		BaseSchema: definition.BaseSchema{
			Fields: map[definition.FieldId]definition.Field{
				"document": {FieldProperties: definition.FieldProperties{Type: definition.FieldTypeObject}},
			},
		},
	}

	resp := serializeResponse(context.Background(), result, output, abstract.Read, "")
	if result.Document != nil {
		t.Fatal("serializer must transfer the document out of the result")
	}
	if resp.Release == nil {
		t.Fatal("expected the response to own a release hook")
	}

	// Simulate the handler's deferred release running before the transport.
	result.Release()

	raw, err := json.Marshal(resp.Body)
	if err != nil {
		t.Fatalf("body must be serializable after the handler released the result: %v", err)
	}
	if !bytes.Contains(raw, []byte(`"a@b.com"`)) {
		t.Fatalf("unexpected body: %s", raw)
	}

	resp.Release()
	resp.Release() // release must be idempotent
}

// A page transfers ownership of only its documents; the pagination metadata
// stays on the response.
func TestSerializeResponse_TransfersPageOwnership(t *testing.T) {
	docs := []*document.Document{
		document.NewRecordView(map[string]any{"id": "a"}),
		document.NewRecordView(map[string]any{"id": "b"}),
	}
	result := &abstract.Result{Page: &abstract.Page{Documents: docs}}
	output := &definition.Schema{
		BaseSchema: definition.BaseSchema{
			Fields: map[definition.FieldId]definition.Field{
				"document": {FieldProperties: definition.FieldProperties{Type: definition.FieldTypeObject}},
			},
		},
	}

	resp := serializeResponse(context.Background(), result, output, abstract.Query, "")
	if result.Page.Documents != nil {
		t.Fatal("serializer must transfer page documents out of the result")
	}
	if resp.Release == nil {
		t.Fatal("expected the response to own a release hook")
	}
	got, ok := resp.Body.([]*document.Document)
	if !ok || len(got) != 2 {
		t.Fatalf("expected both documents in the body, got %#v", resp.Body)
	}

	result.Release()
	resp.Release()
}

func TestSerializeResponse_Delete(t *testing.T) {
	resp := serializeResponse(context.Background(), nil, nil, abstract.Delete, "")
	if resp.Status != 204 {
		t.Fatalf("expected 204, got %d", resp.Status)
	}
}

func TestSerializeResponse_Read(t *testing.T) {
	doc := document.NewRecordView(map[string]any{"id": "abc"})
	result := &abstract.Result{Document: doc}
	output := &definition.Schema{
		BaseSchema: definition.BaseSchema{
			Fields: map[definition.FieldId]definition.Field{
				"document": {FieldProperties: definition.FieldProperties{Type: definition.FieldTypeObject}},
			},
		},
	}
	resp := serializeResponse(context.Background(), result, output, abstract.Read, "")
	if resp.Status != 200 {
		t.Fatalf("expected 200, got %d", resp.Status)
	}
}

func TestSerializeResponse_Blob(t *testing.T) {
	result := &abstract.Result{
		Blob: abstract.Blob{
			Data:        []byte("blob-data"),
			ContentType: "text/plain",
		},
	}
	resp := serializeResponse(context.Background(), result, nil, abstract.Read, "")
	if resp.Status != 200 {
		t.Fatalf("expected 200, got %d", resp.Status)
	}
	if string(resp.Body.([]byte)) != "blob-data" {
		t.Fatalf("expected blob-data, got %v", resp.Body)
	}
	if resp.Headers["Content-Type"][0] != "text/plain" {
		t.Fatalf("expected Content-Type text/plain, got %v", resp.Headers["Content-Type"])
	}
	if got := resp.Headers["Accept-Ranges"]; len(got) != 1 || got[0] != "bytes" {
		t.Fatalf("expected Accept-Ranges bytes, got %v", got)
	}
	if got := resp.Headers["X-Content-Type-Options"]; len(got) != 1 || got[0] != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options nosniff, got %v", got)
	}
}

func TestSerializeResponse_PartialBlob(t *testing.T) {
	result := &abstract.Result{
		Blob: abstract.Blob{
			Data:        []byte("partial"),
			ContentType: "video/mp4",
			Range:       &abstract.ByteRange{Start: 100, End: 106, Total: 1000},
		},
	}
	resp := serializeResponse(context.Background(), result, nil, abstract.Read, "")
	if resp.Status != 206 {
		t.Fatalf("expected 206, got %d", resp.Status)
	}
	if got := resp.Headers["Content-Range"]; len(got) != 1 || got[0] != "bytes 100-106/1000" {
		t.Fatalf("expected Content-Range bytes 100-106/1000, got %v", got)
	}
	if got := resp.Headers["Accept-Ranges"]; len(got) != 1 || got[0] != "bytes" {
		t.Fatalf("expected Accept-Ranges bytes on partial responses, got %v", got)
	}
}

func TestRegisterDispatcher_CreatesRoute(t *testing.T) {
	mt := newMockTransport()
	reg := abstract.MessageRegistration{
		Name: "test:user:profile:get",
		Handler: func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
			return &abstract.Result{}, nil
		},
		Intent: abstract.Read,
		Input: runtime.Input{
			Schema: dispatch.MustFromJSON([]byte(`{
                                "name": "TestUserGetInput",
                                "fields": {
                                        "arguments": { "name": "arguments", "type": "object", "schema": { "id": "arguments" } }
                                },
                                "schemas": {
                                        "arguments": {
                                                "name": "arguments",
                                                "fields": {
                                                        "user_id": { "name": "user_id", "type": "string" }
                                                }
                                        }
                                }
                        }`)),
		},
	}

	orch := &Interface{
		trans:        mt,
		disp:         &mockDispatcher{},
		regs:         []abstract.MessageRegistration{reg},
		bootstrapped: true,
	}
	orch.installDispatcherRegistrations()

	mt.mu.Lock()
	_, ok := mt.handlers["GET /test/user/profile/get/{user_id}"]
	mt.mu.Unlock()
	if !ok {
		t.Fatal("expected route GET /test/user/profile/get/{user_id} to be registered")
	}
}

func TestRegisterDispatcher_QueryRoute(t *testing.T) {
	mt := newMockTransport()
	reg := abstract.MessageRegistration{
		Name: "test:user:profile:query",
		Handler: func(ctx context.Context, msg abstract.Message) (*abstract.Result, error) {
			return &abstract.Result{}, nil
		},
		Intent: abstract.Query,
	}

	orch := &Interface{
		trans:        mt,
		disp:         &mockDispatcher{},
		regs:         []abstract.MessageRegistration{reg},
		bootstrapped: true,
	}
	orch.installDispatcherRegistrations()

	mt.mu.Lock()
	_, ok := mt.handlers["POST /test/user/profile/query"]
	mt.mu.Unlock()
	if !ok {
		t.Fatal("expected route POST /test/user/profile/query to be registered")
	}
}

func TestDeriveRoute_WithArguments(t *testing.T) {
	path := DeriveRoute("system:blobs:blob:download", []abstract.ArgumentDefinition{{Name: "ns", Type: definition.FieldTypeString}, {Name: "key", Type: definition.FieldTypeString}})
	if path != "/system/blobs/blob/download/{ns}/{key}" {
		t.Fatalf("expected /system/blobs/blob/download/{ns}/{key}, got %s", path)
	}
}

func TestDeriveRoute_NoArguments(t *testing.T) {
	path := DeriveRoute("system:core:health:check", nil)
	if path != "/system/core/health/check" {
		t.Fatalf("expected /system/core/health/check, got %s", path)
	}
}
