package boot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/persistence/base"
	"go.uber.org/zap"

	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/interface/cli"
	httpapi "github.com/asaidimu/hestia/core/interface/http"
	"github.com/asaidimu/hestia/core/internal/migrations"
	"github.com/asaidimu/hestia/core/runtime"
	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
	"github.com/asaidimu/hestia/core/runtime/logsink"
	"github.com/asaidimu/hestia/core/system"
)

func validateMessageName(name string) error {
	parts := strings.Split(name, ":")
	if len(parts) != 4 {
		return fmt.Errorf("message name %q has %d segments, want 4 (module:feature:scope:action)", name, len(parts))
	}
	return nil
}

type Application struct {
	Config             *runtime.Config
	Loggers            *Loggers
	PersistenceManager *PersistenceManager
	Disp               *runtime.LocalDispatcher
	Interfaces         []runtime.Interface
	Registrations      []abstract.MessageRegistration
	Modules            []abstract.Module
	systemMod          *system.SystemModule
	rt                 *runtime.Runtime

	// lifecycleMu guards the started/stopped/closed flags so that Shutdown
	// and Close are safe to call from more than one goroutine and are
	// idempotent (Close after an explicit Shutdown must not stop modules
	// twice).
	lifecycleMu sync.Mutex
	started     bool
	stopped     bool
	closed      bool
}

func (a *Application) SystemModule() *system.SystemModule { return a.systemMod }

func (a *Application) SetSystemModule(m *system.SystemModule) { a.systemMod = m }

// RunMode returns the effective dispatcher-chain mode after env and
// SetupConfig overrides have been applied.
func (a *Application) RunMode() runtime.RunMode {
	if a.Config == nil {
		return runtime.RunModeRemote
	}
	return a.Config.RunMode
}

// printFirstRunKey surfaces the ephemeral API key on the console whenever the
// system starts without having been bootstrapped. The key is generated fresh
// on every boot and grants admin access, so it must be printed each time it is
// active — and never once the system is bootstrapped.
func (a *Application) printFirstRunKey() {
	mod := a.SystemModule()
	if mod == nil || mod.Bootstrapped() || mod.EphemeralKey() == "" {
		return
	}
	u := a.Loggers.Stdout
	u.Println()
	u.Println("System is not bootstrapped. Bootstrap it via the server using this API key:")
	u.Println()
	u.Printf("  X-API-Key: %s\n", mod.EphemeralKey())
	u.Printf("  Authorization: Bearer %s\n", mod.EphemeralKey())
	if a.Config.AdminEmail == "" && mod.AdminEmail() != "" {
		u.Printf("  Admin email (auto-generated): %s\n", mod.AdminEmail())
	}
	u.Println()
	u.Println("Use the key to set a bootstrap admin password (system:auth:bootstrap:password:set)")
	u.Println("and mark the system bootstrapped (system:core:bootstrap:mark).")
	u.Println()
}

// Runtime returns the shared application runtime container, seeding it with
// the base providers (persistence, logger, dispatcher) on first use so that
// modules can resolve them during Setup.
func (a *Application) Runtime() *runtime.Runtime {
	if a.rt == nil {
		// @note #b3muvk todo : Add lifecyle methods to the runtime
		// so that downstream users such as the auth module can
		// influence runtime
		// @see #ra2yqz
		// @see #8uuufn
		// @priority medium
		rt := runtime.NewRuntime()
		if a.PersistenceManager != nil {
			_ = rt.RegisterInstance[base.Persistence](a.PersistenceManager.Persistence())
		}
		_ = rt.RegisterInstance[*zap.Logger](a.Loggers.File)
		_ = rt.RegisterInstance[*logsink.RingBuffer](a.Loggers.Ring)
		_ = rt.RegisterInstance[*runtime.LocalDispatcher](a.Disp)
		_ = rt.RegisterInstance[*runtime.Config](a.Config)
		a.rt = rt
	}
	return a.rt
}

