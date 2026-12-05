package wails

import (
	"context"
	"io/fs"
	"sync"

	"github.com/asaidimu/go-anansi/v8/core/common"
	hestia "github.com/asaidimu/hestia/core"
	httpapi "github.com/asaidimu/hestia/core/interface/http"
	hestiasqlite "github.com/asaidimu/hestia/core/persistence/sqlite"
	"github.com/asaidimu/hestia/core/runtime"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// SetupConfig configures a Hestia-backed Wails desktop application.
//
// The zero value is a local-mode desktop app with embedded SQLite and no
// server interfaces. Fill Hestia to customise boots (project name, admin seed,
// modules, migrations), Desktop for Wails options, and Window for the initial
// window.
type SetupConfig struct {
	// Hestia is the embedded application configuration. Mode defaults to
	// runtime.RunModeLocal and PersistenceFactory defaults to embedded SQLite.
	Hestia hestia.SetupConfig

	// Desktop is the Wails application configuration. Name defaults to the
	// Hestia project name, Assets.Handler defaults to the Assets filesystem,
	// and the API middleware is prepended to Assets.Middleware. Any other
	// Wails option is passed through unchanged.
	Desktop application.Options

	// Assets is served by Wails when Desktop.Assets.Handler is not set.
	// Typically the embed.FS containing the built frontend.
	Assets fs.FS

	// Window, when set, is created before Run. Additional windows can be
	// created through the embedded application.App.
	Window *application.WebviewWindowOptions

	// AdapterOptions customises the in-process bridge. Dispatcher, Internal,
	// CredProvider, Registrations and Mode are filled from the Hestia app.
	AdapterOptions Options

	// ExposeServer starts Hestia's real HTTP interface on an ephemeral
	// loopback port. It defaults to true in local mode. The bound address (and
	// a local API key) is exposed to the webview through the Hestia service
	// Connection binding, so transports that cannot cross a JSON binding
	// (blob bodies, media streams, SSE) use the production HTTP server.
	//
	// It is ignored when Hestia.BuildInterfaces is supplied: that callback owns
	// the interface set.
	ExposeServer *bool

	// shim is the loopback interface built by the default BuildInterfaces.
	// Setup reads it after Hestia boots and gives it to the adapter.
	shim loopbackServer

	// authBridge connects the loopback HTTP server's middleware to the adapter
	// once the adapter exists (interfaces are built before NewForApp).
	authBridge *loopbackAuthBridge
}

// loopbackServer is the subset of the HTTP interface the adapter needs: the
// real address after the listener binds.
type loopbackServer interface {
	BaseURL() string
	AddAllowedOrigin(string)
}

// loopbackAuthBridge lets the loopback interface use the adapter's active
// desktop session without making interface construction depend on adapter
// construction.
type loopbackAuthBridge struct {
	mu         sync.RWMutex
	middleware httpapi.Middleware
}

func (b *loopbackAuthBridge) setAdapter(adapter *Adapter) {
	if b == nil || adapter == nil {
		return
	}
	b.mu.Lock()
	b.middleware = adapter.LoopbackAuthMiddleware()
	b.mu.Unlock()
}

func (b *loopbackAuthBridge) wrap(ctx context.Context, req httpapi.Request, next httpapi.HandlerFunc) (httpapi.Response, error) {
	b.mu.RLock()
	mw := b.middleware
	b.mu.RUnlock()
	if mw == nil {
		return next(ctx, req)
	}
	return mw(ctx, req, next)
}

// applyDefaults fills the desktop-specific defaults without overwriting
// caller choices. It is separate from Setup so the defaults can be tested
// without booting Hestia's process-wide persistence singletons.
func (cfg *SetupConfig) applyDefaults() {
	if cfg.Hestia.Mode == "" {
		if implied := cfg.Hestia.IdentityStyle.ImpliedRunMode(); implied != "" {
			cfg.Hestia.Mode = implied
		} else {
			cfg.Hestia.Mode = runtime.RunModeLocal
		}
	}
	if cfg.Hestia.PersistenceFactory == nil {
		cfg.Hestia.PersistenceFactory = hestiasqlite.Default("")
	}
	if cfg.Hestia.BuildInterfaces != nil {
		return
	}

	expose := cfg.Hestia.Mode.IsLocal()
	if cfg.ExposeServer != nil {
		expose = *cfg.ExposeServer
	}
	extra := cfg.Hestia.Interfaces
	if cfg.authBridge == nil {
		cfg.authBridge = &loopbackAuthBridge{}
	}

	cfg.Hestia.BuildInterfaces = func(app *hestia.Application, conf ...*runtime.Config) []runtime.Interface {
		// Wails serves /api from its asset server for ordinary JSON messages.
		// The loopback server below handles what a binding cannot carry:
		// streamed bodies, file downloads and media elements. Port 0 makes the
		// OS pick an unused port; the adapter publishes the bound URL.
		interfaces := make([]runtime.Interface, 0, len(extra)+1)
		if expose {
			base := &runtime.Config{}
			if len(conf) > 0 && conf[0] != nil {
				base = conf[0]
			}
			httpCfg := httpapi.ConfigFromRuntime(base)
			httpCfg.Host = "127.0.0.1"
			httpCfg.Port = 0
			httpCfg.AllowedOrigins = append(httpCfg.AllowedOrigins, wailsOrigins()...)
			httpCfg.Middleware = append(httpCfg.Middleware, cfg.authBridge.wrap)
			if app != nil {
				iface := app.NewHTTPInterface(httpCfg)
				if shim, ok := iface.(loopbackServer); ok {
					cfg.shim = shim
				}
				interfaces = append(interfaces, iface)
			}
		}
		for _, build := range extra {
			if build == nil {
				continue
			}
			interfaces = append(interfaces, build(app.Dispatcher()))
		}
		return interfaces
	}
}

// wailsOrigins are the origins a Wails webview can send. Linux uses the
// wails:// custom scheme; other backends use an http(s) host. A custom scheme
// can also surface as the opaque "null" origin. The loopback server is bound to
// 127.0.0.1, so this list only widens CORS for the desktop shell itself.
func wailsOrigins() []string {
	return []string{
		"wails://localhost",
		"http://wails.localhost",
		"https://wails.localhost",
		"null",
	}
}

// App is a Hestia application running inside a Wails desktop shell. The
// embedded *application.App exposes Window, Quit and the rest of the Wails
// API; use Hestia and Adapter for direct access to the embedded server.
type App struct {
	*application.App
	Hestia  *hestia.Application
	Adapter *Adapter
}

// Setup boots Hestia in local desktop mode, builds the Wails adapter and
// application, registers the Hestia service/blob route, and optionally creates
// the initial window. Call Run to start module lifecycle hooks and the Wails
// event loop; call Close for early-exit cleanup.
//
// In local mode Hestia's real HTTP interface is bound to an ephemeral loopback
// port so media and streamed bodies can use the production server. The CLI
// interface is omitted. Supply Hestia.BuildInterfaces to own the interface set
// instead.
func Setup(cfg SetupConfig) (*App, error) {
	cfg.applyDefaults()

	app, err := hestia.Setup(cfg.Hestia)
	if err != nil {
		return nil, err
	}

	adapter, err := NewForApp(app, cfg.AdapterOptions)
	if err != nil {
		app.Close()
		return nil, err
	}
	if cfg.authBridge != nil {
		cfg.authBridge.setAdapter(adapter)
	}
	if cfg.shim != nil {
		adapter.SetLoopback(cfg.shim)
	}

	options := cfg.Desktop
	if options.Name == "" {
		options.Name = cfg.Hestia.ProjectName
	}
	if options.Name == "" {
		options.Name = "Hestia"
	}
	if cfg.Assets != nil && options.Assets.Handler == nil {
		options.Assets.Handler = application.AssetFileServerFS(cfg.Assets)
	}
	options.Assets.Middleware = chainMiddleware(
		V3RouteMiddleware(adapter),
		options.Assets.Middleware,
	)

	// Wails does not always return from Run (the process may exit directly),
	// so stop Hestia from the shutdown hook rather than relying on a defer.
	userShutdown := options.OnShutdown
	options.OnShutdown = func() {
		if userShutdown != nil {
			userShutdown()
		}
		_ = app.Shutdown(context.Background())
		app.Close()
	}

	desktop := application.New(options)
	if err := Attach(desktop, adapter); err != nil {
		app.Close()
		return nil, err
	}

	result := &App{App: desktop, Hestia: app, Adapter: adapter}
	if cfg.Window != nil {
		desktop.Window.NewWithOptions(*cfg.Window)
	}
	return result, nil
}

// chainMiddleware wraps the API router in front of any caller-supplied asset
// middleware, so /api requests always reach Hestia.
func chainMiddleware(api, existing application.Middleware) application.Middleware {
	if existing == nil {
		return api
	}
	return application.ChainMiddleware(api, existing)
}

// Run starts Hestia module lifecycle hooks and then the Wails event loop.
// Shutdown is wired through the Wails OnShutdown hook.
func (a *App) Run() error {
	if a == nil || a.App == nil || a.Hestia == nil {
		return common.NewSystemError("INVALID_ARGUMENT", "Run requires an application created by wails.Setup")
	}
	if err := a.Hestia.Start(); err != nil {
		a.Hestia.Close()
		return err
	}
	return a.App.Run()
}

// Close stops Hestia if Run ran, then releases persistence and loggers. It is
// idempotent and safe to call after Run or when Setup succeeded but Run was
// never reached.
func (a *App) Close() {
	if a == nil || a.Hestia == nil {
		return
	}
	_ = a.Hestia.Shutdown(context.Background())
	a.Hestia.Close()
}
