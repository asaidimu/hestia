package http

import (
        "context"
        "encoding/json"
        "errors"
        "fmt"
        "io"
        "strconv"
        "strings"
        "sync"

        "github.com/asaidimu/go-anansi/v8/core/common"
        "github.com/asaidimu/go-anansi/v8/core/data"
        "github.com/asaidimu/go-anansi/v8/core/document"
        "github.com/asaidimu/go-anansi/v8/core/schema/definition"
        "go.uber.org/zap"

        "github.com/asaidimu/hestia/core/abstract"
        "github.com/asaidimu/hestia/core/runtime"
        runtimecontext "github.com/asaidimu/hestia/core/runtime/context"
        dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
)

const (
        statusOK             = 200
        statusCreated        = 201
        statusAccepted       = 202
        statusNoContent      = 204
        statusPartialContent = 206
        statusNotModified    = 304
        statusNotFound       = 404
        statusTooMany        = 429
)

const (
        msgSessionCreate = "system:auth:session:create"
        msgSessionDelete = "system:auth:session:delete"

        msgTokenElevate    = "system:auth:token:elevate"
        msgPasswordConfirm = "system:auth:password:confirm"
)

// authRateLimitedMessages lists every password-checking message that is
// subject to the per-IP brute-force limiter in authMiddleware: login, token
// elevation (mints a live 5-minute API key) and password-reset confirmation.
// Both the message name and the derived route pattern are registered so the
// gate works regardless of how the transport fills req.Operation.
var authRateLimitedMessages = map[string]struct{}{
        msgSessionCreate:   {},
        msgTokenElevate:    {},
        msgPasswordConfirm: {},
}

func (o *Interface) installDispatcherRegistrations() {
        for _, reg := range o.regs {
                if reg.Internal {
                        continue
                }
                if err := o.installRegistration(reg); err != nil {
                        o.opts.Logger.Error("failed to install registration", zap.String("name", reg.Name), zap.Error(err))
                }
        }
}

func (o *Interface) installBootstrapSafeRegistrations() {
        for _, reg := range o.regs {
                if reg.Internal {
                        continue
                }
                if !reg.BootstrapSafe {
                        continue
                }
                if err := o.installRegistration(reg); err != nil {
                        o.opts.Logger.Error("failed to install bootstrap-safe registration", zap.String("name", reg.Name), zap.Error(err))
                }
        }
}

