package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/valyala/fasthttp"

	"github.com/asaidimu/hestia/core/abstract"
)

func newCtx(method, path string) *fasthttp.RequestCtx {
	ctx := new(fasthttp.RequestCtx)
	ctx.Request.Header.SetMethod(method)
	ctx.Request.SetRequestURI(path)
	return ctx
}

func TestExtractPathParams(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		path    string
		want    map[string]string
	}{
		{"single param", "/users/{id}", "/users/123", map[string]string{"id": "123"}},
		{"multiple params", "/{a}/x/{b}", "/foo/x/bar", map[string]string{"a": "foo", "b": "bar"}},
		{"no params", "/static", "/static", map[string]string{}},
		{"no match", "/users/{id}", "/items/123", nil},
		// Blob keys carry slashes; a trailing catch-all consumes them.
		{"catch-all single segment", "/blobs/upload/{ns}/{key*}", "/blobs/upload/audio/x.wav", map[string]string{"ns": "audio", "key": "x.wav"}},
		{"catch-all nested key", "/blobs/upload/{ns}/{key*}", "/blobs/upload/audio/tracks/x.wav", map[string]string{"ns": "audio", "key": "tracks/x.wav"}},
		{"catch-all empty remainder", "/blobs/upload/{ns}/{key*}", "/blobs/upload/audio", map[string]string{"ns": "audio", "key": ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExtractPathParams(tt.pattern, tt.path)
			if tt.want == nil {
				if got != nil {
					t.Errorf("want nil, got %v", got)
				}
				return
			}
			if len(got) != len(tt.want) {
				t.Fatalf("len = %d, want %d: got %v", len(got), len(tt.want), got)
			}
			for k, v := range tt.want {
				if got[k] != v {
					t.Errorf("params[%q] = %q, want %q", k, got[k], v)
				}
			}
		})
	}
}

func TestCORS(t *testing.T) {
	transport := NewTransport(TransportOptions{Addr: ":0"})
	transport.Handle("GET /test", func(ctx2 context.Context, req abstract.Request) (abstract.Response, error) {
		return abstract.Response{Status: 200, Body: "ok"}, nil
	})

	ctx := newCtx("OPTIONS", "/test")
	ctx.Request.Header.Set("Origin", "http://example.com")
	ctx.Request.Header.Set("Host", "example.com")
	transport.serveHTTP(ctx)

	if string(ctx.Response.Header.Peek("Access-Control-Allow-Origin")) == "" {
		t.Error("CORS headers not set on OPTIONS")
	}
	if string(ctx.Response.Header.Peek("Access-Control-Allow-Credentials")) != "true" {
		t.Error("expected Allow-Credentials for same-origin request")
	}
	if ctx.Response.StatusCode() != fasthttp.StatusNoContent {
		t.Errorf("status = %d, want 204", ctx.Response.StatusCode())
	}
}

func TestCORSAllowlist(t *testing.T) {
	transport := NewTransport(TransportOptions{
		Addr:           ":0",
		AllowedOrigins: []string{"https://trusted.example.com"},
	})
	transport.Handle("GET /test", func(ctx2 context.Context, req abstract.Request) (abstract.Response, error) {
		return abstract.Response{Status: 200, Body: "ok"}, nil
	})

	t.Run("allowed cross-origin with credentials", func(t *testing.T) {
		ctx := newCtx("GET", "/test")
		ctx.Request.Header.Set("Origin", "https://trusted.example.com")
		ctx.Request.Header.Set("Host", "api.hestia.local")
		transport.serveHTTP(ctx)

		origin := string(ctx.Response.Header.Peek("Access-Control-Allow-Origin"))
		if origin != "https://trusted.example.com" {
			t.Errorf("origin = %q, want https://trusted.example.com", origin)
		}
		if string(ctx.Response.Header.Peek("Access-Control-Allow-Credentials")) != "true" {
			t.Error("allowlisted origins must receive Allow-Credentials so cookie-authenticated SSE works")
		}
	})

	t.Run("blocked origin", func(t *testing.T) {
		ctx := newCtx("GET", "/test")
		ctx.Request.Header.Set("Origin", "https://evil.example.com")
		transport.serveHTTP(ctx)

		if string(ctx.Response.Header.Peek("Access-Control-Allow-Origin")) != "" {
			t.Error("should not set CORS for blocked origin")
		}
	})

	t.Run("dynamic add and remove", func(t *testing.T) {
		cl := transport.CORSAllowlist()
		cl.Add("https://dynamic.example.com")

		ctx := newCtx("GET", "/test")
		ctx.Request.Header.Set("Origin", "https://dynamic.example.com")
		ctx.Request.Header.Set("Host", "api.hestia.local")
		transport.serveHTTP(ctx)

		if string(ctx.Response.Header.Peek("Access-Control-Allow-Origin")) != "https://dynamic.example.com" {
			t.Error("should allow dynamically added origin")
		}

		cl.Remove("https://dynamic.example.com")
		ctx2 := newCtx("GET", "/test")
		ctx2.Request.Header.Set("Origin", "https://dynamic.example.com")
		transport.serveHTTP(ctx2)

		if string(ctx2.Response.Header.Peek("Access-Control-Allow-Origin")) != "" {
			t.Error("should block removed origin")
		}
	})
}

