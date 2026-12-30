package http

import (
        "bufio"
        "context"
        "encoding/json"
        "errors"
        "fmt"
        "io"
        "io/fs"
        "mime"
        "net"
        "path/filepath"
        "runtime"
        "strings"
        "sync"
        "time"

        "github.com/asaidimu/go-anansi/v8/core/common"
        "github.com/google/uuid"
        "github.com/valyala/fasthttp"
        "github.com/valyala/fasthttp/fasthttputil"
        "go.uber.org/zap"

        "github.com/asaidimu/hestia/core/abstract"
        hestiaruntime "github.com/asaidimu/hestia/core/runtime"
)

type Logger interface {
        Info(msg string, fields ...zap.Field)
        Warn(msg string, fields ...zap.Field)
        Error(msg string, fields ...zap.Field)
}

type TransportOptions struct {
        Addr             string
        Logger           Logger
        APIPrefix        string
        StaticFS         fs.FS
        AllowedOrigins   []string
        TrustedProxyHops int
}

// CORSAllowlist manages allowed origins for CORS, safe for concurrent use.
type CORSAllowlist struct {
        mu      sync.RWMutex
        origins []string
}

func NewCORSAllowlist(origins []string) *CORSAllowlist {
        cp := make([]string, len(origins))
        copy(cp, origins)
        return &CORSAllowlist{origins: cp}
}

func (c *CORSAllowlist) Allowed(origin string) bool {
        c.mu.RLock()
        defer c.mu.RUnlock()
        for _, o := range c.origins {
                if o == origin {
                        return true
                }
        }
        return false
}

func (c *CORSAllowlist) Add(origin string) {
        c.mu.Lock()
        defer c.mu.Unlock()
        c.origins = append(c.origins, origin)
}

func (c *CORSAllowlist) Remove(origin string) {
        c.mu.Lock()
        defer c.mu.Unlock()
        for i, o := range c.origins {
                if o == origin {
                        c.origins = append(c.origins[:i], c.origins[i+1:]...)
                        return
                }
        }
}

func (c *CORSAllowlist) List() []string {
        c.mu.RLock()
        defer c.mu.RUnlock()
        cp := make([]string, len(c.origins))
        copy(cp, c.origins)
        return cp
}

type HTTPTransport struct {
        addr             string
        logger           Logger
        apiPrefix        string
        staticFS         fs.FS
        server           *fasthttp.Server
        router           *pathTrie
        corsList         *CORSAllowlist
        trustedProxyHops int
        bodyLimits       map[string]int64
        writeTimeout     time.Duration

        // mu guards the listener address. Start publishes the actual bound
        // address (useful when addr uses port 0) before it begins serving.
        mu        sync.RWMutex
        boundAddr string
}

func NewTransport(opts TransportOptions) *HTTPTransport {
        ac := opts.AllowedOrigins
        if ac == nil {
                ac = defaultAllowedOrigins()
        }
        return &HTTPTransport{
                addr:             opts.Addr,
                logger:           opts.Logger,
                apiPrefix:        opts.APIPrefix,
                staticFS:         opts.StaticFS,
                router:           newPathTrie(),
                corsList:         NewCORSAllowlist(ac),
                trustedProxyHops: opts.TrustedProxyHops,
                bodyLimits:       make(map[string]int64),
        }
}

func defaultAllowedOrigins() []string {
        return []string{}
}

func (t *HTTPTransport) SetAllowedOrigins(origins []string) {
        t.corsList = NewCORSAllowlist(origins)
}

func (t *HTTPTransport) CORSAllowlist() *CORSAllowlist {
        return t.corsList
}

func (t *HTTPTransport) Handle(pattern string, handler abstract.Handler, opts ...abstract.RouteOption) {
        var ro abstract.RouteOptions
        for _, o := range opts {
                o(&ro)
        }
        method, path := splitPattern(pattern)
        t.router.insert(method, path, routeEntry{handler: handler, streamingBody: ro.StreamingBody})
}

const (
        // maxRequestBodySize caps a single request body at the largest per-op
        // blob ceiling (maxUploadChunkBytes = 256 MiB). fasthttp's default is
        // only 4 MiB, which would break resumable-upload chunks. With
        // StreamRequestBody enabled the server never buffers the whole body;
        // every non-blob route is additionally capped at defaultBodyLimit by
        // the transport (S-8).
        maxRequestBodySize = 256 << 20

        // defaultBodyLimit caps request bodies for every route without an
        // explicit override; the large allowance is reserved for blob upload
        // routes via SetBodyLimit.
        defaultBodyLimit = 8 << 20
)

// Server timeouts and connection caps (S-8): fasthttp ships with none
// of these set, which exposes slowloris-style connection exhaustion
// and unbounded goroutine fan-out.
const (
        serverReadTimeout   = 30 * time.Second
        serverWriteTimeout  = 60 * time.Second
        serverIdleTimeout   = 120 * time.Second
        serverMaxConnsPerIP = 500
        serverConcurrency   = 1024
)