func (o *Interface) installRegistration(reg abstract.MessageRegistration) error {
        httpMethod := IntentToHTTPMethod(reg.Intent)
        httpPath := DeriveRoute(reg.Name, reg.Input.Arguments())
        if o.opts.APIPrefix != "" {
                httpPath = o.opts.APIPrefix + httpPath
        }
        pattern := httpMethod + " " + IntentToHTTPPath(reg.Intent, httpPath)

        var pool *document.DocumentPool
        if reg.Input.Schema != nil {
                p, err := document.NewDocumentPool(reg.Input.Schema)
                if err != nil {
                        return fmt.Errorf("install %s: input pool: %w", reg.Name, err)
                }
                pool = p
        }

        if _, ok := o.noRefreshCommands[reg.Name]; ok {
                o.noRefreshOps[pattern] = struct{}{}
        }

        if _, ok := authRateLimitedMessages[reg.Name]; ok {
                // Both forms registered: message name (CLI/internal transports set
                // req.Operation to the message name) and route pattern (the HTTP
                // transport sets req.Operation to "POST /api/...").
                o.authLimitedOps[reg.Name] = struct{}{}
                o.authLimitedOps[pattern] = struct{}{}
        }

        // S-8: blob payloads are the only routes allowed bodies larger than
        // defaultBodyLimit; everything else stays at the small default.
        if strings.HasPrefix(reg.Name, "system:blobs:") {
                if ht, ok := o.trans.(*HTTPTransport); ok {
                        ht.SetBodyLimit(pattern, maxRequestBodySize)
                }
        }

        // Streaming registrations need an item schema (per-item validation is
        // the producer's job) and a request-response lifecycle (the dispatcher
        // call must be awaited to stream the body synchronously).
        if reg.Input.Streaming {
                if pool == nil {
                        return fmt.Errorf("install %s: streaming registration requires an input schema", reg.Name)
                }
                if reg.FireAndForget {
                        return fmt.Errorf("install %s: streaming registrations cannot be fire_and_forget", reg.Name)
                }
        }

        var routeOpts []RouteOption
        if reg.Input.Streaming {
                routeOpts = append(routeOpts, WithStreamingBody())
        }

        handler := o.wrap(func(ctx context.Context, req Request) (Response, error) {
                if reg.Input.Streaming {
                        return o.handleStreamingInput(ctx, req, reg, pool, httpPath)
                }
                // @note #http-20270101-002 observation : Two input validators disagree about required sections
                // @status resolved
                // @tags #http #input
                // @author zai
                // @see #http-20270101-001
                //
                // buildDoc runs the strict required-field check inside
                // BuildInputDocument (see #http-20270101-001) before this loose
                // ValidateInputDocument call ever runs; the loose validator
                // would have passed the same document. When debugging "input
                // validation failed: Required field 'payload'/'arguments' is
                // missing" against a well-formed client body, the cause is the
                // strict container check in doc.go, not the client and not
                // this validator.
                doc, err := buildDoc(ctx, req, reg.Input, pool)
                if err != nil {
                        return Response{}, common.NewSystemError("VALIDATION_ERROR", "input validation failed").WithIssues([]common.Issue{{
                                Code:    "INVALID_INPUT",
                                Message: err.Error(),
                        }})
                }

                if issues, ok := dispatch.ValidateInputDocument(reg.Input.Schema, doc); !ok {
                        return Response{}, common.NewSystemError("VALIDATION_ERROR", "input validation failed").WithIssues(issues)
                }

                if reg.Input.ResourceIDField != "" && doc != nil {
                        if rid, ok := doc.GetOr("arguments."+reg.Input.ResourceIDField, "").(string); ok && rid != "" {
                                ctx = runtimecontext.ContextWithResourceID(ctx, rid)
                        }
                }

                idempotencyKey := ""
                if keys := req.Headers["Idempotency-Key"]; len(keys) > 0 && keys[0] != "" {
                        idempotencyKey = keys[0]
                        ctx = runtimecontext.ContextWithTraceID(ctx, idempotencyKey)
                }

                if reg.FireAndForget {
                        id, err := dispatch.Enqueue(ctx, o.disp, dispatch.DispatchInput{
                                Name:     reg.Name,
                                Context:  ctx,
                                ID:       idempotencyKey,
                                Document: doc,
                                Intent:   reg.Intent,
                        })
                        if err != nil {
                                resp := o.attachCookieClearingResponse(Response{}, reg.Name)
                                var rle *runtime.RateLimitError
                                if errors.As(err, &rle) {
                                        if resp.Headers == nil {
                                                resp.Headers = map[string][]string{}
                                        }
                                        resp.Headers["Retry-After"] = []string{strconv.Itoa(rle.RetryAfter())}
                                        resp.Headers["X-RateLimit-Remaining"] = []string{"0"}
                                }
                                return resp, err
                        }
                        return acceptedResponse(id), nil
                }

                result, err := dispatch.Dispatch(ctx, o.disp, dispatch.DispatchInput{
                        Name:     reg.Name,
                        Context:  ctx,
                        ID:       idempotencyKey,
                        Document: doc,
                        Intent:   reg.Intent,
                })
                if err != nil {
                        resp := o.attachCookieClearingResponse(Response{}, reg.Name)
                        var rle *runtime.RateLimitError
                        if errors.As(err, &rle) {
                                if resp.Headers == nil {
                                        resp.Headers = map[string][]string{}
                                }
                                resp.Headers["Retry-After"] = []string{strconv.Itoa(rle.RetryAfter())}
                                resp.Headers["X-RateLimit-Remaining"] = []string{"0"}
                        }
                        return resp, err
                }

                // A streamed blob reader is owned by the response writer from
                // here on: the transport copies it after the handler returns,
                // so releasing now would close the reader before a byte is
                // written. The writer closes it when the body is done (or the
                // client disconnects).
                if result.Blob.Stream == nil {
                        defer result.Release()
                }
                resp := serializeResponse(ctx, result, reg.Output, reg.Intent, httpPath)
                resp = o.attachCookieToResponse(resp, result, reg.Name)
                return resp, nil
        })

        // Stream-intent responses are long-lived: the handler (and the services
        // behind it) must learn when the body writer stops consuming so they
        // can release subscriptions. fasthttp's RequestCtx.Done only fires on
        // server shutdown, so give streaming routes a cancellable context and
        // hand the cancel to the managedStream, whose Close runs on flush error
        // or natural end.
        if reg.Intent == abstract.Stream {
                handler = withStreamLifetime(handler)
        }

        o.trans.Handle(pattern, handler, routeOpts...)
        return nil
}