func TestCORSPreflightAllowsResumableUploadHeaders(t *testing.T) {
	transport := NewTransport(TransportOptions{
		Addr:           ":0",
		AllowedOrigins: []string{"wails://localhost"},
	})
	transport.Handle("POST /api/system/blobs/blob/chunk", func(context.Context, abstract.Request) (abstract.Response, error) {
		return abstract.Response{Status: 200}, nil
	})

	ctx := newCtx("OPTIONS", "/api/system/blobs/blob/chunk")
	ctx.Request.Header.Set("Origin", "wails://localhost")
	ctx.Request.Header.Set("Access-Control-Request-Method", "POST")
	ctx.Request.Header.Set("Access-Control-Request-Headers", "content-type,x-session-id,x-offset,x-chunk-sha256")
	transport.serveHTTP(ctx)

	if ctx.Response.StatusCode() != fasthttp.StatusNoContent {
		t.Fatalf("status = %d, want 204", ctx.Response.StatusCode())
	}
	allowed := strings.ToLower(string(ctx.Response.Header.Peek("Access-Control-Allow-Headers")))
	for _, header := range []string{"content-type", "x-session-id", "x-offset", "x-chunk-sha256"} {
		if !strings.Contains(allowed, header) {
			t.Errorf("Access-Control-Allow-Headers = %q, want %q", allowed, header)
		}
	}
}

func TestCorrelationID(t *testing.T) {
	t.Run("generates ID when none provided", func(t *testing.T) {
		transport := NewTransport(TransportOptions{Addr: ":0"})
		transport.Handle("GET /ping", func(ctx2 context.Context, req abstract.Request) (abstract.Response, error) {
			return abstract.Response{Status: 200, Body: "ok"}, nil
		})

		ctx := newCtx("GET", "/ping")
		transport.serveHTTP(ctx)

		id := ctx.Response.Header.Peek("X-Request-ID")
		if len(id) == 0 {
			t.Error("expected X-Request-ID to be set")
		}
	})

	t.Run("preserves existing X-Request-ID", func(t *testing.T) {
		transport := NewTransport(TransportOptions{Addr: ":0"})
		transport.Handle("GET /ping", func(ctx2 context.Context, req abstract.Request) (abstract.Response, error) {
			return abstract.Response{Status: 200, Body: "ok"}, nil
		})

		ctx := newCtx("GET", "/ping")
		ctx.Request.Header.Set("X-Request-ID", "my-id")
		transport.serveHTTP(ctx)

		if string(ctx.Response.Header.Peek("X-Request-ID")) != "my-id" {
			t.Errorf("got %q, want my-id", ctx.Response.Header.Peek("X-Request-ID"))
		}
	})
}

func TestWriteSuccess(t *testing.T) {
	t.Run("writes status and JSON body", func(t *testing.T) {
		transport := NewTransport(TransportOptions{Addr: ":0"})
		ctx := newCtx("GET", "/")
		transport.writeSuccess(ctx, abstract.Response{Status: 201, Body: map[string]string{"foo": "bar"}})

		if ctx.Response.StatusCode() != 201 {
			t.Errorf("status = %d, want 201", ctx.Response.StatusCode())
		}
		var body map[string]any
		if err := json.Unmarshal(ctx.Response.Body(), &body); err != nil {
			t.Fatalf("json error: %v", err)
		}
		if _, ok := body["data"]; !ok {
			t.Error("missing 'data' key")
		}
	})

	t.Run("no content returns 204", func(t *testing.T) {
		transport := NewTransport(TransportOptions{Addr: ":0"})
		ctx := newCtx("GET", "/")
		transport.writeSuccess(ctx, abstract.Response{Status: 204})

		if ctx.Response.StatusCode() != 204 {
			t.Errorf("status = %d, want 204", ctx.Response.StatusCode())
		}
		if len(ctx.Response.Body()) != 0 {
			t.Error("expected empty body")
		}
	})

	t.Run("raw bytes body", func(t *testing.T) {
		transport := NewTransport(TransportOptions{Addr: ":0"})
		ctx := newCtx("GET", "/")
		transport.writeSuccess(ctx, abstract.Response{
			Status: 200,
			Body:   []byte("raw data"),
			Headers: map[string][]string{
				"Content-Type": {"application/octet-stream"},
			},
		})

		if string(ctx.Response.Body()) != "raw data" {
			t.Errorf("body = %q, want raw data", ctx.Response.Body())
		}
	})
}

