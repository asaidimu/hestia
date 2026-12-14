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
	cjson "github.com/asaidimu/go-anansi/v8/core/encoding/json"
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

	// IdentityStyle selects how identity is applied in the local chain. Empty
	// resolves from Mode: local -> local_open. Session-required styles make the
	// loopback server follow the adapter's active desktop session.
	IdentityStyle abstract.IdentityStyle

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

	// app is the booted Hestia application. It is used to mint the one-shot
	// local API key that authenticates the loopback HTTP server.
	app *hestia.Application

	// loopback is Hestia's real HTTP server, bound to a random port on
	// 127.0.0.1. Blob bodies, media streams and other operations that cannot
	// cross a JSON binding use it instead of the in-process bridge.
	loopback loopbackServer

	// shimMu guards lazy local-key creation for the loopback server.
	shimMu     sync.Mutex
	shimKey    string
	shimKeySet bool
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
	if opts.IdentityStyle == "" {
		opts.IdentityStyle = app.IdentityStyle()
	}
	adapter := New(opts)
	adapter.app = app
	return adapter, nil
}

// SetLoopback attaches Hestia's real HTTP server. It is called by Setup after
// Hestia boots; callers that build the adapter themselves may call it too.
func (a *Adapter) SetLoopback(server loopbackServer) {
	a.mu.Lock()
	a.loopback = server
	a.mu.Unlock()
}

// ConnectionInfo is the WebView-facing description of Hestia's loopback HTTP
// server. A JSON binding cannot carry raw bodies or media, so the frontend
// sends those requests directly to this base URL.
type ConnectionInfo struct {
	BaseURL   string `json:"baseUrl"`
	APIPrefix string `json:"apiPrefix"`
	// APIKey authenticates fetch/XHR requests that can set a header. Media
	// elements cannot, and local mode authenticates loopback requests through
	// localIdentity instead. Empty when key minting was unavailable.
	APIKey string `json:"apiKey,omitempty"`

	// IdentityStyle is the host-declared usage style. The webview uses it to
	// decide whether to show login UI and whether user switching is available.
	IdentityStyle abstract.IdentityStyle `json:"identityStyle"`
	// RequiresLogin is true for remote, local_auth and local_switch apps.
	RequiresLogin bool `json:"requiresLogin"`
	// SupportsSwitch is true only for local_switch apps.
	SupportsSwitch bool `json:"supportsSwitch"`
}

// Connection reports the loopback server address and a local API key. It is
// called once by the packaged Wails client during transport initialization.
//
// Identity metadata is always returned, even when the host did not expose a
// loopback server: the webview still needs to know whether to show login UI,
// and an empty BaseURL simply leaves its HTTP client on the Wails origin.
func (a *Adapter) Connection() (ConnectionInfo, error) {
	a.mu.RLock()
	server := a.loopback
	prefix := a.prefix
	a.mu.RUnlock()

	base := ""
	if server != nil {
		base = server.BaseURL()
	}
	apiKey := ""
	if base != "" {
		apiKey = a.localAPIKey()
	}
	style := a.identityStyle()
	return ConnectionInfo{
		BaseURL:        base,
		APIPrefix:      prefix,
		APIKey:         apiKey,
		IdentityStyle:  style,
		RequiresLogin:  style.RequiresLogin(),
		SupportsSwitch: style.AllowsUserSwitch(),
	}, nil
}

const loopbackKeyName = "wails-loopback"

// localAPIKey creates a fresh API key for the local user on first use. The raw
// key is never persisted by Hestia, so it only lives in the adapter and the
// created key row. A previous key with the same name is deleted first, which
// keeps repeated boots from accumulating credentials.
func (a *Adapter) localAPIKey() string {
	// Session-required styles authenticate loopback requests with the adapter's
	// active session (see LoopbackAuthMiddleware), not a standing local key.
	if !a.localMode() || !a.identityStyle().AllowsImplicitIdentity() || a.app == nil || a.opts.Internal == nil {
		return ""
	}

	a.shimMu.Lock()
	defer a.shimMu.Unlock()
	if a.shimKeySet {
		return a.shimKey
	}
	a.shimKeySet = true

	mod := a.app.SystemModule()
	if mod == nil {
		return ""
	}
	userID := mod.LocalUserID()
	if userID == "" {
		return ""
	}

	ctx := runtimecontext.ContextWithClaims(context.Background(), &abstract.Claims{
		UserID:    userID,
		Email:     mod.AdminEmail(),
		TokenType: "local",
	})

	a.deleteLoopbackKeys(ctx)

	doc := data.MustNewDocument(map[string]any{}, ctx)
	doc.Set("payload", map[string]any{"name": loopbackKeyName})
	msg := dispatch.NewMessage("system:apikeys:key:create", ctx, doc)
	result, err := dispatch.Await(ctx, a.opts.Internal, msg)
	if err != nil || result == nil || result.Document == nil {
		return ""
	}
	key, _ := result.Document.GetString("key")
	a.shimKey = key
	return key
}