func (t *HTTPTransport) Start() error {
        t.writeTimeout = serverWriteTimeout
        t.server = &fasthttp.Server{
                Handler: t.serveHTTP,
                // S-8: bound memory and connection lifetime. StreamRequestBody keeps
                // request bodies off the heap until a handler asks for them, and the
                // global ceiling matches the largest per-op blob limit.
                MaxRequestBodySize: maxRequestBodySize,
                StreamRequestBody:  true,
                ReadTimeout:        serverReadTimeout,
                // WriteTimeout is applied per request by headerReceived instead of
                // globally: SSE responses must not inherit the normal-response
                // deadline, because fasthttp sets it once before the body stream
                // starts and never extends it (see headerReceived).
                WriteTimeout:   0,
                IdleTimeout:    serverIdleTimeout,
                MaxConnsPerIP:  serverMaxConnsPerIP,
                Concurrency:    serverConcurrency,
                HeaderReceived: t.headerReceived,
        }

        // Bind synchronously so Addr reports the real port (addr may use
        // port 0) as soon as Start returns, then serve in the background.
        listener, err := net.Listen("tcp", t.addr)
        if err != nil {
                return err
        }
        t.mu.Lock()
        t.boundAddr = listener.Addr().String()
        t.mu.Unlock()

        go func() {
                if err := t.server.Serve(listener); err != nil {
                        if t.logger != nil {
                                t.logger.Error("HTTP transport stopped", zap.Error(err))
                        }
                }
        }()
        return nil
}

// Addr returns the actual bound listen address. Before Start it returns the
// configured address, which may still contain port 0.
func (t *HTTPTransport) Addr() string {
        t.mu.RLock()
        bound := t.boundAddr
        t.mu.RUnlock()
        if bound != "" {
                return bound
        }
        return t.addr
}

// headerReceived selects the per-request write timeout. fasthttp applies
// Server.WriteTimeout as one absolute deadline before the response body is
// written, so a long-lived SSE response would be cut off at the normal
// response timeout. Streams are therefore exempt; everything else keeps the
// slow-client bound. The Accept header is what every SSE client (fetch-based
// and native EventSource) already sends.
func (t *HTTPTransport) headerReceived(h *fasthttp.RequestHeader) fasthttp.RequestConfig {
        if strings.Contains(strings.ToLower(string(h.Peek("Accept"))), "text/event-stream") {
                return fasthttp.RequestConfig{}
        }
        return fasthttp.RequestConfig{WriteTimeout: serverWriteTimeout}
}

func (t *HTTPTransport) Shutdown(ctx context.Context) error {
        if t.server == nil {
                return nil
        }
        return t.server.Shutdown()
}

