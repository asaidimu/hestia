package wails

import (
	"net/http"
	"strings"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// V3Service exposes only the methods Hestia's generated Wails v3 bindings need.
// Wails v3 binding generation rejects unsupported exported types, so this
// wrapper intentionally does not embed *Adapter.
type V3Service struct {
	adapter *Adapter
}

// NewV3Service wraps adapter for registration as a Wails v3 service.
func NewV3Service(adapter *Adapter) *V3Service {
	return &V3Service{adapter: adapter}
}

// Dispatch dispatches a Hestia message through the adapter.
func (s *V3Service) Dispatch(req Request) (Response, error) {
	return s.adapter.Dispatch(req)
}

// Login authenticates a user and stores the desktop session.
func (s *V3Service) Login(email, password string) (map[string]any, error) {
	return s.adapter.Login(email, password)
}

// SwitchUser replaces the active desktop session for local_switch apps.
func (s *V3Service) SwitchUser(email, password string) (map[string]any, error) {
	return s.adapter.SwitchUser(email, password)
}

// Logout clears the desktop session.
func (s *V3Service) Logout() error {
	return s.adapter.Logout()
}

// IsAuthenticated reports whether the desktop session is still valid.
func (s *V3Service) IsAuthenticated() bool {
	return s.adapter.IsAuthenticated()
}

// PickFile opens the native file dialog and returns a single-use token for the
// selected file. Local run mode only; the path never crosses into JavaScript.
func (s *V3Service) PickFile(req PickFileRequest) (PickedFile, error) {
	return s.adapter.PickFile(req)
}

// PickFiles opens the native file dialog with multi-selection and returns a
// single-use token per selected file.
func (s *V3Service) PickFiles(req PickFileRequest) ([]PickedFile, error) {
	return s.adapter.PickFiles(req)
}

// ReleaseFile makes a native pick token unusable. It is idempotent and also
// runs automatically after a native upload.
func (s *V3Service) ReleaseFile(token string) error {
	return s.adapter.ReleaseFile(token)
}

// Connection reports the real loopback HTTP server the webview can call
// directly for blob bodies, media streams and other traffic a JSON binding
// cannot carry. The server is bound to a random 127.0.0.1 port in local mode.
func (s *V3Service) Connection() (ConnectionInfo, error) {
	return s.adapter.Connection()
}

// ServeHTTP serves the token-scoped local file route. Wails mounts it when the
// service is registered with `application.ServiceOptions{Route: LocalBlobRoute}`.
func (s *V3Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.adapter.localFileHandler().ServeHTTP(w, r)
}

// ServiceName is the name used for Wails v3 binding generation.
func (s *V3Service) ServiceName() string {
	return "Hestia"
}

// Attach wires the Hestia service, native blob stream and local file route onto
// a Wails application. API HTTP middleware is separate because Wails requires
// it at application-construction time; use V3RouteMiddleware there.
//
//	desktop := application.New(application.Options{
//	    Services: []application.Service{application.NewService(&myService{})},
//	    Assets: application.AssetOptions{
//	        Middleware: wails.V3RouteMiddleware(adapter),
//	    },
//	})
//	wails.Attach(desktop, adapter)
func Attach(app *application.App, adapter *Adapter) error {
	if app == nil || adapter == nil {
		return common.NewSystemError("INVALID_ARGUMENT", "Attach requires an application and adapter")
	}

	opts := application.ServiceOptions{}
	if adapter.localMode() {
		opts.Route = LocalBlobRoute
	}
	app.RegisterService(application.NewServiceWithOptions(
		NewV3Service(adapter),
		opts,
	))
	RegisterBlobStream(app, adapter)
	return nil
}

// V3RouteMiddleware routes API requests to the adapter's HTTP handler while
// leaving all other requests to the embedded frontend assets.
func V3RouteMiddleware(adapter *Adapter) application.Middleware {
	handler := adapter.Handler()
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == adapter.prefix || strings.HasPrefix(r.URL.Path, adapter.prefix+"/") {
				handler.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
