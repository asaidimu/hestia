package http

import (
	"strings"
	"testing"
	"time"

	"github.com/asaidimu/hestia/core/abstract"
)

func TestBlobResponseHeadersAndDisposition(t *testing.T) {
	blob := abstract.Blob{
		Data:         []byte("<script>alert(1)</script>"),
		ContentType:  "text/html",
		Name:         "evil.html",
		ETag:         "abc123",
		LastModified: time.Date(2026, 12, 13, 10, 30, 0, 0, time.UTC),
		Size:         int64(len("<script>alert(1)</script>")),
	}
	resp := blobResponse(blob)

	if resp.Status != statusOK {
		t.Fatalf("status = %d, want %d", resp.Status, statusOK)
	}
	if got := headerValue(resp.Headers, "Content-Disposition"); got != "attachment; filename=evil.html" {
		t.Errorf("Content-Disposition = %q", got)
	}
	if got := headerValue(resp.Headers, "Content-Security-Policy"); got != "sandbox" {
		t.Errorf("Content-Security-Policy = %q", got)
	}
	if got := headerValue(resp.Headers, "X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", got)
	}
	if got := headerValue(resp.Headers, "ETag"); got != `"abc123"` {
		t.Errorf("ETag = %q", got)
	}
	if got := headerValue(resp.Headers, "Last-Modified"); got != "Sun, 13 Dec 2026 10:30:00 GMT" {
		t.Errorf("Last-Modified = %q", got)
	}
	if _, ok := resp.Headers["Content-Range"]; ok {
		t.Error("full response must not carry Content-Range")
	}
}

func TestBlobResponseNotModified(t *testing.T) {
	blob := abstract.Blob{
		NotModified: true,
		ETag:        "abc123",
		Name:        "notes.txt",
		ContentType: "text/plain",
	}
	resp := blobResponse(blob)

	if resp.Status != statusNotModified {
		t.Fatalf("status = %d, want %d", resp.Status, statusNotModified)
	}
	if resp.Body != nil {
		t.Errorf("304 response carried a body: %v", resp.Body)
	}
	if got := headerValue(resp.Headers, "ETag"); got != `"abc123"` {
		t.Errorf("ETag = %q", got)
	}
}

func TestBlobResponseRange(t *testing.T) {
	blob := abstract.Blob{
		Data:        []byte("ell"),
		ContentType: "text/plain",
		Range:       &abstract.ByteRange{Start: 1, End: 3, Total: 5},
		Size:        3,
	}
	resp := blobResponse(blob)

	if resp.Status != statusPartialContent {
		t.Fatalf("status = %d, want %d", resp.Status, statusPartialContent)
	}
	if got := headerValue(resp.Headers, "Content-Range"); got != "bytes 1-3/5" {
		t.Errorf("Content-Range = %q", got)
	}
}

func headerValue(headers map[string][]string, key string) string {
	values := headers[key]
	if len(values) == 0 {
		return ""
	}
	return strings.Join(values, ", ")
}