func (t *HTTPTransport) serveHTTP(ctx *fasthttp.RequestCtx) {
        defer func() {
                if r := recover(); r != nil {
                        stack := make([]byte, 4096)
                        n := runtime.Stack(stack, false)
                        if t.logger != nil {
                                t.logger.Error("panic recovered in HTTP handler",
                                        zap.Any("panic", r),
                                        zap.ByteString("stack", stack[:n]),
                                        zap.String("method", string(ctx.Method())),
                                        zap.String("path", string(ctx.Path())),
                                        zap.String("request_id", string(ctx.Request.Header.Peek("X-Request-ID"))),
                                )
                        }
                        // @note #err-20261103-5 issue : Panic response body omits the request ID
                        // @status resolved
                        // @priority low
                        // @tags #errors #observability
                        // @created 2026-11-03
                        // @author ai-code-reviewer
                        // @see #err-20261103-7
                        //
                        // Resolved: panic responses now include metadata.request so they
                        // preserve the same request-ID correlation as other error paths.
                        requestID := string(ctx.Request.Header.Peek("X-Request-ID"))
                        ctx.SetStatusCode(fasthttp.StatusInternalServerError)
                        ctx.Response.Header.Set("Content-Type", "application/json")
                        _ = json.NewEncoder(ctx).Encode(map[string]any{
                                "error": responseErrorBody{
                                        Code:    "INTERNAL_ERROR",
                                        Message: "internal server error",
                                },
                                "metadata": map[string]any{
                                        "timestamp": time.Now().Format(time.RFC3339),
                                        "request":   requestID,
                                },
                        })
                }
        }()

        t.cors(ctx)
        if string(ctx.Method()) == "OPTIONS" {
                ctx.SetStatusCode(fasthttp.StatusNoContent)
                return
        }

        correlationID(ctx)

        method := string(ctx.Method())
        path := string(ctx.Path())

        entry, params, ok := t.router.lookup(method, path)
        if ok {
                // S-8: per-route body ceiling. fasthttp enforces the global cap
                // while streaming; this check keeps every non-blob route to the
                // small default without ever reading the body. Streaming-body
                // routes skip the small default — the point of a streamed
                // import is a long-lived body — and fall back to the global
                // ceiling, which fasthttp enforces incrementally as the handler
                // reads.
                limit := int64(defaultBodyLimit)
                if entry.streamingBody {
                        limit = int64(maxRequestBodySize)
                }
                if custom, has := t.bodyLimits[method+" "+path]; has {
                        limit = custom
                }
                if cl := int64(ctx.Request.Header.ContentLength()); cl > limit {
                        t.writeJSON(ctx, fasthttp.StatusRequestEntityTooLarge, map[string]any{
                                "error": map[string]any{"code": "PAYLOAD_TOO_LARGE", "message": "request body exceeds the route limit"},
                        })
                        return
                }

                cookies := make(map[string]string)
                ctx.Request.Header.VisitAllCookie(func(k, v []byte) {
                        cookies[string(k)] = string(v)
                })

                req := abstract.Request{
                        Operation:  method + " " + path,
                        PathParams: params,
                        Query:      queryArgsToMap(ctx.QueryArgs()),
                        Headers:    headersToMap(&ctx.Request.Header),
                        Cookies:    cookies,
                        ClientIP:   t.clientIP(ctx),
                        UserAgent:  string(ctx.UserAgent()),
                        RequestID:  string(ctx.Request.Header.Peek("X-Request-ID")),
                }
                if entry.streamingBody {
                        // Streaming route: hand over the raw body reader. Calling
                        // ctx.Request.Body() here would force fasthttp to buffer
                        // the whole body first, defeating the point.
                        req.BodyStream = ctx.RequestBodyStream()
                } else {
                        req.Body = ctx.Request.Body()
                }
                resp, err := entry.handler(ctx, req)
                if err != nil {
                        t.writeError(ctx, err, resp)
                        return
                }
                t.writeSuccess(ctx, resp)
                return
        }

        if t.staticFS != nil {
                if t.apiPrefix != "" && strings.HasPrefix(path, t.apiPrefix) {
                        t.writeJSON(ctx, fasthttp.StatusNotFound, map[string]any{
                                "error": map[string]any{"code": "NOT_FOUND", "message": "no matching route"},
                        })
                        return
                }
                t.serveStatic(ctx, path)
                return
        }

        t.writeJSON(ctx, fasthttp.StatusNotFound, map[string]any{
                "error": map[string]any{"code": "NOT_FOUND", "message": "no matching route"},
        })
}

func (t *HTTPTransport) cors(ctx *fasthttp.RequestCtx) {
        origin := string(ctx.Request.Header.Peek("Origin"))
        if origin == "" {
                return
        }

        host := string(ctx.Request.Header.Peek("Host"))
        sameOrigin := host != "" && (origin == "http://"+host || origin == "https://"+host)

        allowed := sameOrigin || t.corsList.Allowed(origin)
        if !allowed {
                return
        }

        ctx.Response.Header.Set("Access-Control-Allow-Origin", origin)
        ctx.Response.Header.Set("Access-Control-Allow-Methods", "GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS")
        // Media elements send Range/Icy-Metadata/conditional headers when they
        // stream a blob cross-origin. Resumable uploads send X-Session-ID,
        // X-Offset and X-Chunk-SHA256. Omitting any of these fails preflight
        // before the request is ever negotiated ("Load failed" in WebKit).
        ctx.Response.Header.Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-API-Key, x-api-key, X-Session-ID, X-Offset, X-Chunk-SHA256, Range, Icy-Metadata, If-Range, If-None-Match, If-Modified-Since")
        ctx.Response.Header.Set("Access-Control-Expose-Headers", "Accept-Ranges, Content-Length, Content-Range, Content-Type")
        ctx.Response.Header.Set("Access-Control-Max-Age", "600")
        ctx.Response.Header.Set("Vary", "Origin")
        // Credentialed cross-origin requests are permitted only for origins on
        // the explicit allowlist (same-origin is always trusted). Without this,
        // cookie-authenticated SSE clients fail CORS preflight from a dashboard
        // on an allowlisted origin.
        ctx.Response.Header.Set("Access-Control-Allow-Credentials", "true")
}

func correlationID(ctx *fasthttp.RequestCtx) {
        id := ctx.Request.Header.Peek("X-Request-ID")
        if len(id) == 0 {
                id = ctx.Request.Header.Peek("X-Correlation-ID")
        }
        if len(id) == 0 {
                id = []byte(randomID())
        }
        ctx.Response.Header.Set("X-Request-ID", string(id))
        ctx.Request.Header.Set("X-Request-ID", string(id))
}

// ── Response envelope types ─────────────────────────────────────────────────

type responseMeta struct {
        Timestamp string `json:"timestamp"`
        RequestID string `json:"request,omitempty"`
        Page      any    `json:"page,omitempty"`
}