// withStreamLifetime gives a streaming handler a context that is cancelled
// when the transport stops consuming its response body. Non-stream responses
// (for example a validation error before the stream starts) are cancelled
// immediately; a managedStream takes ownership of the cancel and invokes it
// from Close.
//
// The child context is a plain streamContext rather than context.WithCancel:
// cancelCtx.cancel walks the parent (parentCancelCtx -> Value), and the SSE
// writer runs after fasthttp has recycled the RequestCtx, which races with
// RequestCtx.reset. streamContext owns its Done channel and never touches the
// parent on cancel; the server-shutdown channel is captured while the request
// is still alive.
func withStreamLifetime(h Handler) Handler {
        return func(ctx context.Context, req Request) (Response, error) {
                streamCtx := newStreamContext(ctx)
                parentDone := ctx.Done()
                go func() {
                        select {
                        case <-parentDone:
                                streamCtx.cancel()
                        case <-streamCtx.Done():
                        }
                }()
                resp, err := h(streamCtx, req)
                if err != nil {
                        streamCtx.cancel()
                        return resp, err
                }
                if ms, ok := resp.Body.(*managedStream); ok {
                        ms.cancel = streamCtx.cancel
                } else {
                        streamCtx.cancel()
                }
                return resp, nil
        }
}

// streamContext is a transport-owned child of the request context. Its Done
// channel is closed when the SSE writer stops consuming, so services parked on
// ctx.Done() can release their subscriptions. It deliberately does not derive
// from fasthttp's RequestCtx through context.WithCancel: cancelCtx walks the
// parent, and the writer goroutine outlives the handler, so that walk races
// with fasthttp recycling the RequestCtx.
type streamContext struct {
        context.Context
        done chan struct{}
        once sync.Once
}

func newStreamContext(parent context.Context) *streamContext {
        return &streamContext{Context: parent, done: make(chan struct{})}
}

func (c *streamContext) Done() <-chan struct{} { return c.done }

func (c *streamContext) Err() error {
        select {
        case <-c.done:
                return context.Canceled
        default:
                return nil
        }
}

func (c *streamContext) cancel() { c.once.Do(func() { close(c.done) }) }