// runtime is the unexported alias used by RegisterModules.
func (a *Application) runtime() *runtime.Runtime { return a.Runtime() }

func New(cfg *runtime.Config) *Application {
	loggers := NewLoggers(cfg)
	loggers.Stdout.Banner()

	return &Application{
		Config:  cfg,
		Loggers: loggers,
		Disp:    runtime.NewLocalDispatcherWithLogger(loggers.File),
	}
}

func (a *Application) Boot(ctx context.Context, opts dispatch.SystemOptions) error {
	if opts.Logger == nil {
		opts.Logger = a.Loggers.File
	}

	pm, err := NewPersistenceManager(a.Config, a.Loggers.File)
	if err != nil {
		return fmt.Errorf("persistence manager: %w", err)
	}
	a.PersistenceManager = pm

	if err := migrations.Apply(ctx, a.Persistence()); err != nil {
		return fmt.Errorf("migrations: %w", err)
	}

	mod := system.New(a.Config, a.Dispatcher(), opts)
	if err := a.RegisterModules(mod); err != nil {
		return err
	}
	a.SetSystemModule(mod)
	a.printFirstRunKey()
	return nil
}

// Create is kept for backwards compatibility. Prefer New + Boot.
func Create(cfg *runtime.Config) *Application {
	app := New(cfg)
	if err := app.Boot(context.Background(), dispatch.SystemOptions{Logger: app.Loggers.File}); err != nil {
		app.Loggers.File.Fatal("Failed to boot application", zap.Error(err))
	}
	return app
}

func (a *Application) Persistence() base.Persistence {
	if a.PersistenceManager == nil {
		return nil
	}
	return a.PersistenceManager.Persistence()
}

func (a *Application) Dispatcher() *runtime.LocalDispatcher {
	return a.Disp
}

func (a *Application) RegisterModules(modules ...abstract.Module) error {
	ctx := context.Background()

	// Handler-registration failures are collected and fail the boot: the
	// entire security model keys off operation names (policies/bindings/
	// audit), so a silently dropped registration means a feature is absent
	// or its policy binding dangles. Warn-and-continue shipped exactly that
	// class of silent breakage. Message-name grammar violations remain
	// warnings: several shipped names predate the 4-segment grammar, and
	// renaming them is a breaking client API change (tracked separately).
	var registrationErrs []string

	// Topological sort by Dependencies using Kahn's algorithm
	sorted, err := topoSort(modules)
	if err != nil {
		return fmt.Errorf("module dependency sort: %w", err)
	}
	a.Modules = append(a.Modules, sorted...)

	// Phase 1: every module registers its service providers into the shared
	// runtime container. The container is seeded with base providers first, so
	// modules can resolve persistence/logger/dispatcher via abstract helpers.
	// Reopen first: a later batch (e.g. user modules after Boot registered the
	// system module) arrives with the container sealed by the previous batch,
	// but every module's Setup must still be able to register providers.
	rt := a.runtime()
	if err := rt.Reopen(); err != nil {
		return fmt.Errorf("runtime reopen: %w", err)
	}
	for _, mod := range sorted {
		if err := mod.Setup(ctx, rt); err != nil {
			return fmt.Errorf("module %s setup: %w", mod.Name(), err)
		}
	}

	// Phase 2: seal the container once after all modules have registered.
	if err := rt.Rebuild(); err != nil {
		return fmt.Errorf("runtime rebuild: %w", err)
	}

	// Phase 3: collect and validate message registrations from each module.
	for _, mod := range sorted {
		caps, err := mod.Capabilities(rt)
		if err != nil {
			return fmt.Errorf("module %s capabilities: %w", mod.Name(), err)
		}
		for _, cap := range caps {
			for _, mr := range cap.Messages {
				if err := validateMessageName(mr.Name); err != nil {
					a.Loggers.File.Warn("Message name grammar violation", zap.String("module", mod.Name()), zap.String("name", mr.Name), zap.Error(err))
				}

				if err := a.Disp.RegisterHandler(mr.Name, mr.Handler, abstract.HandlerInfo{
					Name:          mr.Name,
					Description:   mr.Description,
					Enabled:       mr.Enabled,
					BootstrapSafe: mr.BootstrapSafe,
				}); err != nil {
					registrationErrs = append(registrationErrs, fmt.Sprintf("module %s: register handler %q: %v", mod.Name(), mr.Name, err))
				}

				if mr.Input.Schema != nil {
					if issues, ok := dispatch.ValidateInputSchema(mr.Input.Schema); !ok && len(issues) > 0 {
						return fmt.Errorf("module %s message %q input schema validation failed: %w", mod.Name(), mr.Name, common.NewSystemError("invalid input schema").WithIssues(issues))
					}
				}

				a.Registrations = append(a.Registrations, mr)
			}
		}
	}

	if len(registrationErrs) > 0 {
		return fmt.Errorf("module registration errors:\n\t%s", strings.Join(registrationErrs, "\n\t"))
	}

	return nil
}