type responseErrorBody struct {
        Code    string `json:"code"`
        Message string `json:"message"`
        Details any    `json:"details,omitempty"`
}

// ── Response writing ───────────────────────────────────────────────────────

func (t *HTTPTransport) writeSuccess(ctx *fasthttp.RequestCtx, resp abstract.Response) {
        // Response.Release owns pooled documents handed over by the serializer;
        // run it after the body has been written (or after an early return).
        if resp.Release != nil {
                defer resp.Release()
        }
        if resp.Status == 0 {
                resp.Status = fasthttp.StatusOK
        }

        for _, c := range resp.Cookies {
                ctx.Response.Header.SetCookie(toFasthttpCookie(c))
        }

        for k, vals := range resp.Headers {
                for _, v := range vals {
                        ctx.Response.Header.Add(k, v)
                }
        }

        if raw, ok := resp.Body.([]byte); ok {
                if len(ctx.Response.Header.ContentType()) == 0 {
                        ctx.SetContentType("application/octet-stream")
                }
                ctx.SetStatusCode(resp.Status)
                ctx.Write(raw)
                return
        }

        if ms, ok := resp.Body.(*managedStream); ok {
                // S-19: the writer owns the done channel — close it when the body
                // stream writer stops consuming (flush error on client disconnect,
                // or the stream drained) so the producer and its upstream
                // subscription are released. fasthttp's RequestCtx.Done() only
                // fires on server shutdown and can never release the producer on
                // its own.
                //
                // The close MUST happen inside the SetBodyStreamWriter callback,
                // not in a defer here: SetBodyStreamWriter only registers the
                // callback (fasthttp starts it asynchronously), so a defer would
                // run when this handler returns — before the writer ever reads a
                // single event. The producer would then observe the closed done
                // channel, exit, close streamCh, and the writer would range an
                // already-drained channel, ending every SSE response immediately
                // (the notification/audit/log/workflow outage).
                t.writeEventStream(ctx, resp, ms.ch, ms.Close)
                return
        }
        if stream, ok := resp.Body.(abstract.StreamBody); ok {
                t.writeEventStream(ctx, resp, stream, nil)
                return
        }

        if blob, ok := resp.Body.(*streamedBlobBody); ok {
                t.writeStreamedBlob(ctx, resp, blob)
                return
        }

        if resp.Status == fasthttp.StatusNoContent || resp.Status == fasthttp.StatusNotModified {
                // 204/304 are bodyless; fasthttp would otherwise advertise
                // application/json for a response that has no representation.
                ctx.SetStatusCode(resp.Status)
                return
        }

        ctx.SetContentType("application/json")
        ctx.SetStatusCode(resp.Status)

        meta := buildResponseMeta(resp, ctx)
        json.NewEncoder(ctx).Encode(map[string]any{
                "data":     resp.Body,
                "metadata": meta,
        })
}

// sseHeartbeat derives the keepalive interval from the normal response write
// timeout. SSE responses are exempt from that deadline (see headerReceived),
// but the heartbeat still keeps idle streams alive through proxies and
// surfaces a dead client as a flush error, which is what ends the producer.
func (t *HTTPTransport) sseHeartbeat() time.Duration {
        timeout := t.writeTimeout
        if timeout <= 0 {
                timeout = serverWriteTimeout
        }
        heartbeat := timeout / 2
        if heartbeat <= 0 || heartbeat > 15*time.Second {
                heartbeat = 15 * time.Second
        }
        return heartbeat
}

// writeStreamedBlob copies a blob reader straight into the response body. The
// store reader is closed from inside the writer callback: the callback runs
// after the handler returns, so closing in the handler would truncate the body.
func (t *HTTPTransport) writeStreamedBlob(ctx *fasthttp.RequestCtx, resp abstract.Response, body *streamedBlobBody) {
        if resp.Status == 0 {
                resp.Status = fasthttp.StatusOK
        }
        if len(ctx.Response.Header.ContentType()) == 0 {
                ctx.SetContentType("application/octet-stream")
        }
        ctx.SetStatusCode(resp.Status)
        ctx.SetBodyStreamWriter(func(w *bufio.Writer) {
                defer body.close()
                if _, err := io.Copy(w, body.Reader); err != nil && t.logger != nil && !isClientDisconnect(err) {
                        t.logger.Warn("blob stream write failed", zap.Error(err))
                }
        })
        // SetBodyStreamWriter registers an unknown-length body and resets
        // Content-Length to -1, which makes fasthttp use chunked encoding. Media
        // clients (GStreamer, AVPlayer) need a declared length to compute
        // duration and issue Range requests, so restore it for blob streams.
        ctx.Response.Header.SetContentLength(int(body.Size))
}

