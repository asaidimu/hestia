package wails

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/data"
	"github.com/asaidimu/go-anansi/v8/core/document"
	"github.com/asaidimu/go-anansi/v8/core/schema/definition"
	hestia "github.com/asaidimu/hestia/core"
	"github.com/asaidimu/hestia/core/abstract"
	httpapi "github.com/asaidimu/hestia/core/interface/http"
	"github.com/asaidimu/hestia/core/runtime"
	"github.com/asaidimu/hestia/core/runtime/audit"
	runtimecontext "github.com/asaidimu/hestia/core/runtime/context"
	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
	"github.com/asaidimu/hestia/core/runtime/route"
)

type Request struct {
	Name      string              `json:"name"`
	Arguments map[string]string   `json:"arguments"`
	Modifiers map[string][]string `json:"modifiers,omitempty"`
	Payload   any                 `json:"payload,omitempty"`
}

type Response struct {
	Data   any `json:"data"`
	Status int `json:"status"`
}

type Options struct {
	Dispatcher    abstract.Dispatcher
	Internal      abstract.Dispatcher
	CredProvider  abstract.CredentialsProvider
	Registrations []abstract.MessageRegistration

	// Mode selects the run mode. Native file-dialog and stream helpers are only
	// available in RunModeLocal; the zero value (RunModeRemote) keeps them off.
	Mode abstract.RunMode

	// SourceIP is the audit source IP label for in-process Dispatch calls.
	// Default: "wails".
	SourceIP string
	// UserAgent is the audit user-agent label for in-process Dispatch calls.
	// Default: "hestia-wails".
	UserAgent string
	// APIPrefix is the URL prefix for the HTTP handler.
	// Default: "/api".
	APIPrefix string
}

type routeEntry struct {
	method string
	path   string
	name   string
	intent abstract.Verb
	input  abstract.Input
	output *definition.Schema
}

type Adapter struct {
	opts Options

	mu           sync.RWMutex
	sessionToken string
	userID       string
	claims       *abstract.Claims

	sourceIP string
	agent    string
	prefix   string
	routes   []routeEntry

	// files is the opaque token registry for native-dialog picks. Paths never
	// cross into JavaScript; the pick returns a single-use token instead.
	files *localFiles
}

func New(opts Options) *Adapter {
	a := &Adapter{opts: opts, files: newLocalFiles()}
	a.sourceIP = opts.SourceIP
	if a.sourceIP == "" {
		a.sourceIP = "wails"
	}
	a.agent = opts.UserAgent
	if a.agent == "" {
		a.agent = "hestia-wails"
	}
	a.prefix = opts.APIPrefix
	if a.prefix == "" {
		a.prefix = "/api"
	}
	a.buildRoutes()
	return a
}

// NewForApp builds an adapter from a booted Hestia application. The
// dispatcher chain, internal dispatcher, credentials provider, registrations
// and effective run mode are derived from the app, so callers only supply the
// optional transport knobs (API prefix, audit labels).
func NewForApp(app *hestia.Application, opts Options) (*Adapter, error) {
	if app == nil {
		return nil, common.NewSystemError("INVALID_ARGUMENT", "NewForApp requires a Hestia application")
	}
	mod := app.SystemModule()
	if mod == nil {
		return nil, common.NewSystemError("APP_NOT_BOOTED", "the Hestia application has no system module; boot it before creating a Wails adapter")
	}

	opts.Dispatcher = mod.DispatcherChain(app.Dispatcher())
	opts.Internal = app.Dispatcher()
	opts.CredProvider = mod.CredentialsProvider()
	opts.Registrations = app.Registrations()
	if opts.Mode == "" {
		opts.Mode = app.RunMode()
	}
	return New(opts), nil
}

// localMode reports whether native-dialog blob transfer is allowed.
func (a *Adapter) localMode() bool {
	return a.opts.Mode.IsLocal()
}

func (a *Adapter) Start(bootstrapped bool) {
	a.buildRoutes()
}

func (a *Adapter) Restart(bootstrapped bool) {
	a.routes = nil
	a.buildRoutes()
}

