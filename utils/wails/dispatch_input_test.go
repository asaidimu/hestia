package wails

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/asaidimu/hestia/core/abstract"
	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
	blobmodel "github.com/asaidimu/hestia/core/system/blobs/model"
)

// A Wails binding decodes JSON numbers as float64, so an integer-typed input
// such as a blob's size must be coerced through the schema-bound pool before
// validation. Without this, system:blobs:blob:begin rejects every staged
// upload with VALIDATION_ERROR.
func TestBuildInputDocumentCoercesBindingNumbers(t *testing.T) {
	schema := dispatch.SchemaFromTypeWithTag[blobmodel.BlobBeginInput]("input")

	doc, err := buildInputDocument(
		context.Background(),
		schema,
		map[string]any{"ns": "audio"},
		map[string]any{"overwrite": "false"},
		map[string]any{
			"key":          "tracks/example.wav",
			"size":         float64(1024),
			"content_type": "audio/wav",
			"block_size":   float64(512),
		},
	)
	if err != nil {
		t.Fatalf("buildInputDocument: %v", err)
	}

	if issues, ok := dispatch.ValidateInputDocument(schema, doc); !ok {
		t.Fatalf("input did not validate: %+v", issues)
	}

	var input blobmodel.BlobBeginInput
	if err := doc.BindToTag(&input, "input"); err != nil {
		t.Fatalf("bind input: %v", err)
	}
	if input.Size != 1024 {
		t.Errorf("size = %d, want 1024", input.Size)
	}
	if input.BlockSize != 512 {
		t.Errorf("block size = %d, want 512", input.BlockSize)
	}
	if input.NS != "audio" || input.Key != "tracks/example.wav" {
		t.Errorf("unexpected identity fields: %+v", input)
	}
}

// The Wails HTTP adapter must forward transport headers into the input
// document's context section. Staged uploads bind X-Session-ID, X-Offset and
// X-Chunk-SHA256 there; forwarding only Content-Type made every chunk fail.
func TestBuildDocLiftsTransportContextHeaders(t *testing.T) {
	schema := dispatch.SchemaFromTypeWithTag[blobmodel.BlobChunkInput]("input")

	req := httptest.NewRequest("POST", "/api/system/blobs/blob/chunk/audio", strings.NewReader("chunk"))
	req.Header.Set("X-Session-ID", "sess_123")
	req.Header.Set("X-Offset", "1024")
	req.Header.Set("X-Chunk-SHA256", "abc123")

	doc, err := buildDoc(
		context.Background(),
		req,
		map[string]string{"ns": "audio"},
		abstract.Input{Schema: schema},
	)
	if err != nil {
		t.Fatalf("buildDoc: %v", err)
	}

	var input blobmodel.BlobChunkInput
	if err := doc.BindToTag(&input, "input"); err != nil {
		t.Fatalf("bind input: %v", err)
	}
	if input.SessionID != "sess_123" {
		t.Errorf("session id = %q, want sess_123", input.SessionID)
	}
	if input.Offset != "1024" {
		t.Errorf("offset = %q, want 1024", input.Offset)
	}
	if input.SHA256 != "abc123" {
		t.Errorf("sha256 = %q, want abc123", input.SHA256)
	}
}
