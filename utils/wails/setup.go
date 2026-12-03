package wails

import (
	"context"
	"io/fs"

	"github.com/asaidimu/go-anansi/v8/core/common"
	hestia "github.com/asaidimu/hestia/core"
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
}

// applyDefaults fills the desktop-specific defaults without overwriting
// caller choices. It is separate from Setup so the defaults can be tested
// without booting Hestia's process-wide persistence singletons.
func (cfg *SetupConfig) applyDefaults() {
	if cfg.Hestia.Mode == "" {
		cfg.Hestia.Mode = runtime.RunModeLocal
	}
	if cfg.Hestia.PersistenceFactory == nil {
		cfg.Hestia.PersistenceFactory = hestiasqlite.Default("")
	}
	if cfg.Hestia.BuildInterfaces != nil {
		return
	}
	extra := cfg.Hestia.Interfaces
	cfg.Hestia.BuildInterfaces = func(app *hestia.Application, _ ...*runtime.Config) []runtime.Interface {
		// Wails serves /api from its asset server; binding another port
		// would duplicate the API and start a listener the desktop app
		// does not need. Start() still runs module lifecycle hooks.
		interfaces := make([]runtime.Interface, 0, len(extra))
		for _, build := range extra {
			interfaces = append(interfaces, build(app.Dispatcher()))
		}
		return interfaces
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
// Hestia's default HTTP and CLI interfaces are replaced with none because Wails
// serves the API from its own asset server. Supply Hestia.BuildInterfaces to
// expose a real network interface as well.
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