func TestWriteSuccess_StreamedBlobContentLength(t *testing.T) {
	transport := NewTransport(TransportOptions{Addr: ":0"})
	ctx := newCtx("GET", "/blobs/ns/key")
	body := []byte("0123456789")

	transport.writeSuccess(ctx, abstract.Response{
		Status: fasthttp.StatusOK,
		Body:   &streamedBlobBody{Reader: bytes.NewReader(body), Size: int64(len(body))},
	})

	// SetBodyStreamWriter defaults to an unknown length, which fasthttp frames
	// with chunked transfer encoding. Media clients need Content-Length to seek,
	// so the blob writer must restore the known size.
	if got := ctx.Response.Header.ContentLength(); got != len(body) {
		t.Fatalf("Content-Length = %d, want %d", got, len(body))
	}
	if got := string(ctx.Response.Header.Peek("Transfer-Encoding")); got != "" {
		t.Fatalf("Transfer-Encoding = %q, want none", got)
	}
}

func TestWriteError(t *testing.T) {
	t.Run("known system error", func(t *testing.T) {
		transport := NewTransport(TransportOptions{Addr: ":0"})
		ctx := newCtx("GET", "/")
		sysErr := common.NewSystemError("NOT_FOUND", "test not found")
		transport.writeError(ctx, sysErr, abstract.Response{})

		if ctx.Response.StatusCode() != 404 {
			t.Errorf("status = %d, want 404", ctx.Response.StatusCode())
		}
	})

	t.Run("plain error maps to 500", func(t *testing.T) {
		transport := NewTransport(TransportOptions{Addr: ":0"})
		ctx := newCtx("GET", "/")
		transport.writeError(ctx, errors.New("something broke"), abstract.Response{})

		if ctx.Response.StatusCode() != 500 {
			t.Errorf("status = %d, want 500", ctx.Response.StatusCode())
		}
	})
}

// rangeError mimics blobs.RangeNotSatisfiableError: it keeps a SystemError in
// its unwrap chain for the code/message while declaring the status and the
// RFC-required Content-Range header for a 416 response.
type rangeError struct{ size int64 }

func (e rangeError) Error() string { return "range not satisfiable" }
func (e rangeError) Unwrap() error {
	return common.NewSystemError("RANGE_NOT_SATISFIABLE", e.Error())
}
func (e rangeError) HTTPStatus() int { return fasthttp.StatusRequestedRangeNotSatisfiable }
func (e rangeError) HTTPHeaders() map[string][]string {
	return map[string][]string{"Content-Range": {fmt.Sprintf("bytes */%d", e.size)}}
}

