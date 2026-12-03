package wails

import (
	"net/http"
	"net/http/httptest"
	"testing"

	hestia "github.com/asaidimu/hestia/core"
	"github.com/asaidimu/hestia/core/runtime"
)

func TestSetupDefaults(t *testing.T) {
	var cfg SetupConfig
	cfg.applyDefaults()

	if cfg.Hestia.Mode != runtime.RunModeLocal {
		t.Fatalf("Mode = %q, want %q", cfg.Hestia.Mode, runtime.RunModeLocal)
	}
	if cfg.Hestia.PersistenceFactory == nil {
		t.Fatal("PersistenceFactory should default to embedded SQLite")
	}
	if cfg.Hestia.BuildInterfaces == nil {
		t.Fatal("BuildInterfaces should default to an empty interface set")
	}
	if got := cfg.Hestia.BuildInterfaces(nil); len(got) != 0 {
		t.Fatalf("default interfaces = %v, want none", got)
	}
}

func TestSetupDefaultsPreserveCallerChoices(t *testing.T) {
	called := false
	build := func(*hestia.Application, ...*runtime.Config) []runtime.Interface {
		called = true
		return nil
	}
	cfg := SetupConfig{Hestia: hestia.SetupConfig{
		Mode:            runtime.RunModeRemote,
		BuildInterfaces: build,
	}}
	cfg.applyDefaults()

	if cfg.Hestia.Mode != runtime.RunModeRemote {
		t.Fatalf("Mode = %q, want caller-supplied %q", cfg.Hestia.Mode, runtime.RunModeRemote)
	}
	cfg.Hestia.BuildInterfaces(nil)
	if !called {
		t.Fatal("caller-supplied BuildInterfaces was replaced")
	}
}

func TestNewForAppRejectsNil(t *testing.T) {
	if _, err := NewForApp(nil, Options{}); err == nil {
		t.Fatal("NewForApp(nil) should fail")
	}
}

func TestSetupCleansUpWhenHestiaIsNotBooted(t *testing.T) {
	t.Setenv("APP_DATA_DIR", t.TempDir())
	t.Setenv("SESSION_SECRET", "test-secret")
	bootstrap := false

	_, err := Setup(SetupConfig{Hestia: hestia.SetupConfig{
		ProjectName: "wails-setup-test",
		Bootstrap:   &bootstrap,
	}})
	if err == nil {
		t.Fatal("Setup should fail when Hestia is not booted")
	}
}

func TestChainMiddlewareKeepsAPIRouteInFront(t *testing.T) {
	var order []string
	api := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "api")
			next.ServeHTTP(w, r)
		})
	}
	asset := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "asset")
			next.ServeHTTP(w, r)
		})
	}

	handler := chainMiddleware(api, asset)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		order = append(order, "handler")
		w.WriteHeader(http.StatusNoContent)
	}))

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/test", nil))
	if rr.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rr.Code)
	}
	want := []string{"api", "asset", "handler"}
	if len(order) != len(want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("order = %v, want %v", order, want)
		}
	}
}

func TestChainMiddlewareWithoutExisting(t *testing.T) {
	called := false
	api := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			next.ServeHTTP(w, r)
		})
	}
	handler := chainMiddleware(api, nil)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if !called {
		t.Fatal("api middleware was not called")
	}
}