func (a *Adapter) deleteLoopbackKeys(ctx context.Context) {
	doc := data.MustNewDocument(map[string]any{}, ctx)
	msg := dispatch.NewMessage("system:apikeys:key:list", ctx, doc)
	result, err := dispatch.Await(ctx, a.opts.Internal, msg)
	if err != nil || result == nil {
		return
	}
	for _, d := range result.Documents {
		name, _ := d.GetString("name")
		if name != loopbackKeyName {
			continue
		}
		id, _ := d.GetString("_id_")
		if id == "" {
			continue
		}
		delDoc := data.MustNewDocument(map[string]any{}, ctx)
		delDoc.Set("arguments", map[string]any{"key_id": id})
		delMsg := dispatch.NewMessage("system:apikeys:key:delete", ctx, delDoc)
		_, _ = dispatch.Await(ctx, a.opts.Internal, delMsg)
	}
}

// localMode reports whether native-dialog blob transfer is allowed.
func (a *Adapter) localMode() bool {
	return a.opts.Mode.IsLocal()
}

// identityStyle returns the effective host-declared identity style.
func (a *Adapter) identityStyle() runtime.IdentityStyle {
	return a.opts.IdentityStyle.Effective(a.opts.Mode)
}

func (a *Adapter) Start(bootstrapped bool) {
	a.buildRoutes()
}

func (a *Adapter) Restart(bootstrapped bool) {
	a.routes = nil
	a.buildRoutes()
}

func (a *Adapter) Login(email, password string) (map[string]any, error) {
	token, userID, claims, data, err := a.authenticate(email, password)
	if err != nil {
		return nil, err
	}
	a.setSession(token, userID, claims)
	return data, nil
}

// SwitchUser replaces the active desktop session without a logged-out gap. It
// is only meaningful for the local_switch usage style; a failed login leaves
// the previous session intact.
func (a *Adapter) SwitchUser(email, password string) (map[string]any, error) {
	if !a.identityStyle().AllowsUserSwitch() {
		return nil, common.NewSystemError("USER_SWITCH_DISABLED", "this app does not support user switching").
			WithMessagef("identity style %q only supports login/logout", a.identityStyle())
	}

	token, userID, claims, data, err := a.authenticate(email, password)
	if err != nil {
		return nil, err
	}
	a.setSession(token, userID, claims)
	return data, nil
}

func (a *Adapter) authenticate(email, password string) (string, string, *abstract.Claims, map[string]any, error) {
	if a.opts.Internal == nil || a.opts.CredProvider == nil {
		return "", "", nil, nil, common.NewSystemError("ADAPTER_NOT_READY", "the Wails adapter has no auth dispatcher")
	}

	ctx := context.Background()
	doc := data.MustNewDocument(map[string]any{}, ctx)
	doc.Set("payload", map[string]any{"email": email, "password": password})

	msg := dispatch.NewMessage("system:auth:session:create", ctx, doc)
	result, err := dispatch.Await(ctx, a.opts.Internal, msg)
	if err != nil {
		return "", "", nil, nil, err
	}
	defer result.Release()
	if result == nil {
		return "", "", nil, nil, common.NewSystemError("AUTHENTICATION_FAILED", "authentication returned no result")
	}

	token := result.SessionToken
	if token == "" {
		return "", "", nil, nil, common.NewSystemError("AUTHENTICATION_FAILED", "authentication succeeded but no session token was returned")
	}

	info, err := a.opts.CredProvider.ValidateSession(token)
	if err != nil {
		return "", "", nil, nil, common.NewSystemError("AUTHENTICATION_FAILED", "failed to validate the new session").
			WithCause(err)
	}

	claims := a.resolveClaims(ctx, info.UserID)

	data := map[string]any{}
	if result.Document != nil {
		// The dispatcher already sanitized this document; reading it directly
		// avoids cloning it a second time for a status map.
		data = result.Document.ToMap()
	}
	return token, info.UserID, claims, data, nil
}