// isClientDisconnect reports whether a body write failed because the client
// went away. Media clients abort the in-flight response every time the listener
// seeks, so those are normal and must not be logged as server errors.
func isClientDisconnect(err error) bool {
        return errors.Is(err, fasthttputil.ErrConnectionClosed) ||
                errors.Is(err, net.ErrClosed) ||
                errors.Is(err, io.ErrClosedPipe)
}

// writeEventStream renders a stream body as an SSE response. onDone, when
// non-nil, runs when the body stream writer exits (client disconnect/flush
// error or the stream drained) and releases the producer behind a
// managedStream.
func (t *HTTPTransport) writeEventStream(ctx *fasthttp.RequestCtx, resp abstract.Response, stream abstract.StreamBody, onDone func()) {
        if resp.Status == 0 {
                resp.Status = fasthttp.StatusOK
        }
        ctx.Response.Header.SetContentType("text/event-stream")
        ctx.Response.Header.Set("Cache-Control", "no-cache")
        ctx.Response.Header.Set("Connection", "keep-alive")
        // SSE is a long-lived response: flush the status line and headers
        // immediately instead of letting them sit in fasthttp's bufio.Writer
        // until the first event arrives. Without this an idle stream is
        // indistinguishable from a hung request and EventSource clients never
        // observe the connection as open.
        ctx.Response.ImmediateHeaderFlush = true
        ctx.SetStatusCode(resp.Status)

        heartbeat := t.sseHeartbeat()
        ctx.SetBodyStreamWriter(func(w *bufio.Writer) {
                if onDone != nil {
                        defer onDone()
                }

                ticker := time.NewTicker(heartbeat)
                defer ticker.Stop()
                for {
                        select {
                        case data, ok := <-stream:
                                if !ok {
                                        return
                                }
                                jsonBytes, err := json.Marshal(map[string]any{"data": data})
                                if err != nil {
                                        continue
                                }
                                fmt.Fprintf(w, "data: %s\n\n", jsonBytes)
                                if err := w.Flush(); err != nil {
                                        return
                                }
                        case <-ticker.C:
                                // SSE comment: ignored by clients, but it keeps
                                // proxies from timing the connection out and
                                // surfaces a dead client as a flush error.
                                if _, err := w.WriteString(": keepalive\n\n"); err != nil {
                                        return
                                }
                                if err := w.Flush(); err != nil {
                                        return
                                }
                        }
                }
        })
}

func buildResponseMeta(resp abstract.Response, ctx *fasthttp.RequestCtx) map[string]any {
        meta := map[string]any{
                "timestamp": time.Now().Format(time.RFC3339),
                "request":   string(ctx.Request.Header.Peek("X-Request-ID")),
        }
        if resp.Page != nil {
                meta["page"] = resp.Page
        }
        for k, v := range resp.Metadata {
                meta[k] = v
        }
        return meta
}

// @note #err-20261103-7 context : Error-reporting topology for a failed API call
// @status open
// @tags #errors #observability
// @created 2026-11-03
// @author ai-code-reviewer
// @see #err-20261103-1
// @see #err-20261103-2
// @see #err-20261103-4
// @see #err-20261103-5
// @priority low
//
// A failed call is classified in writeError. A *common.SystemError maps to a
// status via codeToStatusFn and keeps issue.Cause as `details` for 4xx; any
// other error becomes an opaque 500 whose cause is logged server-side only.
// Every path is correlated by X-Request-ID (generated in correlationID,
// echoed in the response header and metadata.request); the same ID lands in
// the zap log lines and audit entries. Handler errors that reach the audit
// link store the full error string in the audit collection (status=error,
// indexed by request_id); denials and limiter rejections never reach it.

// @note #err-20261103-1 issue : Non-SystemError handler failures surface as an opaque 500
// @status open
// @priority high
// @tags #errors #observability #http
// @created 2026-11-03
// @author ai-code-reviewer
// @see #err-20261103-7
//
// The default branch replaces any error that is not a *common.SystemError
// with INTERNAL_ERROR / "internal server error" (S-16: raw strings must not
// reach clients). Most feature handlers return plain wrapped errors (e.g.
// fmt.Errorf("create document in %q: %w", ...)), so the common failure path
// gives clients nothing to act on and pushes all diagnosis onto the log
// file. Fix direction: make handlers return SystemErrors with causes
// (WithCause) so 4xx details reach clients and 5xx causes are classifiable,
// rather than widening what leaks across the wire.

