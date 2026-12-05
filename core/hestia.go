package hestia

import (
	"context"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/persistence/base"
	"github.com/asaidimu/go-anansi/v8/core/schema/definition"
	"go.uber.org/zap"

	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/interface/cli"
	"github.com/asaidimu/hestia/core/interface/http"
	"github.com/asaidimu/hestia/core/internal/boot"
	"github.com/asaidimu/hestia/core/runtime"
	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
	"github.com/asaidimu/hestia/core/system/updates"
	"github.com/asaidimu/hestia/core/system/users/model"
)

func projectName(projectName string) string {
	if projectName != "" {
		return projectName
	}
	return "hestia"
}

type SystemModule interface {
	DispatcherChain(next abstract.Dispatcher) abstract.Dispatcher
	CredentialsProvider() abstract.CredentialsProvider
	Bootstrapped() bool
	AdminUserID() string
	AdminEmail() string
	LocalUserID() string
	IdentityStyle() runtime.IdentityStyle
	UserModel() *model.SystemUsers
}

type Middleware = http.Middleware
type Module = abstract.Module
type Capability = abstract.Capability
type MessageRegistration = abstract.MessageRegistration
type MessageHandler = abstract.MessageHandler
type Input = abstract.Input
type Verb = abstract.Verb
type Message = abstract.Message
type Result = abstract.Result
type Blob = abstract.Blob
type Page = abstract.Page

const (
	Create Verb = abstract.Create
	Read        = abstract.Read
	Update      = abstract.Update
	Delete      = abstract.Delete
	Query       = abstract.Query
	Stream      = abstract.Stream
)

func MustFromJSON(data []byte) *definition.Schema {
	return dispatch.MustFromJSON(data)
}

type Application struct {
	inner *boot.Application
}

func (a *Application) Persistence() base.Persistence {
	return a.inner.Persistence()
}
func (a *Application) Dispatcher() abstract.Dispatcher { return a.inner.Dispatcher() }
func (a *Application) SystemModule() SystemModule {
	if a.inner.SystemModule() == nil {
		return nil
	}
	return a.inner.SystemModule()
}
func (a *Application) Registrations() []abstract.MessageRegistration { return a.inner.Registrations }
func (a *Application) RegisterModules(m ...Module) error             { return a.inner.RegisterModules(m...) }

// RunMode returns the effective dispatcher-chain mode after env and
// SetupConfig overrides have been applied.
func (a *Application) RunMode() runtime.RunMode { return a.inner.RunMode() }

// IdentityStyle returns the effective host-declared identity usage style after
// env and SetupConfig overrides have been applied.
func (a *Application) IdentityStyle() runtime.IdentityStyle {
	if mod := a.SystemModule(); mod != nil {
		return mod.IdentityStyle()
	}
	return runtime.IdentityStyleRemote
}

func (a *Application) NewHTTPInterface(cfg http.Config) runtime.Interface {
	mod := a.inner.SystemModule()
	chain := mod.DispatcherChain(a.inner.Dispatcher())
	// Append access-log middleware so it runs closest to the handler
	// (after auth), capturing user_id, request_id, and timing.
	allMiddleware := append(cfg.Middleware, http.AccessLog(a.inner.Loggers.File))
	return http.New(http.Options{
		Dispatcher:          chain,
		InternalDispatcher:  a.inner.Dispatcher(),
		CredentialsProvider: mod.CredentialsProvider(),
		Logger:              a.inner.Loggers.File,
		Addr:                cfg.Addr(),
		Registrations:       a.inner.Registrations,
		CookieConfig:        cfg.CookieConfig,
		SessionTTL:          cfg.SessionTTL,
		IdleTTL:             cfg.IdleTTL,
		RefreshTTL:          cfg.RefreshTTL,
		APIPrefix:           cfg.APIPrefix,
		StaticFS:            cfg.StaticFS,
		UserModel:           mod.UserModel(),
		Middleware:          allMiddleware,
		AllowedOrigins:      cfg.AllowedOrigins,
		TrustedProxyHops:    cfg.TrustedProxyHops,
	})
}