func (a *Adapter) setSession(token, userID string, claims *abstract.Claims) {
	a.mu.Lock()
	a.sessionToken = token
	a.userID = userID
	a.claims = claims
	a.mu.Unlock()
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
//
// @note #wails-dispatch-domain-errors-20261208-001 issue : Domain errors must resolve the Wails binding, not reject it
// @status resolved
// @priority P1
// @tags #wails #transport #errors
//
// Wails v3 rejects the JavaScript promise whenever a bound Go method returns a
// non-nil error. Dispatch already encodes domain failures as
// Response{Status, Data.error} (the same status/code/message shape the HTTP
// transport uses), but it also returned the Go error. The rejection discarded
// that structured response, so the JS WailsTransport synthesised a generic
// DISPATCH_ERROR from the error string. A 401 from
// system:auth:session:get then looked like a transport outage, and clients
// classified an anonymous user as "server unreachable".
//
// Dispatch now resolves with the structured Response and a nil error for every
// dispatcher outcome. The client contract (wails-transport.ts) is: status >=
// 400 -> throw SystemError{code, message}; 401 with notifyAuthStateChange ->
// onUnauthorized.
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
		// The error is data here, not a Go failure: returning it would make
		// Wails reject the call and lose the status/code above.
		return Response{
			Data:   map[string]any{"data": nil, "metadata": map[string]any{}, "error": map[string]any{"code": code, "message": err.Error()}},
			Status: status,
		}, nil
	}

	if result != nil && result.Blob.Stream != nil {
		result.Release()
		return Response{
			Status: http.StatusNotImplemented,
			Data: map[string]any{"data": nil, "metadata": map[string]any{}, "error": map[string]any{
				"code":    "BLOB_REQUIRES_STREAM_TRANSPORT",
				"message": "blob bytes cannot cross a Wails binding; use the hestia:blob stream (pickAndSave) or HTTP",
			}},
		}, nil
	}

	// buildResponse serializes the documents to raw JSON below, so the pooled
	// documents are no longer needed once it returns.
	defer result.Release()
	return buildResponse(result), nil
}

// marshalDocumentJSON serializes an already-sanitized pooled document to raw
// JSON so the document can be returned to its pool before the transport writes
// the response. Re-sanitizing here (the previous behaviour) cloned the document
// a second time; the clone and the document replaced by the dispatcher were
// both leaked.
func marshalDocumentJSON(d *document.Document) (json.RawMessage, bool) {
	if d == nil {
		return nil, false
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return nil, false
	}
	return raw, true
}

func marshalDocumentsJSON(docs []*document.Document) []json.RawMessage {
	items := make([]json.RawMessage, 0, len(docs))
	for _, d := range docs {
		if raw, ok := marshalDocumentJSON(d); ok {
			items = append(items, raw)
		}
	}
	return items
}