// handleStreamingInput drives a streamed-input registration: the request body
// is consumed as NDJSON (one item per line), each item is wrapped in the
// request's constant envelope and validated by the streamDocuments producer,
// and the handler receives them over msg.InputChannel(). Synchronous relative
// to serveHTTP: Dispatch returns only after the handler has consumed the
// whole stream, so the RequestCtx stays alive for the body's lifetime.
func (o *Interface) handleStreamingInput(ctx context.Context, req Request, reg abstract.MessageRegistration, pool *document.DocumentPool, httpPath string) (Response, error) {
        if req.BodyStream == nil {
                return Response{}, common.NewSystemError("STREAMING_REQUIRED", "this operation requires a streamed request body")
        }

        env, err := newStreamEnvelope(reg.Input, req)
        if err != nil {
                return Response{}, common.NewSystemError("VALIDATION_ERROR", "input validation failed").WithIssues([]common.Issue{{
                        Code:    "INVALID_INPUT",
                        Message: err.Error(),
                }})
        }

        // Resource identity for streamed ops comes from the path (arguments
        // are path-derived and constant across items).
        if reg.Input.ResourceIDField != "" {
                if rid, ok := req.PathParams[reg.Input.ResourceIDField]; ok && rid != "" {
                        ctx = runtimecontext.ContextWithResourceID(ctx, rid)
                }
        }

        idempotencyKey := ""
        if keys := req.Headers["Idempotency-Key"]; len(keys) > 0 && keys[0] != "" {
                idempotencyKey = keys[0]
                ctx = runtimecontext.ContextWithTraceID(ctx, idempotencyKey)
        }

        items := streamDocuments(ctx, req.BodyStream, reg.Input, pool, env)
        result, err := dispatch.Dispatch(ctx, o.disp, dispatch.DispatchInput{
                Name:           reg.Name,
                Context:        ctx,
                ID:             idempotencyKey,
                DocumentStream: items,
                Intent:         reg.Intent,
        })
        if err != nil {
                resp := o.attachCookieClearingResponse(Response{}, reg.Name)
                var rle *runtime.RateLimitError
                if errors.As(err, &rle) {
                        if resp.Headers == nil {
                                resp.Headers = map[string][]string{}
                        }
                        resp.Headers["Retry-After"] = []string{strconv.Itoa(rle.RetryAfter())}
                        resp.Headers["X-RateLimit-Remaining"] = []string{"0"}
                }
                return resp, err
        }

        defer result.Release()
        resp := serializeResponse(ctx, result, reg.Output, reg.Intent, httpPath)
        resp = o.attachCookieToResponse(resp, result, reg.Name)
        return resp, nil
}

// streamDocuments reads an NDJSON request body and emits one StreamItem per
// item. Framing is line-delimited JSON: json.Decoder.Decode reads one value
// at a time. Decisions (todo/streaming-codegen.md §C):
//   - Framing errors (a non-EOF Decode failure — unrecoverable byte-stream
//     corruption) emit one StreamItem{Err} and end the stream.
//   - Per-item schema validation failures emit StreamItem{Err} and continue —
//     the handler owns the abort-vs-collect policy. Validator init failures
//     fail closed per item (S-14): every item errors, never silently passes.
//   - The channel is unbuffered: the body reader blocks on a slow consumer
//     (natural backpressure).
//   - The producer owns close semantics: the channel closes on EOF, framing
//     error, or ctx cancellation.
func streamDocuments(ctx context.Context, r io.Reader, input runtime.Input, pool *document.DocumentPool, env *streamEnvelope) <-chan abstract.StreamItem {
        out := make(chan abstract.StreamItem)
        go func() {
                defer close(out)
                dec := json.NewDecoder(r)
                for item := 0; ; item++ {
                        var payload json.RawMessage
                        if err := dec.Decode(&payload); err != nil {
                                if err != io.EOF {
                                        select {
                                        case out <- abstract.StreamItem{Err: fmt.Errorf("item %d: %w", item, err)}:
                                        case <-ctx.Done():
                                        }
                                }
                                return
                        }
                        doc, err := env.itemDocument(pool, input, payload)
                        if err != nil {
                                select {
                                case out <- abstract.StreamItem{Err: fmt.Errorf("item %d: %w", item, err)}:
                                case <-ctx.Done():
                                        return
                                }
                                continue
                        }
                        select {
                        case out <- abstract.StreamItem{Doc: doc}:
                        case <-ctx.Done():
                                doc.Release()
                                return
                        }
                }
        }()
        return out
}