func (a *Adapter) Login(email, password string) (map[string]any, error) {
	ctx := context.Background()
	doc := data.MustNewDocument(map[string]any{}, ctx)
	doc.Set("payload", map[string]any{"email": email, "password": password})

	msg := dispatch.NewMessage("system:auth:session:create", ctx, doc)
	result, err := dispatch.Await(ctx, a.opts.Internal, msg)
	if err != nil {
		return nil, err
	}

	token := result.SessionToken
	if token == "" {
		return nil, fmt.Errorf("authentication succeeded but no session token was returned")
	}

	info, err := a.opts.CredProvider.ValidateSession(token)
	if err != nil {
		return nil, fmt.Errorf("failed to validate new session: %w", err)
	}

	claims := a.resolveClaims(ctx, info.UserID)

	a.mu.Lock()
	a.sessionToken = token
	a.userID = info.UserID
	a.claims = claims
	a.mu.Unlock()

	if result.Document != nil {
		sane, _ := result.Document.Sanitize()
		if sane != nil {
			return sane.ToMap(), nil
		}
	}
	return map[string]any{}, nil
}

func (a *Adapter) Logout() error {
	a.mu.Lock()
	a.sessionToken = ""
	a.userID = ""
	a.claims = nil
	a.mu.Unlock()
	return nil
}

func (a *Adapter) IsAuthenticated() bool {
	a.mu.RLock()
	token := a.sessionToken
	claims := a.claims
	a.mu.RUnlock()

	if token == "" || claims == nil {
		return false
	}

	info, err := a.opts.CredProvider.ValidateSession(token)
	if err != nil {
		return false
	}
	return info.ExpiresAt > time.Now().Unix()
}

// Dispatch dispatches a Hestia message through the adapter and projects the
// result into the JSON-only Response shape used by Wails bindings. Blob payloads
// cannot cross a binding (they are streamed or written to disk), so a streamed
// blob result is refused here rather than silently returning nil.
func (a *Adapter) Dispatch(req Request) (Response, error) {
	result, err := a.DispatchResult(req)
	if err != nil {
		status := http.StatusInternalServerError
		code := "INTERNAL_ERROR"
		var sysErr *common.SystemError
		if errors.As(err, &sysErr) {
			status = httpapi.SystemErrorToStatus(sysErr)
			code = sysErr.Code
		}
		return Response{
			Data:   map[string]any{"data": nil, "metadata": map[string]any{}, "error": map[string]any{"code": code, "message": err.Error()}},
			Status: status,
		}, err
	}

	if result != nil && result.Blob.Stream != nil {
		result.Release()
		return Response{
			Status: http.StatusNotImplemented,
			Data: map[string]any{"data": nil, "metadata": map[string]any{}, "error": map[string]any{
				"code":    "BLOB_REQUIRES_STREAM_TRANSPORT",
				"message": "blob bytes cannot cross a Wails binding; use the hestia:blob stream (pickAndSave) or HTTP",
			}},
		}, common.NewSystemError("BLOB_REQUIRES_STREAM_TRANSPORT", "blob bytes cannot cross a Wails binding; use the hestia:blob stream (pickAndSave) or HTTP")
	}

	return buildResponse(result), nil
}

// DispatchResult runs req through the chain and returns the raw result.
// Transports that can move bytes outside JSON (the native save path, a future
// streamed HTTP response) use this instead of Dispatch.
func (a *Adapter) DispatchResult(req Request) (*abstract.Result, error) {
	return a.DispatchResultWithContext(context.Background(), req)
}