// topoSort returns modules sorted by Dependencies using Kahn's algorithm.
// Returns an error if a cycle or missing dependency is detected.
func topoSort(modules []abstract.Module) ([]abstract.Module, error) {
	byName := make(map[string]abstract.Module, len(modules))
	inDegree := make(map[string]int, len(modules))
	deps := make(map[string][]string, len(modules))

	for _, m := range modules {
		byName[m.Name()] = m
		inDegree[m.Name()] = 0
	}

	for _, m := range modules {
		for _, dep := range m.Dependencies() {
			deps[dep] = append(deps[dep], m.Name())
		}
	}

	for _, m := range modules {
		for _, dep := range m.Dependencies() {
			if _, ok := byName[dep]; !ok {
				return nil, fmt.Errorf("module %q depends on unknown module %q", m.Name(), dep)
			}
			inDegree[m.Name()]++
		}
	}

	var queue []string
	for _, m := range modules {
		if inDegree[m.Name()] == 0 {
			queue = append(queue, m.Name())
		}
	}

	var sorted []abstract.Module
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		if m, ok := byName[name]; ok {
			sorted = append(sorted, m)
		}
		for _, dependent := range deps[name] {
			inDegree[dependent]--
			if inDegree[dependent] == 0 {
				queue = append(queue, dependent)
			}
		}
	}

	if len(sorted) != len(modules) {
		unresolved := make([]string, 0)
		for _, m := range modules {
			found := false
			for _, s := range sorted {
				if s.Name() == m.Name() {
					found = true
					break
				}
			}
			if !found {
				unresolved = append(unresolved, m.Name())
			}
		}
		return nil, fmt.Errorf("circular or missing dependency detected for modules: %v", unresolved)
	}

	return sorted, nil
}

func (a *Application) AddInterface(o runtime.Interface) {
	a.Interfaces = append(a.Interfaces, o)
}

func (a *Application) Start() error {
	ctx := context.Background()
	var startErrs []error
	for _, m := range a.Modules {
		if err := m.Start(ctx); err != nil {
			a.Loggers.File.Error("module start failed", zap.String("module", m.Name()), zap.Error(err))
			startErrs = append(startErrs, fmt.Errorf("module %s start: %w", m.Name(), err))
		}
	}

	bootstrapped := false
	if a.systemMod != nil {
		bootstrapped = a.systemMod.Bootstrapped()
	}
	for _, i := range a.Interfaces {
		i.Start(bootstrapped)
	}

	a.lifecycleMu.Lock()
	a.started = true
	a.lifecycleMu.Unlock()

	// Interfaces still start so a partially available process can be probed,
	// but callers must be able to see which modules failed.
	return errors.Join(startErrs...)
}

func (a *Application) RestartAll(bootstrapped bool) {
	for _, o := range a.Interfaces {
		o.Restart(bootstrapped)
	}
}