func buildDoc(ctx context.Context, req Request, input runtime.Input, pool *document.DocumentPool) (data.Documenter, error) {
        if pool == nil {
                return nil, nil
        }
        return BuildInputDocument(pool, input, req)
}

func serializeResponse(ctx context.Context, result *abstract.Result, output *definition.Schema, intent abstract.Verb, httpPath string) Response {
        if result == nil {
                return emptyResponse(intent)
        }

        if streamResp, ok := serializeStreamResult(ctx, result); ok {
                copyMeta(&streamResp, result)
                return streamResp
        }

        if result.Blob.NotModified || result.Blob.Data != nil || result.Blob.Stream != nil {
                resp := blobResponse(result.Blob)
                copyMeta(&resp, result)
                return resp
        }

        if result.DocumentChannel != nil {
                return drainChannelResponse(result.DocumentChannel)
        }

        if result.BlobChannel != nil {
                return Response{Status: statusOK}
        }

        if output == nil || len(output.Fields) == 0 {
                return emptyResponse(intent)
        }

        if resp, ok := serializeOutputField(result, output, intent, httpPath); ok {
                resp.Metadata = result.Metadata
                promoteMetadataHeaders(&resp)
                return resp
        }

        return emptyResponse(intent)
}

// @note #mem-20260821-003 issue : Stream channel buffer size causes goroutine leaks
// @status resolved
// @priority high
// @tags #memory #goroutine
// Resolved (S-10, security batch 1; S-19, security batch 2): streamChannel
// selects on the request context while draining the source channel and while
// forwarding to the response stream, so on client disconnect the producer
// returns instead of blocking forever on a full buffer. S-19 additionally
// verified fasthttp's RequestCtx.Done() never fires on client disconnect
// (server-shutdown only) and moved SSE teardown to managedStream, whose
// writer-owned done channel releases the producer on flush error or stream
// end — the transport, not the request context, owns stream shutdown.
//
// streamChannel (line 171) creates a channel with buffer size 64. If the
// consumer stops reading (e.g., client disconnects), the producer goroutine
// blocks indefinitely, causing a goroutine leak.
//
// For IoT/HFT:
// - IoT devices may disconnect frequently
// - HFT systems need clean resource management
// - Goroutine leaks accumulate over time
//
// Resolution:
// 1. Use a select with context cancellation when sending
// 2. Add a timeout or context to the producer goroutine
// 3. Consider using a bounded buffer with overflow handling
// 4. Monitor goroutine count for leak detection
// managedStream pairs the SSE body channel with a done channel that the
// fasthttp response writer owns. The producer cannot rely on the request
// context alone: fasthttp's RequestCtx.Done() returns the server-shutdown
// channel (server.go: ctx.s.done) and never fires on client disconnect —
// without the writer-owned done channel, every aborted SSE request leaked
// the producer goroutine and its upstream subscription until server
// shutdown (S-19).
type managedStream struct {
        ch       abstract.StreamBody
        once     sync.Once
        done     chan struct{}
        cancel   context.CancelFunc
        finished chan struct{}
}

// Close releases the producer. Called by the response writer when it stops
// consuming — flush error on client disconnect, or natural stream end. It also
// cancels the handler context so services that park on ctx.Done() (the
// notification/audit/log/workflow streams) run their cleanup and unsubscribe
// instead of leaving a zombie subscription behind: fasthttp's RequestCtx.Done
// never fires on client disconnect.
func (m *managedStream) Close() {
        m.once.Do(func() {
                close(m.done)
                if m.cancel != nil {
                        m.cancel()
                }
        })
}