// buildInputDocument builds the dispatch input envelope. When the operation
// declares an input schema, the envelope goes through that schema's document
// pool so JSON numbers (which arrive as float64 from a Wails binding) are
// coerced into their declared integer/number fields. A schema-free document
// would keep float64 and fail validation for typed inputs such as a blob's
// `size` or `block_size`.
func buildInputDocument(ctx context.Context, schema *definition.Schema, args, mods map[string]any, payload any) (data.Documenter, error) {
	input := map[string]any{}

	// Mirror the HTTP transport: only materialise sections the input schema
	// declares. A schema-bound pool rejects unknown root fields, while the old
	// schema-free document silently accepted them.
	hasField := func(name string) bool {
		if schema == nil {
			return true
		}
		_, field := schema.FindField(name)
		return field != nil
	}

	if hasField("arguments") {
		input["arguments"] = args
	}
	if hasField("modifiers") {
		input["modifiers"] = mods
	}
	if ct, ok := mods["content_type"]; ok && hasField("context") {
		// Declared context fields bind from the document's "context" section
		// (that is where the HTTP transport lifts them from headers).
		input["context"] = map[string]any{"content_type": ct}
	}

	if payload != nil && hasField("payload") {
		if s, ok := payload.(string); ok {
			if decoded, err := base64.StdEncoding.DecodeString(s); err == nil && len(decoded) > 0 {
				payload = decoded
			}
		}
		input["payload"] = payload
	}

	if schema == nil {
		doc := data.MustNewDocument(map[string]any{}, ctx)
		for k, v := range input {
			doc.Set(k, v)
		}
		return doc, nil
	}

	pool, err := document.NewDocumentPool(schema)
	if err != nil {
		return nil, fmt.Errorf("build input pool: %w", err)
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, common.NewSystemError("VALIDATION_ERROR", "input is not JSON-serialisable").WithCause(err)
	}
	doc, err := pool.New()
	if err != nil {
		return nil, common.NewSystemError("VALIDATION_ERROR", "input validation failed").WithCause(err)
	}
	if err := cjson.Unmarshal(raw, doc); err != nil {
		return nil, common.NewSystemError("VALIDATION_ERROR", "input validation failed").WithCause(err)
	}
	return doc, nil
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

	args := make(map[string]any, len(req.Arguments))
	for k, v := range req.Arguments {
		args[k] = v
	}

	mods := make(map[string]any, len(req.Modifiers))
	for k, vals := range req.Modifiers {
		if len(vals) > 0 {
			mods[k] = vals[0]
		}
	}

	// Transport context (in-process, so use static descriptors)
	ctx = a.nativeContext(ctx)

	schema := a.lookupSchema(req.Name)
	doc, err := buildInputDocument(ctx, schema, args, mods, req.Payload)
	if err != nil {
		return nil, err
	}

	if schema != nil {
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

// LoopbackAuthMiddleware overlays the adapter's active desktop session onto
// requests sent to Hestia's loopback HTTP server. Media elements cannot set
// headers and the webview cannot read the HTTP-only session cookie set by a
// binding-based login, so without this a teller's blob/media requests would
// look anonymous. With no active session the middleware leaves the context
// untouched and the normal HTTP auth path decides.
func (a *Adapter) LoopbackAuthMiddleware() httpapi.Middleware {
	return func(ctx context.Context, req httpapi.Request, next httpapi.HandlerFunc) (httpapi.Response, error) {
		if claims := a.sessionClaims(ctx); claims != nil {
			ctx = a.authenticatedContext(ctx, claims)
		}
		return next(ctx, req)
	}
}

// sessionClaims resolves the desktop session's user claims, or nil when there
// is no live session.
func (a *Adapter) sessionClaims(ctx context.Context) *abstract.Claims {
	if a.opts.CredProvider == nil {
		return nil
	}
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
		item, _ := marshalDocumentJSON(result.Document)
		resp.Data = map[string]any{"data": item, "metadata": meta}

	case result.Documents != nil:
		resp.Data = map[string]any{"data": marshalDocumentsJSON(result.Documents), "metadata": meta}

	case result.Page != nil:
		if p := result.Page.Pagination; p != nil {
			meta["page"] = p
		}
		resp.Data = map[string]any{"data": marshalDocumentsJSON(result.Page.Documents), "metadata": meta}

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
		// Pass every header, not just Content-Type: staged uploads lift
		// X-Session-ID, X-Offset and X-Chunk-SHA256 into the declared context
		// fields. Dropping them makes blob:chunk fail with "X-Session-ID header
		// is required".
		Headers: r.Header,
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
	// Every path below either copies the blob reader or encodes the documents
	// synchronously, so the result can be released when this returns. Documents
	// were sanitized by the dispatcher; re-sanitizing here cloned them again.
	defer result.Release()

	if result.Blob.NotModified || result.Blob.Data != nil || result.Blob.Stream != nil {
		for key, values := range result.Blob.HTTPHeaders() {
			for _, value := range values {
				w.Header().Add(key, value)
			}
		}
		if result.Blob.NotModified {
			w.WriteHeader(http.StatusNotModified)
			return
		}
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
		item, _ := marshalDocumentJSON(result.Document)
		json.NewEncoder(w).Encode(map[string]any{"data": item, "metadata": map[string]any{}})

	case result.Documents != nil:
		json.NewEncoder(w).Encode(map[string]any{"data": marshalDocumentsJSON(result.Documents), "metadata": map[string]any{}})

	case result.Page != nil:
		meta := map[string]any{}
		if p := result.Page.Pagination; p != nil {
			meta["page"] = p
		}
		json.NewEncoder(w).Encode(map[string]any{"data": marshalDocumentsJSON(result.Page.Documents), "metadata": meta})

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