func TestWriteError_ExplicitStatusAndHeaders(t *testing.T) {
	transport := NewTransport(TransportOptions{Addr: ":0"})
	ctx := newCtx("GET", "/blobs/ns/key")
	transport.writeError(ctx, rangeError{size: 250}, abstract.Response{})

	if ctx.Response.StatusCode() != fasthttp.StatusRequestedRangeNotSatisfiable {
		t.Errorf("status = %d, want 416", ctx.Response.StatusCode())
	}
	if got := string(ctx.Response.Header.Peek("Content-Range")); got != "bytes */250" {
		t.Errorf("Content-Range = %q, want %q", got, "bytes */250")
	}
	var body struct {
		Error struct{ Code string `json:"code"` } `json:"error"`
	}
	if err := json.Unmarshal(ctx.Response.Body(), &body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if body.Error.Code != "RANGE_NOT_SATISFIABLE" {
		t.Errorf("error code = %q, want RANGE_NOT_SATISFIABLE", body.Error.Code)
	}
}

func TestCodeToStatusFn(t *testing.T) {
	tests := []struct {
		code string
		want int
	}{
		{"NOT_FOUND", 404},
		{"ALREADY_EXISTS", 409},
		{"VALIDATION_ERROR", 400},
		{"UNAUTHORIZED", 401},
		{"FORBIDDEN", 403},
		{"NOT_IMPLEMENTED", 501},
		{"RANGE_NOT_SATISFIABLE", 416},
		{"SERVICE_UNAVAILABLE", 503},
		{"", 500},
		{"UNKNOWN_CODE", 500},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			got := codeToStatusFn(tt.code)
			if got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestSystemErrorToStatus(t *testing.T) {
	tests := []struct {
		name string
		code string
		want int
	}{
		{"NOT_FOUND", "NOT_FOUND", 404},
		{"ALREADY_EXISTS", "ALREADY_EXISTS", 409},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sysErr := common.NewSystemError(tt.code, tt.name)
			got := systemErrorToStatus(sysErr)
			if got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestClientIP(t *testing.T) {
	t.Run("default ignores proxy headers (S-7)", func(t *testing.T) {
		tr := &HTTPTransport{}
		ctx := newCtx("GET", "/")
		ctx.Request.Header.Set("X-Forwarded-For", "1.2.3.4")
		ctx.Request.Header.Set("X-Real-IP", "5.6.7.8")
		if ip := tr.clientIP(ctx); ip == "1.2.3.4" || ip == "5.6.7.8" {
			t.Errorf("proxy headers must be ignored without trusted hops, got %q", ip)
		}
	})

	t.Run("one trusted hop takes the proxy-reported client", func(t *testing.T) {
		tr := &HTTPTransport{trustedProxyHops: 1}
		ctx := newCtx("GET", "/")
		ctx.Request.Header.Set("X-Forwarded-For", "1.2.3.4, 10.0.0.1")
		if ip := tr.clientIP(ctx); ip != "10.0.0.1" {
			t.Errorf("got %q, want 10.0.0.1 (right-most proxy-contributed entry)", ip)
		}
	})

	t.Run("header shorter than the trust chain falls back to RemoteAddr", func(t *testing.T) {
		tr := &HTTPTransport{trustedProxyHops: 3}
		ctx := newCtx("GET", "/")
		ctx.Request.Header.Set("X-Forwarded-For", "1.2.3.4, 10.0.0.1")
		if ip := tr.clientIP(ctx); ip == "1.2.3.4" || ip == "10.0.0.1" {
			t.Errorf("untrustworthy header must be ignored, got %q", ip)
		}
	})

	t.Run("one hop X-Real-IP fallback", func(t *testing.T) {
		tr := &HTTPTransport{trustedProxyHops: 1}
		ctx := newCtx("GET", "/")
		ctx.Request.Header.Set("X-Real-IP", "5.6.7.8")
		if ip := tr.clientIP(ctx); ip != "5.6.7.8" {
			t.Errorf("got %q, want 5.6.7.8", ip)
		}
	})

	t.Run("RemoteAddr fallback", func(t *testing.T) {
		tr := &HTTPTransport{}
		ctx := newCtx("GET", "/")
		if ip := tr.clientIP(ctx); ip == "" {
			t.Error("expected non-empty RemoteAddr")
		}
	})
}

func TestSplitPattern(t *testing.T) {
	method, path := splitPattern("GET /api/users")
	if method != "GET" || path != "/api/users" {
		t.Errorf("got %q %q, want GET /api/users", method, path)
	}
	method, path = splitPattern("/no-method")
	if method != "" || path != "/no-method" {
		t.Errorf("got %q %q, want \"\" /no-method", method, path)
	}
}

func TestMapSameSite(t *testing.T) {
	if got := mapSameSite(abstract.SameSiteStrictMode); got != fasthttp.CookieSameSiteStrictMode {
		t.Errorf("strict: got %d", got)
	}
	if got := mapSameSite(abstract.SameSiteLaxMode); got != fasthttp.CookieSameSiteLaxMode {
		t.Errorf("lax: got %d", got)
	}
	if got := mapSameSite(abstract.SameSiteNoneMode); got != fasthttp.CookieSameSiteNoneMode {
		t.Errorf("none: got %d", got)
	}
	if got := mapSameSite(0); got != fasthttp.CookieSameSiteStrictMode {
		t.Errorf("default: got %d", got)
	}
}

// A-6: feature-scoped codes must map by condition family instead of
// collapsing into an opaque 500.
func TestCodeToStatusFallbackConvention(t *testing.T) {
	cases := []struct {
		code string
		want int
	}{
		{"WORKFLOW_INVALID_NODES", 400},
		{"SCHEDULE_INVALID_CRON", 400},
		{"POLICY_EXPRESSION_REQUIRED", 400},
		{"BLOB_CHUNK_NOT_FOUND", 404},
		{"SCHEDULE_FORBIDDEN_OWNER", 403},
		{"USER_ACCOUNT_DISABLED", 403},
		{"COLLECTION_ALREADY_EXISTS", 409},
		{"SESSION_EXPIRED", 401},
		{"AUTH_LOGIN_RATE_LIMITED", 429},
		{"TENANT_SHUTTING_DOWN", 503},
		{"WORKFLOW_STEP_UNSUPPORTED", 501},
		// no family match: stays 500
		{"SOMETHING_ODD", 500},
		{"", 500},
		// exact map entries still win over the convention
		{"NOT_FOUND", 404},
		{"RATE_LIMITED", 429},
		{"FORBIDDEN", 403},
	}
	for _, tc := range cases {
		if got := codeToStatusFn(tc.code); got != tc.want {
			t.Errorf("codeToStatusFn(%q) = %d, want %d", tc.code, got, tc.want)
		}
	}
}