// DispatchResultWithContext is DispatchResult with a caller-owned context. The
// native blob stream uses it so closing the stream or cancelling an operation
// aborts the in-flight download.
func (a *Adapter) DispatchResultWithContext(base context.Context, req Request) (*abstract.Result, error) {
	if base == nil {
		base = context.Background()
	}
	ctx := base

	doc := data.MustNewDocument(map[string]any{}, ctx)
	args := make(map[string]any)
	for k, v := range req.Arguments {
		args[k] = v
	}
	doc.Set("arguments", args)

	mods := make(map[string]any)
	for k, vals := range req.Modifiers {
		if len(vals) > 0 {
			mods[k] = vals[0]
		}
	}
	doc.Set("modifiers", mods)
	if ct, ok := mods["content_type"]; ok {
		// Declared context fields bind from the document's "context" section
		// (that is where the HTTP transport lifts them from headers).
		doc.Set("context", map[string]any{"content_type": ct})
	}

	if req.Payload != nil {
		payload := req.Payload
		if s, ok := payload.(string); ok {
			if decoded, err := base64.StdEncoding.DecodeString(s); err == nil && len(decoded) > 0 {
				payload = decoded
			}
		}
		doc.Set("payload", payload)
	}

	// Transport context (in-process, so use static descriptors)
	ctx = a.nativeContext(ctx)

	if schema := a.lookupSchema(req.Name); schema != nil {
		if issues, ok := dispatch.ValidateInputDocument(schema, doc); !ok {
			return nil, common.NewSystemError("VALIDATION_ERROR", "input validation failed").WithIssues(issues)
		}
	}

	msg := dispatch.NewMessage(req.Name, ctx, doc)
	result, err := dispatch.Await(ctx, a.opts.Dispatcher, msg)
	if err != nil {
		return nil, err
	}

	a.mu.Lock()
	// @note #review2-20260821-002 issue : ValidateSession result used without checking ExpiresAt
	// @status resolved
	// @priority medium
	// @tags #security #auth #review
	// @see #review2-20260821-001
	//
	// Resolved by fix to #review2-20260821-001: SessionService.Validate now rejects expired tokens, so all call sites are protected.
	//
	// Two call sites in this file (around line 122, in the post-login flow, and here around line 245-251, in dispatch response handling) consume the ValidateSession result and set a.userID/a.claims without checking info.ExpiresAt. Contrast with the correctly-guarded call sites at lines 163-167, 179-182, and 382-395 in this same file, which all check info.ExpiresAt > time.Now().Unix() before trusting the claims. The line-122 case is low risk in practice (it runs immediately after a fresh login, so the token cannot yet be expired), but the line-245 case handles an arbitrary dispatch response and has no such guarantee. This is a symptom of the root cause at #review2-20260821-001: SessionService.Validate does not enforce its own expiry, so every caller must remember to, and this file shows that as inconsistent in practice.
	if token := result.SessionToken; token != "" {
		a.sessionToken = token
		info, err := a.opts.CredProvider.ValidateSession(token)
		if err == nil {
			a.userID = info.UserID
			a.claims = a.resolveClaims(ctx, info.UserID)
		}
	}
	if req.Name == "system:auth:session:delete" {
		a.sessionToken = ""
		a.userID = ""
		a.claims = nil
	}
	a.mu.Unlock()

	return result, nil
}

func (a *Adapter) Handler() http.Handler {
	return http.HandlerFunc(a.serveHTTP)
}

func (a *Adapter) buildRoutes() {
	for _, reg := range a.opts.Registrations {
		if reg.Internal {
			continue
		}

		httpMethod := route.IntentToHTTPMethod(reg.Intent)
		httpPath := route.DeriveRoute(reg.Name, reg.Input.Arguments())
		httpPath = a.prefix + httpPath

		a.routes = append(a.routes, routeEntry{
			method: httpMethod,
			path:   route.IntentToHTTPPath(reg.Intent, httpPath),
			name:   reg.Name,
			intent: reg.Intent,
			input:  reg.Input,
			output: reg.Output,
		})
	}
}

func (a *Adapter) lookupSchema(name string) *definition.Schema {
	for _, reg := range a.opts.Registrations {
		if reg.Name == name {
			return reg.Input.Schema
		}
	}
	return nil
}

func (a *Adapter) resolveClaims(ctx context.Context, userID string) *abstract.Claims {
	if userID == "" {
		return &abstract.Claims{}
	}

	doc := data.MustNewDocument(map[string]any{}, ctx)
	doc.Set("arguments", map[string]any{"user_id": userID})

	msg := dispatch.NewMessage("system:users:user:get", ctx, doc)
	result, err := dispatch.Await(ctx, a.opts.Internal, msg)
	if err != nil || result == nil || result.Document == nil {
		return &abstract.Claims{UserID: userID}
	}

	email, _ := result.Document.GetString("email")
	perms, _ := result.Document.GetStringArray("permissions")
	if perms == nil {
		perms = []string{}
	}

	return &abstract.Claims{
		UserID:    userID,
		Email:     email,
		Scopes:    perms,
		TokenType: "session",
	}
}