// Shutdown stops modules in reverse dependency order and shuts down the
// interfaces. It is idempotent and a no-op when Start was never called, so
// callers can safely follow it with Close.
func (a *Application) Shutdown(ctx context.Context) error {
	a.lifecycleMu.Lock()
	if a.stopped || !a.started {
		a.stopped = true
		a.lifecycleMu.Unlock()
		return nil
	}
	a.stopped = true
	a.lifecycleMu.Unlock()

	var errs []error

	// Stop modules in reverse dependency order
	for i := len(a.Modules) - 1; i >= 0; i-- {
		if err := a.Modules[i].Stop(ctx); err != nil {
			a.Loggers.File.Error("module stop failed", zap.String("module", a.Modules[i].Name()), zap.Error(err))
			errs = append(errs, fmt.Errorf("module %s stop: %w", a.Modules[i].Name(), err))
		}
	}

	for _, o := range a.Interfaces {
		if err := o.Shutdown(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Close performs the graceful shutdown sequence and then releases persistence
// and logging. It is safe to call after an explicit Shutdown (the shutdown
// step is idempotent) and safe to call more than once.
func (a *Application) Close() {
	a.lifecycleMu.Lock()
	if a.closed {
		a.lifecycleMu.Unlock()
		return
	}
	a.closed = true
	a.lifecycleMu.Unlock()

	// The documented lifecycle is `defer app.Close()` after Start(), so Close
	// must stop modules and interfaces before tearing down the resources they
	// depend on.
	_ = a.Shutdown(context.Background())

	_ = a.Loggers.File.Sync()
	if a.PersistenceManager != nil {
		_ = a.PersistenceManager.Close()
	}
	_ = a.Loggers.Close()
}

func (a *Application) Reset(cfg *runtime.Config, version string) {
	// Reset tears the process down and brings it back up in place, so the
	// lifecycle flags must allow a later Close to shut the new instances down.
	a.lifecycleMu.Lock()
	a.stopped = false
	a.closed = false
	a.lifecycleMu.Unlock()

	_ = a.Loggers.File.Sync()
	if a.PersistenceManager != nil {
		_ = a.PersistenceManager.Close()
	}
	_ = a.Loggers.Close()

	if err := os.RemoveAll(a.Config.DataDir); err != nil {
		a.Loggers.File.Error("Reset: failed to remove data dir", zap.Error(err))
		return
	}
	if err := os.MkdirAll(a.Config.DataDir, 0700); err != nil {
		a.Loggers.File.Error("Reset: failed to create data dir", zap.Error(err))
		return
	}

	newApp := New(cfg)
	a.Config = newApp.Config
	a.Loggers = newApp.Loggers
	a.Disp = newApp.Disp

	pm, err := NewPersistenceManager(cfg, a.Loggers.File)
	if err != nil {
		a.Loggers.File.Error("Failed to setup persistence manager on reset", zap.Error(err))
		return
	}
	a.PersistenceManager = pm

	if err := migrations.Apply(context.Background(), a.PersistenceManager.Persistence()); err != nil {
		a.Loggers.File.Error("Failed to apply migrations on reset", zap.Error(err))
		return
	}

	mod := system.New(cfg, a.Dispatcher(), dispatch.SystemOptions{
		Logger:            a.Loggers.File,
		RunMode:           cfg.RunMode,
		AdminEmail:        cfg.AdminEmail,
		AdminPassword:     cfg.AdminPassword,
		ForceBootstrapped: cfg.ForceBootstrapped,
		OnBootstrapped: func() {
			a.RestartAll(true)
		},
	})
	a.RegisterModules(mod)
	a.SetSystemModule(mod)
	a.printFirstRunKey()

	rpcIface, cliIface := BuildInterfaces(a, version, httpapi.ConfigFromRuntime(cfg), cli.Config{})
	a.Interfaces = nil
	a.AddInterface(rpcIface)
	a.AddInterface(cliIface)

	a.Loggers.File.Info("Reset: restarting…")
	a.RestartAll(mod.Bootstrapped())
}
