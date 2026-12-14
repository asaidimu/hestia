package abstract

import (
	"mime"
	"path"
	"strings"
)

// httpTimeFormat is the RFC 7231 IMF-fixdate used by Last-Modified. It mirrors
// http.TimeFormat without pulling net/http into the transport-neutral abstract
// package.
const httpTimeFormat = "Mon, 02 Jan 2006 15:04:05 GMT"

// activeWebContentTypes are the media types a browser may execute as a
// document or script on the serving origin. A blob store accepts them from
// callers, so uploads coerce them to application/octet-stream rather than
// trusting the declared type.
func activeWebContentType(ct string) bool {
	switch ct {
	case "text/html",
		"application/xhtml+xml",
		"image/svg+xml",
		"text/xml",
		"application/xml",
		"application/javascript",
		"text/javascript",
		"application/x-javascript",
		"application/ecmascript",
		"text/ecmascript":
		return true
	}
	return strings.HasSuffix(ct, "+xml") || strings.HasSuffix(ct, "+html")
}

// NormalizeContentType lowercases a media type and strips its parameters. It
// returns "" when ct is empty or not a syntactically valid media type, so a
// caller can fall back to server-side sniffing.
func NormalizeContentType(ct string) string {
	if strings.TrimSpace(ct) == "" {
		return ""
	}
	mediaType, _, err := mime.ParseMediaType(ct)
	if err != nil {
		return ""
	}
	return strings.ToLower(mediaType)
}

// SanitizeUploadedContentType normalizes a caller-declared content type and
// coerces active web content (HTML, SVG, XML, JavaScript) to
// application/octet-stream. An empty result means "let the store sniff".
func SanitizeUploadedContentType(ct string) string {
	normalized := NormalizeContentType(ct)
	if normalized == "" {
		return ""
	}
	if activeWebContentType(normalized) {
		return "application/octet-stream"
	}
	return normalized
}

// InlineSafeContentType reports whether a stored type may be served with
// Content-Disposition: inline. Everything else is an attachment. Active web
// types are never inline, even after upload coercion, because an older blob
// may still carry one.
func InlineSafeContentType(ct string) bool {
	normalized := NormalizeContentType(ct)
	if normalized == "" || activeWebContentType(normalized) {
		return false
	}
	switch normalized {
	case "image/png",
		"image/jpeg",
		"image/gif",
		"image/webp",
		"image/avif",
		"image/bmp",
		"image/x-icon",
		"image/vnd.microsoft.icon",
		"image/tiff",
		"application/pdf",
		"text/plain",
		"text/csv",
		"application/json":
		return true
	}
	return strings.HasPrefix(normalized, "audio/") || strings.HasPrefix(normalized, "video/")
}

// ETagValue returns a quoted strong validator for the blob. It prefers the
// caller-supplied ETag and falls back to the full-blob checksum. The result is
// "" when no validator is available.
func (b *Blob) ETagValue() string {
	value := strings.TrimSpace(b.ETag)
	if value == "" {
		value = strings.TrimSpace(b.TotalChecksum)
	}
	if value == "" {
		return ""
	}
	value = strings.Map(func(r rune) rune {
		if r == '"' || r == '\r' || r == '\n' {
			return -1
		}
		return r
	}, value)
	if value == "" {
		return ""
	}
	return `"` + value + `"`
}

// LastModifiedValue renders the blob's modification time in HTTP date form, or
// "" when the time is unknown.
func (b *Blob) LastModifiedValue() string {
	if b.LastModified.IsZero() {
		return ""
	}
	return b.LastModified.UTC().Format(httpTimeFormat)
}

// ContentDisposition returns the response disposition for the blob: inline
// only for the conservative media allow-list, attachment otherwise. The
// stored key is used as the download filename when it has a safe base name.
func (b *Blob) ContentDisposition() string {
	disposition := "attachment"
	if InlineSafeContentType(b.ContentType) {
		disposition = "inline"
	}
	if name := safeBlobFilename(b.Name); name != "" {
		if formatted := mime.FormatMediaType(disposition, map[string]string{"filename": name}); formatted != "" {
			disposition = formatted
		}
	}
	return disposition
}

// HTTPHeaders returns the transport-neutral response headers for a blob body.
// It deliberately excludes Content-Range, which belongs to a ranged response.
func (b *Blob) HTTPHeaders() map[string][]string {
	contentType := NormalizeContentType(b.ContentType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	headers := map[string][]string{
		"Content-Type":            {contentType},
		"Content-Disposition":     {b.ContentDisposition()},
		"Content-Security-Policy": {"sandbox"},
		"X-Content-Type-Options":  {"nosniff"},
		"Accept-Ranges":           {"bytes"},
		// Blobs are authenticated, mutable by key (metadata and overwrite),
		// so caches must revalidate instead of serving a stale body.
		"Cache-Control": {"private, max-age=0, must-revalidate"},
	}
	if etag := b.ETagValue(); etag != "" {
		headers["ETag"] = []string{etag}
	}
	if lastModified := b.LastModifiedValue(); lastModified != "" {
		headers["Last-Modified"] = []string{lastModified}
	}
	return headers
}

// safeBlobFilename extracts a header-safe base name from a blob key. Directory
// components are dropped so a key can never direct the browser outside the
// download directory or smuggle control characters into a header.
func safeBlobFilename(name string) string {
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || name == "/" {
		return ""
	}
	return name
}