func (a *Adapter) authenticatedContext(ctx context.Context, claims *abstract.Claims) context.Context {
	if claims == nil {
		claims = &abstract.Claims{}
	}
	ctx = runtimecontext.ContextWithClaims(ctx, claims)

	if claims.UserID != "" {
		ctx = runtime.ContextWithAuditIdentity(ctx, claims.UserID, audit.ActorTypeUser, audit.AuthMethodPassword)
	}

	a.mu.RLock()
	token := a.sessionToken
	a.mu.RUnlock()
	if token != "" {
		ctx = runtimecontext.ContextWithSessionID(ctx, token)
	}

	return ctx
}

// sessionClaims resolves the desktop session's user claims, or nil when there
// is no live session.
func (a *Adapter) sessionClaims(ctx context.Context) *abstract.Claims {
	a.mu.RLock()
	token := a.sessionToken
	a.mu.RUnlock()
	if token == "" {
		return nil
	}
	info, err := a.opts.CredProvider.ValidateSession(token)
	if err != nil || info.ExpiresAt <= time.Now().Unix() {
		return nil
	}
	return a.resolveClaims(ctx, info.UserID)
}

// nativeContext stamps an in-process dispatch with the same audit transport,
// trace and identity that DispatchResult uses. Native blob operations build
// their message by hand (to attach a BlobSource), so they share this.
func (a *Adapter) nativeContext(base context.Context) context.Context {
	traceID := dispatch.MustNewID()
	ctx := runtime.ContextWithAuditTransport(base, a.sourceIP, a.agent, traceID)
	ctx = runtimecontext.ContextWithTraceID(ctx, traceID)
	return a.authenticatedContext(ctx, a.sessionClaims(ctx))
}

func (a *Adapter) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, a.prefix) {
		http.NotFound(w, r)
		return
	}

	for _, route := range a.routes {
		if route.method != "" && route.method != r.Method {
			continue
		}
		params := httpapi.ExtractPathParams(route.path, r.URL.Path)
		if params == nil && route.path != r.URL.Path {
			continue
		}

		ctx := r.Context()

		// Transport context
		reqID := r.Header.Get("X-Request-ID")
		ctx = runtime.ContextWithAuditTransport(ctx, r.RemoteAddr, r.UserAgent(), reqID)

		// Trace ID
		traceID := reqID
		if traceID == "" {
			traceID = dispatch.MustNewID()
		}
		ctx = runtimecontext.ContextWithTraceID(ctx, traceID)

		// Resource ID from route definition
		if route.input.ResourceIDField != "" {
			if rid, ok := params[route.input.ResourceIDField]; ok && rid != "" {
				ctx = runtimecontext.ContextWithResourceID(ctx, rid)
			}
		}

		var claims *abstract.Claims
		if cookie, err := r.Cookie("session"); err == nil && cookie.Value != "" {
			info, err := a.opts.CredProvider.ValidateSession(cookie.Value)
			if err == nil && info.ExpiresAt > time.Now().Unix() {
				claims = a.resolveClaims(ctx, info.UserID)
			}
		}
		if claims == nil {
			a.mu.RLock()
			token := a.sessionToken
			a.mu.RUnlock()
			if token != "" {
				info, err := a.opts.CredProvider.ValidateSession(token)
				if err == nil && info.ExpiresAt > time.Now().Unix() {
					claims = a.resolveClaims(ctx, info.UserID)
				}
			}
		}
		ctx = a.authenticatedContext(ctx, claims)

		doc, err := buildDoc(ctx, r, params, route.input)
		if err != nil {
			writeError(w, common.NewSystemError("VALIDATION_ERROR", "input validation failed").WithIssues([]common.Issue{{Code: "INVALID_INPUT", Message: err.Error()}}))
			return
		}

		if issues, ok := dispatch.ValidateInputDocument(route.input.Schema, doc); !ok {
			writeError(w, common.NewSystemError("VALIDATION_ERROR", "input validation failed").WithIssues(issues))
			return
		}

		msg := dispatch.NewMessage(route.name, ctx, doc)
		result, err := dispatch.Await(ctx, a.opts.Dispatcher, msg)
		if err != nil {
			writeError(w, err)
			return
		}

		writeResult(w, result, route.intent)
		return
	}

	http.NotFound(w, r)
}