func (t *HTTPTransport) writeError(ctx *fasthttp.RequestCtx, err error, resp abstract.Response) {
        // Body is discarded on the error path, but any pooled documents it
        // carried must still be returned.
        if resp.Release != nil {
                defer resp.Release()
        }
        ctx.SetContentType("application/json")

        for k, vals := range resp.Headers {
                for _, v := range vals {
                        ctx.Response.Header.Add(k, v)
                }
        }

        for _, c := range resp.Cookies {
                ctx.Response.Header.SetCookie(toFasthttpCookie(c))
        }

        status := fasthttp.StatusInternalServerError
        var sysErr *common.SystemError

        switch {
        case errors.Is(err, hestiaruntime.ErrRestartRequired):
                // A-15: the operation succeeded but the change activates on restart.
                // Return an honest 503 instead of an opaque 500; no error logging —
                // this is an expected outcome, and the host's restart hook (wired
                // outermost in the chain) handles process termination.
                sysErr = common.NewSystemError("RESTART_REQUIRED", "the change requires a server restart; retry after the server comes back up")
                status = fasthttp.StatusServiceUnavailable
        case errors.As(err, &sysErr):
                status = systemErrorToStatus(sysErr)
                // @note #err-20261103-2 issue : A 5xx SystemError's cause may be logged nowhere
                // @status resolved
                // @priority medium
                // @tags #errors #observability
                // @created 2026-11-03
                // @author ai-code-reviewer
                // @see #err-20261103-1
                //
                // Resolved: when a SystemError maps to a 5xx, log its full error
                // (including WithCause chain) at error level so the root cause is
                // present in transport logs even though details are stripped from
                // the client response (S-16).
                if status >= fasthttp.StatusInternalServerError && t.logger != nil {
                        t.logger.Error("internal system error",
                                zap.String("code", sysErr.ToIssue().Code),
                                zap.Error(sysErr),
                                zap.String("request_id", string(ctx.Request.Header.Peek("X-Request-ID"))),
                        )
                }
        default:
                // S-16: raw internal error strings (SQL errors, filesystem paths)
                // must not reach clients. Log the cause server-side, return an
                // opaque message.
                if t.logger != nil {
                        t.logger.Error("internal error",
                                zap.Error(err),
                                zap.String("request_id", string(ctx.Request.Header.Peek("X-Request-ID"))),
                        )
                }
                sysErr = common.NewSystemError("INTERNAL_ERROR", "internal server error")
        }

        // Handler errors may opt into an explicit status and response headers
        // (a 416 needs "Content-Range: bytes */<size>"). errors.As keeps wrapped
        // errors working; the SystemError above still supplies code and message.
        var metaErr interface {
                HTTPStatus() int
                HTTPHeaders() map[string][]string
        }
        if errors.As(err, &metaErr) {
                status = metaErr.HTTPStatus()
                for k, vals := range metaErr.HTTPHeaders() {
                        for _, v := range vals {
                                ctx.Response.Header.Add(k, v)
                        }
                }
        }

        issue := sysErr.ToIssue()

        // S-16: 5xx causes leak internals to anonymous clients. The cause is
        // logged server-side above; 4xx details (validation issues, policy
        // denials) are legitimate client feedback and stay.
        details := issue.Cause
        if status >= fasthttp.StatusInternalServerError {
                details = nil
        }

        meta := buildResponseMeta(resp, ctx)

        ctx.SetStatusCode(status)
        json.NewEncoder(ctx).Encode(map[string]any{
                "error": responseErrorBody{
                        Code:    issue.Code,
                        Message: issue.Message,
                        Details: details,
                },
                "metadata": meta,
        })

        // Request classification log (all error responses). 5xx SystemErrors are
        // also logged at Error level above with the full cause chain.
        if t.logger != nil {
                t.logger.Warn("request error",
                        zap.String("code", issue.Code),
                        zap.Int("status", status),
                        zap.String("error", issue.Message),
                        zap.String("request_id", string(ctx.Request.Header.Peek("X-Request-ID"))),
                )
        }
}

// ── Static file serving ──────────────────────────────────────────────────────

func (t *HTTPTransport) serveStatic(ctx *fasthttp.RequestCtx, path string) {
        clean := strings.TrimPrefix(path, "/")
        if clean == "" {
                clean = "index.html"
        }

        data, err := fs.ReadFile(t.staticFS, clean)
        if err != nil {
                // SPA fallback — serve index.html
                index, err := fs.ReadFile(t.staticFS, "index.html")
                if err != nil {
                        t.writeJSON(ctx, fasthttp.StatusNotFound, map[string]any{
                                "error": map[string]any{"code": "NOT_FOUND", "message": "not found"},
                        })
                        return
                }
                ct := mime.TypeByExtension(filepath.Ext(clean))
                if ct == "" {
                        ct = "text/html"
                }
                ctx.SetContentType(ct)
                ctx.Write(index)
                return
        }

        ctx.SetContentType(mimeType(clean))
        ctx.Write(data)
}

func (t *HTTPTransport) writeJSON(ctx *fasthttp.RequestCtx, status int, v any) {
        ctx.SetStatusCode(status)
        ctx.SetContentType("application/json")
        json.NewEncoder(ctx).Encode(v)
}