func streamChannel[T any](ctx context.Context, src <-chan T, transform func(T) any) (Response, bool) {
        if src == nil {
                return Response{}, false
        }
        streamCh := make(chan any, 64)
        ms := &managedStream{ch: streamCh, done: make(chan struct{}), finished: make(chan struct{})}
        go func() {
                defer close(streamCh)
                defer close(ms.finished)
                for {
                        select {
                        case v, ok := <-src:
                                if !ok {
                                        return
                                }
                                select {
                                case streamCh <- transform(v):
                                case <-ms.done:
                                        // Writer stopped consuming (client disconnect): stop
                                        // draining so this goroutine does not leak blocked on
                                        // a full buffer.
                                        return
                                case <-ctx.Done():
                                        return
                                }
                        case <-ms.done:
                                return
                        case <-ctx.Done():
                                // Consumer went away or the request was canceled: stop
                                // draining so this goroutine does not leak blocked on a
                                // full buffer. Note this never fires for fasthttp
                                // RequestCtx on client disconnect (S-19).
                                return
                        }
                }
        }()
        return Response{Status: statusOK, Body: ms}, true
}

func serializeStreamResult(ctx context.Context, result *abstract.Result) (Response, bool) {
        sanitizeArgs := runtime.StreamSanitizeArgs(ctx, result)
        if resp, ok := streamChannel(ctx, result.DocumentChannel, func(d *document.Document) any {
                sane, _ := d.Sanitize(sanitizeArgs...)
                return sane
        }); ok {
                return resp, true
        }
        return streamChannel(ctx, result.BlobChannel, func(b abstract.Blob) any {
                return map[string]any{"data": b.Data, "content_type": b.ContentType}
        })
}

// @note #blob-20261029-003 issue : Blob downloads are served with only Content-Type, and that type is whatever the uploader declared
// @status resolved
// @priority high
// @tags #blobs #security #http
// @author claude
// @see #blob-20261029-004
//
// blobResponse now always sends X-Content-Type-Options: nosniff and Accept-Ranges: bytes, and emits 206 + Content-Range for ranged downloads (416 + "bytes */<size>" when unsatisfiable). Still missing: Content-Disposition, a CSP sandbox, and type sniffing/allow-listing. The stored type is client-supplied (BlobUploadInput.ContentType / begin content_type) and is never sniffed or allow-listed, and the client's blob(ns, key) hands out same-origin URLs. An uploader with write access can store text/html or image/svg+xml and get script running on the API origin inside a viewer's session (SameSite=Strict limits cross-site use, not same-site navigation). Not exercised; verify.
// Also missing, for ergonomics: ETag/Last-Modified/Cache-Control and conditional requests. Range support landed with the blob-range-support worktree, so seeking in audio/video is now possible (the server still reads up to the start offset unless the store reader is seekable).
// Fix: default to Content-Disposition: attachment unless the type is on an inline allow-list (or a per-namespace setting); derive an ETag from the stored blob. Streaming is covered by #blob-20261029-004.
//
// Resolved 2026-12-14: core/abstract/blobtype.go owns the transport-neutral
// policy. Uploads coerce active web types (HTML, SVG, XML, JavaScript) to
// application/octet-stream and drop invalid declarations, downloads default to
// Content-Disposition: attachment with inline only for a conservative
// allow-list, and every blob response carries CSP sandbox, nosniff,
// Accept-Ranges, ETag (content hash), Last-Modified and Cache-Control. The
// download handler evaluates If-None-Match (weak validators compare equal) and
// If-Modified-Since and answers 304 with no body; the fasthttp and Wails
// transports both emit the bodyless 304 and share the header policy.
// Regression coverage: core/abstract/blobtype_test.go,
// core/interface/http/blob_response_test.go, and the conditional-download tests
// in core/system/blobs/blobs_test.go.