func (a *Application) NewCLIInterface(cfg cli.Config) runtime.Interface {
	mod := a.inner.SystemModule()
	chain := mod.DispatcherChain(a.inner.Dispatcher())
	stdin := cfg.Stdin
	if stdin == nil {
		stdin = os.Stdin
	}
	stdout := cfg.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	return cli.New(cli.Options{
		Dispatcher:  chain,
		Logger:      a.inner.Loggers.File,
		AdminUserID: mod.AdminUserID(),
		AdminEmail:  mod.AdminEmail(),
		Version:     cfg.Version,
		Stdin:       stdin,
		Stdout:      stdout,
	})
}
func (a *Application) Start() error {
	if err := a.SeedPolicies(); err != nil {
		return err
	}
	return a.inner.Start()
}
func (a *Application) Shutdown(ctx context.Context) error { return a.inner.Shutdown(ctx) }
func (a *Application) Close()                             { a.inner.Close() }
func (a *Application) SeedPolicies() error {
	if sysMod := a.inner.SystemModule(); sysMod != nil {
		return sysMod.SeedPolicies(context.Background())
	}
	return nil
}

type SetupConfig struct {
	SessionSecret         string
	DataDir               string
	DBPath                string
	LogPath               string
	BlobsDir              string
	ProjectName           string
	Version               string
	SelfUpdate            *runtime.SelfUpdateConfig
	BcryptCost            int
	SessionTTL            time.Duration
	MaxConcurrentSessions int // 0 = unlimited
	IdleTTL               time.Duration
	RefreshTTL            time.Duration
	// Mode selects the dispatcher-chain security posture. Empty means remote.
	// Desktop/embedded apps must opt into runtime.RunModeLocal explicitly.
	Mode runtime.RunMode
	// IdentityStyle declares how this app uses identity. Empty is resolved from
	// Mode: remote -> remote, local -> local_open. An explicit local style
	// implies local mode when Mode is not set.
	IdentityStyle runtime.IdentityStyle
	// LocalUserID overrides the identity used by local mode. Empty uses the
	// seeded admin user.
	LocalUserID       string
	ForceBootstrapped bool
	LogMaxSize        int
	LogMaxAge         int
	LogMaxBackups     int
	AdminEmail        string
	AdminPassword     string
	Mailer            runtime.MailerConfig
	AppURL            string
	StaticFS          fs.FS

	Modules             []Module
	DispatcherChainFunc func(chain abstract.ChainEditor)
	Interfaces          []func(abstract.Dispatcher) runtime.Interface
	BuildInterfaces     func(app *Application, cfg ...*runtime.Config) []runtime.Interface

	OnBootstrapped func()
	OnReset        func()

	// OnRestartRequired interprets runtime.ErrRestartRequired outcomes
	// (bootstrap credential rotation, self-update swap — audit A-15). When
	// nil, the stock interpreter exits cleanly so the supervisor restarts
	// the process with the new state active.
	OnRestartRequired func(error)
	Migrate           func(ctx context.Context, p base.Persistence) error

	PersistenceFactory runtime.PersistenceFactory

	Bootstrap *bool
	Logger    *zap.Logger
}