func mimeType(name string) string {
        ct := mime.TypeByExtension(filepath.Ext(name))
        if ct == "" {
                return "application/octet-stream"
        }
        return ct
}

// ── Helpers ─────────────────────────────────────────────────────────────────

func splitPattern(pattern string) (string, string) {
        for i := 0; i < len(pattern); i++ {
                if pattern[i] == ' ' {
                        return pattern[:i], pattern[i+1:]
                }
        }
        return "", pattern
}

// ExtractPathParams matches a route pattern against a request path and returns
// the extracted placeholders. A trailing catch-all placeholder ({name*})
// consumes the remaining path segments, including embedded slashes, mirroring
// pathTrie's routing rules. It returns nil when the pattern does not match.
func ExtractPathParams(pattern, path string) map[string]string {
        patternParts := splitPathSegments(pattern)
        pathParts := splitPathSegments(path)

        params := make(map[string]string)
        for i, pp := range patternParts {
                // A catch-all must be the final placeholder and consumes every
                // remaining segment (blob keys contain slashes).
                if len(pp) > 3 && pp[0] == '{' && pp[len(pp)-2:] == "*}" {
                        name := pp[1 : len(pp)-2]
                        if i > len(pathParts) {
                                return nil
                        }
                        params[name] = strings.Join(pathParts[i:], "/")
                        return params
                }
                if i >= len(pathParts) {
                        return nil
                }
                if len(pp) > 2 && pp[0] == '{' && pp[len(pp)-1] == '}' {
                        params[pp[1:len(pp)-1]] = pathParts[i]
                } else if pp != pathParts[i] {
                        return nil
                }
        }
        if len(patternParts) != len(pathParts) {
                return nil
        }
        return params
}

// splitPathSegments splits a slash-delimited path, dropping empty segments so
// leading/trailing slashes do not affect matching.
func splitPathSegments(p string) []string {
        return strings.FieldsFunc(p, func(r rune) bool { return r == '/' })
}

// SetBodyLimit overrides the default per-route body ceiling. Called at
// registration time for blob routes, whose payloads are the only ones
// legitimately larger than defaultBodyLimit (S-8).
func (t *HTTPTransport) SetBodyLimit(pattern string, maxBytes int64) {
        if t.bodyLimits == nil {
                t.bodyLimits = make(map[string]int64)
        }
        t.bodyLimits[pattern] = maxBytes
}

// clientIP resolves the client address for rate limiting, audit and
// access logs (S-7). Proxy-supplied headers are honored only when the
// deployment declares how many reverse proxies sit in front of hestia
// (TrustedProxyHops, env TRUSTED_PROXY_HOPS): direct-to-server clients
// can otherwise rotate X-Forwarded-For per request to mint fresh
// rate-limit buckets or forge audit source IPs. With N trusted hops,
// the N right-most X-Forwarded-For entries were contributed by trusted
// proxies, so entry len-N is the best client estimate; a header
// shorter than the configured chain is not trustworthy and falls back
// to RemoteAddr.
func (t *HTTPTransport) clientIP(ctx *fasthttp.RequestCtx) string {
        remote := stripPort(ctx.RemoteAddr().String())
        if t.trustedProxyHops <= 0 {
                return remote
        }
        if fwd := ctx.Request.Header.Peek("X-Forwarded-For"); len(fwd) > 0 {
                parts := strings.Split(string(fwd), ",")
                idx := len(parts) - t.trustedProxyHops
                if idx < 0 {
                        return remote
                }
                return stripPort(strings.TrimSpace(parts[idx]))
        }
        if t.trustedProxyHops == 1 {
                if realIP := ctx.Request.Header.Peek("X-Real-IP"); len(realIP) > 0 {
                        return stripPort(strings.TrimSpace(string(realIP)))
                }
        }
        return remote
}

// stripPort removes the :port suffix so RemoteAddr and proxy headers
// are keyed identically by rate limiting and audit.
func stripPort(addr string) string {
        if host, _, err := net.SplitHostPort(addr); err == nil && host != "" {
                return host
        }
        return addr
}

func queryArgsToMap(qa *fasthttp.Args) map[string][]string {
        m := make(map[string][]string)
        qa.VisitAll(func(k, v []byte) {
                key := string(k)
                m[key] = append(m[key], string(v))
        })
        return m
}

func headersToMap(h *fasthttp.RequestHeader) map[string][]string {
        m := make(map[string][]string)
        h.VisitAll(func(k, v []byte) {
                key := string(k)
                m[key] = append(m[key], string(v))
        })
        return m
}

func mapSameSite(s abstract.SameSite) fasthttp.CookieSameSite {
        switch s {
        case abstract.SameSiteLaxMode:
                return fasthttp.CookieSameSiteLaxMode
        case abstract.SameSiteNoneMode:
                return fasthttp.CookieSameSiteNoneMode
        default:
                return fasthttp.CookieSameSiteStrictMode
        }
}

