package abstract

import (
	"testing"
	"time"
)

func TestSanitizeUploadedContentType(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "invalid", in: "not a type", want: ""},
		{name: "parameters stripped", in: "Text/Plain; charset=UTF-8", want: "text/plain"},
		{name: "html coerced", in: "text/html", want: "application/octet-stream"},
		{name: "svg coerced", in: "image/svg+xml", want: "application/octet-stream"},
		{name: "xml coerced", in: "application/xml", want: "application/octet-stream"},
		{name: "unknown xml suffix coerced", in: "application/atom+xml", want: "application/octet-stream"},
		{name: "javascript coerced", in: "application/javascript", want: "application/octet-stream"},
		{name: "image kept", in: "image/png", want: "image/png"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SanitizeUploadedContentType(tt.in); got != tt.want {
				t.Errorf("SanitizeUploadedContentType(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestInlineSafeContentType(t *testing.T) {
	inline := []string{"image/png", "image/jpeg", "application/pdf", "text/plain", "audio/mpeg", "video/mp4"}
	for _, ct := range inline {
		if !InlineSafeContentType(ct) {
			t.Errorf("InlineSafeContentType(%q) = false, want true", ct)
		}
	}
	attachment := []string{"", "text/html", "image/svg+xml", "application/xhtml+xml", "application/zip", "application/octet-stream"}
	for _, ct := range attachment {
		if InlineSafeContentType(ct) {
			t.Errorf("InlineSafeContentType(%q) = true, want false", ct)
		}
	}
}

func TestBlobETagValue(t *testing.T) {
	tests := []struct {
		name string
		blob Blob
		want string
	}{
		{name: "empty", blob: Blob{}, want: ""},
		{name: "etag", blob: Blob{ETag: "abc123"}, want: `"abc123"`},
		{name: "checksum fallback", blob: Blob{TotalChecksum: "deadbeef"}, want: `"deadbeef"`},
		{name: "quotes and control characters removed", blob: Blob{ETag: "a\"b\r\nc"}, want: `"abc"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.blob.ETagValue(); got != tt.want {
				t.Errorf("ETagValue() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBlobContentDisposition(t *testing.T) {
	tests := []struct {
		name string
		blob Blob
		want string
	}{
		{name: "active type is attachment", blob: Blob{ContentType: "text/html", Name: "index.html"}, want: `attachment; filename=index.html`},
		{name: "inline safe type", blob: Blob{ContentType: "image/png", Name: "pic.png"}, want: `inline; filename=pic.png`},
		{name: "name stripped of directories", blob: Blob{ContentType: "text/plain", Name: "../../etc/passwd"}, want: `inline; filename=passwd`},
		{name: "no name", blob: Blob{ContentType: "application/zip"}, want: "attachment"},
		{name: "empty type", blob: Blob{Name: "file.bin"}, want: `attachment; filename=file.bin`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.blob.ContentDisposition(); got != tt.want {
				t.Errorf("ContentDisposition() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBlobHTTPHeaders(t *testing.T) {
	modified := time.Date(2026, 12, 13, 10, 30, 0, 0, time.UTC)
	blob := Blob{
		ContentType:  "text/plain; charset=utf-8",
		Name:         "notes.txt",
		ETag:         "abc123",
		LastModified: modified,
	}
	headers := blob.HTTPHeaders()

	cases := map[string]string{
		"Content-Type":            "text/plain",
		"Content-Security-Policy": "sandbox",
		"X-Content-Type-Options":  "nosniff",
		"Accept-Ranges":           "bytes",
		"ETag":                    `"abc123"`,
		"Last-Modified":           "Sun, 13 Dec 2026 10:30:00 GMT",
	}
	for key, want := range cases {
		values := headers[key]
		if len(values) != 1 || values[0] != want {
			t.Errorf("header %q = %v, want [%q]", key, values, want)
		}
	}
	if got := headers["Content-Disposition"]; len(got) != 1 || got[0] != "inline; filename=notes.txt" {
		t.Errorf("Content-Disposition = %v", got)
	}
	if got := headers["Cache-Control"]; len(got) != 1 || got[0] != "private, max-age=0, must-revalidate" {
		t.Errorf("Cache-Control = %v", got)
	}

	noValidators := Blob{ContentType: ""}
	noValidatorHeaders := noValidators.HTTPHeaders()
	if _, ok := noValidatorHeaders["ETag"]; ok {
		t.Error("ETag should be omitted when no validator is available")
	}
	if _, ok := noValidatorHeaders["Last-Modified"]; ok {
		t.Error("Last-Modified should be omitted when the time is unknown")
	}
	if got := noValidatorHeaders["Content-Type"]; len(got) != 1 || got[0] != "application/octet-stream" {
		t.Errorf("default Content-Type = %v", got)
	}
}