// blobResponse turns a blob payload into an HTTP response. Every blob
// advertises byte ranges; a Blob carrying a Range becomes a 206 with an
// inclusive Content-Range (fasthttp derives Content-Length from Body).
// Content-Disposition, CSP, nosniff and the cache validators come from the
// transport-neutral blob policy in core/abstract.
func blobResponse(blob abstract.Blob) Response {
        headers := blob.HTTPHeaders()
        if blob.NotModified {
                return Response{Status: statusNotModified, Headers: headers}
        }
        status := statusOK
        if r := blob.Range; r != nil {
                status = statusPartialContent
                headers["Content-Range"] = []string{fmt.Sprintf("bytes %d-%d/%d", r.Start, r.End, r.Total)}
        }
        if blob.Stream != nil {
                body := &streamedBlobBody{Reader: blob.Stream, Size: blob.Size}
                switch {
                case blob.Release != nil:
                        body.release = blob.Release
                default:
                        if c, ok := blob.Stream.(io.Closer); ok {
                                body.release = func() { _ = c.Close() }
                        }
                }
                return Response{Status: status, Body: body, Headers: headers}
        }
        return Response{Status: status, Body: blob.Data, Headers: headers}
}

// streamedBlobBody is a blob reader handed to the response writer. It is
// distinct from a plain io.Reader so the writer knows to copy it as a raw body
// (not JSON) and to release the store reader when the write finishes.
type streamedBlobBody struct {
        Reader  io.Reader
        Size    int64
        release func()
}

func (b *streamedBlobBody) close() {
        if b.release != nil {
                b.release()
        }
}

// drainChannelResponse collects a non-streaming document channel into a single
// JSON body, sanitizing each document once and releasing the superseded
// originals. The sanitized clones are handed to the response and released after
// the body is written, mirroring serializeOutputField.
func drainChannelResponse(docCh <-chan *document.Document) Response {
        docs := make([]*document.Document, 0)
        for d := range docCh {
                if d == nil {
                        continue
                }
                sane, err := d.Sanitize()
                if err != nil || sane == nil {
                        d.Release()
                        continue
                }
                sd, ok := sane.(*document.Document)
                if !ok {
                        d.Release()
                        continue
                }
                if sd != d {
                        d.Release()
                }
                docs = append(docs, sd)
        }
        return Response{
                Status:  statusOK,
                Body:    map[string]any{"items": docs},
                Release: func() { releaseDocuments(docs) },
        }
}

func emptyResponse(intent abstract.Verb) Response {
        status := statusOK
        if intent == abstract.Create {
                status = statusCreated
        }
        if intent == abstract.Delete {
                status = statusNoContent
        }
        return Response{Status: status}
}

// acceptedResponse is the envelope for fire-and-forget dispatches: 202
// Accepted plus the correlation ID of the accepted message.
func acceptedResponse(id string) Response {
        return Response{
                Status: statusAccepted,
                Body: map[string]any{
                        "data": map[string]any{
                                "id":     id,
                                "status": "accepted",
                        },
                        "metadata": map[string]any{},
                },
        }
}

func createStatus(intent abstract.Verb) int {
        if intent == abstract.Create {
                return statusCreated
        }
        return statusOK
}

func locationHeader(intent abstract.Verb, doc data.Documenter, httpPath string) map[string][]string {
        if intent != abstract.Create {
                return nil
        }
        if id := doc.ID(); id != "" {
                return map[string][]string{"Location": {httpPath + "/" + id}}
        }
        return nil
}

// @note #perf-20261129-003 issue : HTTP serialization re-sanitizes an already-sanitized result
// @status resolved
// @see #perf-20261129-002
// @priority high
//
// The sanitization dispatcher has already replaced res.Document with a clone.
// Calling Sanitize() again here deep-copies it once more and leaves this clone
// unreleased: Result.Release() runs after the response is written and only
// sees the dispatcher's clone. Reuse the sanitized document or release the old
// clone explicitly when replacing it.
//
// Resolved 2026-12-13: serialization reuses the sanitized documents already in
// the result and transfers ownership to the response. The handler clears the
// result fields it handed over, and Response.Release returns the documents to
// their pools after the transport has written the body.