func (cfg SetupConfig) applyTo(conf *runtime.Config) {
	pn := projectName(cfg.ProjectName)

	if cfg.SessionSecret != "" {
		conf.SessionSecret = cfg.SessionSecret
	}
	if cfg.DataDir != "" {
		conf.DataDir = cfg.DataDir
		if cfg.DBPath == "" {
			conf.DBPath = filepath.Join(cfg.DataDir, pn+".db")
		}
		if cfg.LogPath == "" {
			conf.LogPath = filepath.Join(cfg.DataDir, "server.log")
		}
		if cfg.BlobsDir == "" {
			conf.BlobsDir = filepath.Join(cfg.DataDir, "blobs")
		}
	}
	if cfg.DBPath != "" {
		conf.DBPath = cfg.DBPath
	}
	if cfg.LogPath != "" {
		conf.LogPath = cfg.LogPath
	}
	if cfg.BlobsDir != "" {
		conf.BlobsDir = cfg.BlobsDir
	}
	if cfg.BcryptCost > 0 {
		conf.BcryptCost = cfg.BcryptCost
	}
	if cfg.SessionTTL > 0 {
		conf.SessionTTL = cfg.SessionTTL
	}
	if cfg.MaxConcurrentSessions > 0 {
		conf.MaxConcurrentSessions = cfg.MaxConcurrentSessions
	}
	if cfg.IdleTTL > 0 {
		conf.IdleTTL = cfg.IdleTTL
	}
	if cfg.RefreshTTL > 0 {
		conf.RefreshTTL = cfg.RefreshTTL
	}
	if cfg.LogMaxSize > 0 {
		conf.LogMaxSize = cfg.LogMaxSize
	}
	if cfg.LogMaxAge > 0 {
		conf.LogMaxAge = cfg.LogMaxAge
	}
	if cfg.LogMaxBackups > 0 {
		conf.LogMaxBackups = cfg.LogMaxBackups
	}
	if cfg.AdminEmail != "" {
		conf.AdminEmail = cfg.AdminEmail
	}
	if cfg.AdminPassword != "" {
		conf.AdminPassword = cfg.AdminPassword
	}
	if cfg.Mailer.SMTPHost != "" {
		conf.Mailer = cfg.Mailer
	}
	if cfg.AppURL != "" {
		conf.AppURL = cfg.AppURL
	}
	if cfg.Mode != "" {
		conf.RunMode = cfg.Mode
	}
	if cfg.IdentityStyle != "" {
		conf.IdentityStyle = cfg.IdentityStyle
		// An explicit local style is enough to select local mode; callers that
		// set Mode explicitly still win (and validation catches conflicts).
		if cfg.Mode == "" {
			if implied := cfg.IdentityStyle.ImpliedRunMode(); implied != "" {
				conf.RunMode = implied
			}
		}
	}
	if cfg.PersistenceFactory != nil {
		conf.PersistenceFactory = cfg.PersistenceFactory
	}
	if cfg.Version != "" {
		conf.Version = cfg.Version
	}
	if cfg.SelfUpdate != nil {
		conf.SelfUpdate = cfg.SelfUpdate
	}
	if cfg.StaticFS != nil {
		conf.StaticFS = cfg.StaticFS
	}
}

