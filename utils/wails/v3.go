package wails

import (
	"net/http"
	"strings"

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

// ServiceName is the name used for Wails v3 binding generation.
func (s *V3Service) ServiceName() string {
	return "Hestia"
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