func buildResponse(result *abstract.Result) Response {
	meta := map[string]any{}
	resp := Response{Status: 200}

	if result == nil {
		resp.Data = map[string]any{"data": nil, "metadata": meta}
		return resp
	}

	switch {
	case result.Document != nil:
		sane, _ := result.Document.Sanitize()
		resp.Data = map[string]any{"data": sane, "metadata": meta}

	case result.Documents != nil:
		items := make([]data.Documenter, 0, len(result.Documents))
		for _, d := range result.Documents {
			if sane, _ := d.Sanitize(); sane != nil {
				items = append(items, sane)
			}
		}
		resp.Data = map[string]any{"data": items, "metadata": meta}

	case result.Page != nil:
		if p := result.Page.Pagination; p != nil {
			meta["page"] = p
		}
		items := make([]data.Documenter, 0, len(result.Page.Documents))
		for _, d := range result.Page.Documents {
			if sane, _ := d.Sanitize(); sane != nil {
				items = append(items, sane)
			}
		}
		resp.Data = map[string]any{"data": items, "metadata": meta}

	case result.Blob.Data != nil || result.Blob.Stream != nil:
		// Blob bytes cannot cross a Wails binding. Surface the metadata and a
		// stable code instead of a silent nil, so callers learn to use the
		// native save path (or HTTP) rather than thinking the blob is empty.
		meta["blob"] = map[string]any{
			"content_type": result.Blob.ContentType,
			"size":         result.Blob.Size,
			"transfer":     "stream",
		}
		resp.Status = http.StatusNotImplemented
		resp.Data = map[string]any{"data": nil, "metadata": meta, "error": map[string]any{
			"code":    "BLOB_REQUIRES_STREAM_TRANSPORT",
			"message": "blob bytes cannot cross a Wails binding; use the hestia:blob stream (pickAndSave) or HTTP",
		}}

	default:
		resp.Data = map[string]any{"data": nil, "metadata": meta}
	}

	return resp
}

func buildDoc(ctx context.Context, r *http.Request, pathParams map[string]string, input abstract.Input) (data.Documenter, error) {
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
	}
	pool, err := document.NewDocumentPool(input.Schema)
	if err != nil {
		return nil, err
	}
	req := httpapi.Request{
		Body:       body,
		PathParams: pathParams,
		Query:      r.URL.Query(),
		Headers:    map[string][]string{"Content-Type": {r.Header.Get("Content-Type")}},
	}
	return httpapi.BuildInputDocument(pool, input, req)
}

func writeResult(w http.ResponseWriter, result *abstract.Result, _ abstract.Verb) {
	if result == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]any{"data": nil, "metadata": map[string]any{}})
		return
	}

	if result.Blob.Data != nil || result.Blob.Stream != nil {
		defer result.Release()
		ct := result.Blob.ContentType
		if ct == "" {
			ct = "application/octet-stream"
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r := result.Blob.Range; r != nil {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", r.Start, r.End, r.Total))
		}
		if result.Blob.Size > 0 {
			w.Header().Set("Content-Length", fmt.Sprintf("%d", result.Blob.Size))
		}
		if result.Blob.Range != nil {
			w.WriteHeader(http.StatusPartialContent)
		} else {
			w.WriteHeader(http.StatusOK)
		}
		_, _ = io.Copy(w, result.Blob.Reader())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	switch {
	case result.Document != nil:
		sane, _ := result.Document.Sanitize()
		json.NewEncoder(w).Encode(map[string]any{"data": sane, "metadata": map[string]any{}})

	case result.Documents != nil:
		items := make([]data.Documenter, 0, len(result.Documents))
		for _, d := range result.Documents {
			if sane, _ := d.Sanitize(); sane != nil {
				items = append(items, sane)
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"data": items, "metadata": map[string]any{}})

	case result.Page != nil:
		meta := map[string]any{}
		if p := result.Page.Pagination; p != nil {
			meta["page"] = p
		}
		items := make([]data.Documenter, 0, len(result.Page.Documents))
		for _, d := range result.Page.Documents {
			if sane, _ := d.Sanitize(); sane != nil {
				items = append(items, sane)
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"data": items, "metadata": meta})

	default:
		json.NewEncoder(w).Encode(map[string]any{"data": nil, "metadata": map[string]any{}})
	}
}

func writeError(w http.ResponseWriter, err error) {
	message := err.Error()
	status := http.StatusInternalServerError
	code := "INTERNAL_ERROR"

	var sysErr *common.SystemError
	if errors.As(err, &sysErr) {
		code = sysErr.Code
		status = httpapi.SystemErrorToStatus(sysErr)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
		"metadata": map[string]any{},
	})
}