func Setup(cfg SetupConfig) (*Application, error) {
	// A-7: the project name is passed explicitly to runtime.LoadConfig
	// below (and boot.NewConfig takes it as a parameter) — no imperative
	// package-global mutation.

	pn := projectName(cfg.ProjectName)
	conf, err := runtime.LoadConfig(pn)
	if err != nil {
		return nil, err
	}
	cfg.applyTo(conf)
	if err := runtime.ApplyEnvOverrides(conf); err != nil {
		return nil, err
	}
	if err := conf.RunMode.Validate(); err != nil {
		return nil, err
	}
	conf.IdentityStyle = conf.IdentityStyle.Effective(conf.RunMode)
	if err := conf.IdentityStyle.ValidateForMode(conf.RunMode); err != nil {
		return nil, err
	}

	// Phase 1: wiring — no I/O
	application := boot.New(conf)
	appWrapper := &Application{inner: application}

	// Pre-boot self-update: consume a --perform-update launch (waiting for
	// the old process, swapping the executable) and remove leftover staged
	// binaries. Runs before migrations and before the CLI arg parse.
	if conf.SelfUpdate != nil {
		if err := updates.HandleStartup(conf.SelfUpdate, conf); err != nil {
			application.Close()
			return nil, err
		}
	}

	bootstrap := true
	if cfg.Bootstrap != nil {
		bootstrap = *cfg.Bootstrap
	}
	if !bootstrap {
		return appWrapper, nil
	}

	// Phase 2: boot — persistence, migrations, module hydration
	forceBootstrapped := cfg.ForceBootstrapped || conf.ForceBootstrapped

	restartHook := cfg.OnRestartRequired
	opts := dispatch.SystemOptions{
		OnBootstrapped: func() {
			application.RestartAll(true)
			if cfg.OnBootstrapped != nil {
				cfg.OnBootstrapped()
			}
		},
		OnReset: func() {
			application.Reset(conf, conf.Version)
			if cfg.OnReset != nil {
				cfg.OnReset()
			}
		},
		RunMode:             conf.RunMode,
		IdentityStyle:       conf.IdentityStyle,
		LocalUserID:         cfg.LocalUserID,
		ForceBootstrapped:   forceBootstrapped,
		Logger:              cfg.Logger,
		DispatcherChainFunc: cfg.DispatcherChainFunc,
		OnRestartRequired: func(err error) {
			if restartHook != nil {
				restartHook(err)
				return
			}
			// Stock interpreter (A-15): exit cleanly so the supervisor
			// (systemd/docker/launchd) restarts the process with the new
			// state active.
			if cfg.Logger != nil {
				cfg.Logger.Warn("restart required — exiting so the supervisor restarts the server", zap.Error(err))
			}
			os.Exit(0)
		},
	}

	if err := application.Boot(context.Background(), opts); err != nil {
		application.Close()
		return nil, err
	}

	logger := cfg.Logger
	if logger == nil {
		logger = application.Loggers.File
	}
	logger.Info("Hestia identity posture selected",
		zap.String("mode", conf.RunMode.String()),
		zap.String("identity_style", conf.IdentityStyle.String()))

	if conf.RunMode.IsLocal() {
		mod := application.SystemModule()
		if mod == nil || (cfg.LocalUserID == "" && mod.AdminUserID() == "") {
			application.Close()
			return nil, common.NewSystemError("ERR_INVALID_CONFIG", "local mode requires a local user identity").
				WithMessage("set SetupConfig.LocalUserID or bootstrap an admin user")
		}
	}

	if cfg.Migrate != nil {
		if err := cfg.Migrate(context.Background(), application.Persistence()); err != nil {
			application.Close()
			return nil, fmt.Errorf("user migrations: %w", err)
		}
	}

	for _, m := range cfg.Modules {
		if err := application.RegisterModules(m); err != nil {
			application.Close()
			return nil, fmt.Errorf("register module %s: %w", m.Name(), err)
		}
	}

	if cfg.BuildInterfaces != nil {
		for _, i := range cfg.BuildInterfaces(appWrapper, conf) {
			application.AddInterface(i)
		}
	} else {
		httpCfg := http.ConfigFromRuntime(conf)
		if conf.RunMode.IsLocal() {
			// A local-mode app must never expose an unauthenticated API on the
			// LAN by accident. Custom interfaces are checked below.
			httpCfg.Host = "127.0.0.1"
		}
		application.AddInterface(appWrapper.NewHTTPInterface(httpCfg))
		application.AddInterface(appWrapper.NewCLIInterface(cli.Config{Version: conf.Version}))
		for _, fn := range cfg.Interfaces {
			application.AddInterface(fn(application.Dispatcher()))
		}
	}

	if conf.RunMode.IsLocal() {
		if err := validateLocalInterfaces(application.Interfaces); err != nil {
			application.Close()
			return nil, err
		}
	}

	return appWrapper, nil
}

// bindAddrProvider is implemented by network interfaces that expose their
// listen address. Interfaces without it (CLI, in-process transports) are not
// network surfaces and need no check.
type bindAddrProvider interface {
	BindAddr() string
}

func validateLocalInterfaces(interfaces []runtime.Interface) error {
	for _, iface := range interfaces {
		provider, ok := iface.(bindAddrProvider)
		if !ok {
			continue
		}
		addr := provider.BindAddr()
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			return common.NewSystemError("ERR_INVALID_CONFIG", "invalid interface bind address in local mode").
				WithMessagef("interface address %q: %v", addr, err)
		}
		if host == "" {
			return common.NewSystemError("ERR_INVALID_CONFIG", "local mode cannot bind to all interfaces").
				WithMessage("configure a loopback address such as 127.0.0.1")
		}
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return common.NewSystemError("ERR_INVALID_CONFIG", "local mode interfaces must bind to loopback").
				WithMessagef("address %q is not loopback", addr)
		}
	}
	return nil
}