func releaseDocuments(docs []*document.Document) {
        for _, d := range docs {
                if d != nil {
                        d.Release()
                }
        }
}

func serializeOutputField(result *abstract.Result, output *definition.Schema, intent abstract.Verb, httpPath string) (Response, bool) {
        status := createStatus(intent)

        // The concrete result payload is the ground truth for the response body,
        // not the output schema's declared shape: the schema is introspection only
        // and may be a flat model schema (service codegen) or a wrapper envelope
        // (feature DTOs). Serialize whichever result field the handler populated.
        //
        // The documents were already sanitized exactly once by the dispatcher;
        // transfer them to the response so the transport can release them after
        // writing. Clearing the result field prevents the handler's deferred
        // result.Release() from returning the same documents early.
        if result.Document != nil {
                doc := result.Document
                result.Document = nil
                return Response{
                        Status:  status,
                        Body:    doc,
                        Headers: locationHeader(intent, doc, httpPath),
                        Release: doc.Release,
                }, true
        }
        if result.Documents != nil {
                docs := result.Documents
                result.Documents = nil
                return Response{
                        Status:  statusOK,
                        Body:    docs,
                        Release: func() { releaseDocuments(docs) },
                }, true
        }
        if result.Page != nil {
                docs := result.Page.Documents
                result.Page.Documents = nil
                return Response{
                        Status:  statusOK,
                        Body:    docs,
                        Page:    result.Page.Pagination,
                        Release: func() { releaseDocuments(docs) },
                }, true
        }
        return Response{}, false
}

func copyMeta(resp *Response, result *abstract.Result) {
        resp.Metadata = result.Metadata
        promoteMetadataHeaders(resp)
}

var metaHeaderPromotions = map[string]string{
        "rates": "X-RateLimit",
}

func promoteMetadataHeaders(resp *Response) {
        for key, headerPrefix := range metaHeaderPromotions {
                v, ok := resp.Metadata[key]
                if !ok {
                        continue
                }
                m, ok := v.(*runtime.RateLimitMeta)
                if !ok {
                        continue
                }
                if resp.Headers == nil {
                        resp.Headers = map[string][]string{}
                }
                resp.Headers[headerPrefix+"-Remaining"] = []string{strconv.Itoa(m.Remaining)}
                resp.Headers[headerPrefix+"-Limit"] = []string{strconv.Itoa(m.Limit)}
                resp.Headers[headerPrefix+"-Reset"] = []string{strconv.FormatInt(m.ResetAt, 10)}
        }
}

func extractSessionToken(result *abstract.Result) string {
        if result == nil {
                return ""
        }
        return result.SessionToken
}

func (o *Interface) attachCookieToResponse(resp Response, result *abstract.Result, name string) Response {
        switch name {
        case msgSessionCreate:
                token := extractSessionToken(result)
                if token == "" {
                        return resp
                }
                resp.Cookies = append(resp.Cookies, newSessionCookie(
                        o.cookieCfg.SessionName, token, o.cookieCfg.SessionPath, o.sessionTTL, o.cookieCfg,
                ))

        case msgSessionDelete:
                if o.cookieCfg.SessionName != "" {
                        resp.Cookies = append(resp.Cookies, clearSessionCookie(
                                o.cookieCfg.SessionName, o.cookieCfg.SessionPath, o.cookieCfg,
                        ))
                }
        }
        return resp
}

func (o *Interface) attachCookieClearingResponse(resp Response, name string) Response {
        if name == msgSessionCreate || name == msgSessionDelete {
                if o.cookieCfg.SessionName != "" {
                        resp.Cookies = append(resp.Cookies, clearSessionCookie(
                                o.cookieCfg.SessionName, o.cookieCfg.SessionPath, o.cookieCfg,
                        ))
                }
        }
        return resp
}