func randomID() string {
        return uuid.Must(uuid.NewV7()).String()
}

var codeToStatus = map[string]int{
        "ERR_ACCESS_DENIED":     fasthttp.StatusForbidden,
        "NOT_FOUND":             fasthttp.StatusNotFound,
        "ALREADY_EXISTS":        fasthttp.StatusConflict,
        "VALIDATION_ERROR":      fasthttp.StatusBadRequest,
        "INVALID_REQUEST":       fasthttp.StatusBadRequest,
        "UNAUTHORIZED":          fasthttp.StatusUnauthorized,
        "INVALID_CREDENTIALS":   fasthttp.StatusUnauthorized,
        "EMAIL_EXISTS":          fasthttp.StatusConflict,
        "USER_DISABLED":         fasthttp.StatusForbidden,
        "FORBIDDEN":             fasthttp.StatusForbidden,
        "MISSING_PARAM":         fasthttp.StatusBadRequest,
        "INVALID_QDSL":          fasthttp.StatusBadRequest,
        "DOCUMENT_REQUIRED":     fasthttp.StatusBadRequest,
        "PARSE_DOCUMENT":        fasthttp.StatusBadRequest,
        "SCHEMA_REQUIRED":       fasthttp.StatusBadRequest,
        "SCHEMA_MISSING_NAME":   fasthttp.StatusBadRequest,
        "COLLECTION_EXISTS":     fasthttp.StatusConflict,
        "RESERVED_NAME":         fasthttp.StatusConflict,
        "AUTH_REQUIRED":         fasthttp.StatusUnauthorized,
        "DOCUMENT_NOT_FOUND":    fasthttp.StatusNotFound,
        "NOT_IMPLEMENTED":       fasthttp.StatusNotImplemented,
        "RANGE_NOT_SATISFIABLE": fasthttp.StatusRequestedRangeNotSatisfiable,
        "SERVICE_UNAVAILABLE":   fasthttp.StatusServiceUnavailable,
        "RATE_LIMITED":          fasthttp.StatusTooManyRequests,
        "RESTART_REQUIRED":      fasthttp.StatusServiceUnavailable,
        "NAMESPACE_NOT_EMPTY":   fasthttp.StatusConflict,
        "QUOTA_EXCEEDED":        fasthttp.StatusRequestEntityTooLarge,
}

// codeToStatusFn maps SystemError codes to HTTP statuses. Exact codes win;
// unknown feature-scoped codes then fall through a condition-family
// convention (audit A-6): the codebase communicates with
// <DOMAIN>_<CONDITION> grammar codes (WORKFLOW_INVALID_NODES,
// SCHEDULE_INVALID_CRON, ...), and silently promoting every unfamiliar
// code to 500 hid client-fixable failures behind an opaque internal error.
// Only codes that match no known family stay 500.
func codeToStatusFn(code string) int {
        if s, ok := codeToStatus[code]; ok {
                return s
        }
        switch {
        // specific credential families before the generic INVALID family
        case strings.HasSuffix(code, "_INVALID_TOKEN") || strings.HasSuffix(code, "_INVALID_CREDENTIALS") || strings.HasSuffix(code, "_EXPIRED") || strings.HasSuffix(code, "_UNAUTHORIZED"):
                return fasthttp.StatusUnauthorized
        case strings.HasSuffix(code, "_INVALID") || strings.Contains(code, "_INVALID_") || strings.HasSuffix(code, "_REQUIRED"):
                return fasthttp.StatusBadRequest
        case strings.Contains(code, "_FORBIDDEN") || strings.HasSuffix(code, "_DENIED") || strings.HasSuffix(code, "_DISABLED"):
                return fasthttp.StatusForbidden
        case strings.HasSuffix(code, "_NOT_FOUND"):
                return fasthttp.StatusNotFound
        case strings.HasSuffix(code, "_EXISTS") || strings.HasSuffix(code, "_CONFLICT"):
                return fasthttp.StatusConflict
        case strings.Contains(code, "_RATE_") || strings.HasSuffix(code, "_LIMITED") || strings.HasSuffix(code, "_THROTTLED"):
                return fasthttp.StatusTooManyRequests
        case strings.HasSuffix(code, "_UNAVAILABLE") || strings.HasSuffix(code, "_SHUTTING_DOWN"):
                return fasthttp.StatusServiceUnavailable
        case strings.HasSuffix(code, "_UNSUPPORTED") || strings.HasSuffix(code, "_NOT_IMPLEMENTED"):
                return fasthttp.StatusNotImplemented
        }
        return fasthttp.StatusInternalServerError
}


func systemErrorToStatus(err *common.SystemError) int {
        return codeToStatusFn(err.Code)
}

func SystemErrorToStatus(err *common.SystemError) int {
        return systemErrorToStatus(err)
}
