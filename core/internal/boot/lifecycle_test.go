package boot

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/asaidimu/go-anansi/v8/core/persistence/base"

	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/runtime"
)

type fakeModule struct {
	name     string
	deps     []string
	startErr error
	starts   atomic.Int32
	stops    atomic.Int32
}

func (m *fakeModule) Name() string { return m.name }

func (m *fakeModule) Migrate(context.Context, base.Persistence) error { return nil }

func (m *fakeModule) Setup(context.Context, abstract.Container) error { return nil }

func (m *fakeModule) Capabilities(abstract.Container) ([]abstract.Capability, error) {
	return nil, nil
}

func (m *fakeModule) Dependencies() []string { return m.deps }

func (m *fakeModule) Start(context.Context) error {
	m.starts.Add(1)
	return m.startErr
}

func (m *fakeModule) Stop(context.Context) error {
	m.stops.Add(1)
	return nil
}

func (m *fakeModule) Health(context.Context) any { return nil }

func newLifecycleApp(t *testing.T, modules ...abstract.Module) *Application {
	t.Helper()
	cfg := &runtime.Config{
		LogPath:       filepath.Join(t.TempDir(), "hestia-lifecycle.log"),
		LogMaxSize:    100,
		LogMaxAge:     1,
		LogMaxBackups: 1,
	}
	return &Application{
		Modules: modules,
		Loggers: NewLoggers(cfg),
	}
}

func TestTopoSortRejectsMissingDependency(t *testing.T) {
	_, err := topoSort([]abstract.Module{
		&fakeModule{name: "a"},
		&fakeModule{name: "b", deps: []string{"ghost"}},
	})
	if err == nil {
		t.Fatal("expected an error for a missing dependency")
	}
	if !strings.Contains(err.Error(), "ghost") {
		t.Fatalf("error should name the missing dependency, got: %v", err)
	}
}

func TestTopoSortOrdersDependencies(t *testing.T) {
	a := &fakeModule{name: "a"}
	b := &fakeModule{name: "b", deps: []string{"a"}}
	c := &fakeModule{name: "c", deps: []string{"b"}}

	sorted, err := topoSort([]abstract.Module{c, a, b})
	if err != nil {
		t.Fatalf("topoSort: %v", err)
	}
	if len(sorted) != 3 {
		t.Fatalf("got %d modules, want 3", len(sorted))
	}
	want := []string{"a", "b", "c"}
	for i, m := range sorted {
		if m.Name() != want[i] {
			t.Fatalf("position %d = %q, want %q", i, m.Name(), want[i])
		}
	}
}

func TestStartPropagatesModuleErrors(t *testing.T) {
	ok := &fakeModule{name: "ok"}
	bad := &fakeModule{name: "bad", startErr: context.Canceled}
	app := newLifecycleApp(t, ok, bad)
	defer app.Close()

	err := app.Start()
	if err == nil {
		t.Fatal("expected Start to return the module failure")
	}
	if !strings.Contains(err.Error(), "bad") {
		t.Fatalf("error should name the failing module, got: %v", err)
	}
	if ok.starts.Load() != 1 || bad.starts.Load() != 1 {
		t.Fatalf("expected both modules to start, got ok=%d bad=%d", ok.starts.Load(), bad.starts.Load())
	}
}

func TestCloseRunsShutdownAfterStart(t *testing.T) {
	m := &fakeModule{name: "m"}
	app := newLifecycleApp(t, m)

	if err := app.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	app.Close()

	if m.stops.Load() != 1 {
		t.Fatalf("Close should stop the module once, got %d", m.stops.Load())
	}
}

func TestCloseIsIdempotent(t *testing.T) {
	m := &fakeModule{name: "m"}
	app := newLifecycleApp(t, m)

	if err := app.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	app.Close()
	app.Close()

	if m.stops.Load() != 1 {
		t.Fatalf("Close called twice should stop the module once, got %d", m.stops.Load())
	}
}

func TestCloseBeforeStartDoesNotStop(t *testing.T) {
	m := &fakeModule{name: "m"}
	app := newLifecycleApp(t, m)

	app.Close()

	if m.stops.Load() != 0 {
		t.Fatalf("Close before Start should not stop modules, got %d", m.stops.Load())
	}
}

func TestCloseAfterShutdownStopsOnce(t *testing.T) {
	m := &fakeModule{name: "m"}
	app := newLifecycleApp(t, m)

	if err := app.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := app.Shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	app.Close()

	if m.stops.Load() != 1 {
		t.Fatalf("Shutdown followed by Close should stop the module once, got %d", m.stops.Load())
	}
}

type recordingModule struct {
	fakeModule
	events     *[]string
	migrateErr error
}

func (m *recordingModule) Migrate(context.Context, base.Persistence) error {
	*m.events = append(*m.events, "migrate:"+m.name)
	return m.migrateErr
}

func (m *recordingModule) Setup(context.Context, abstract.Container) error {
	*m.events = append(*m.events, "setup:"+m.name)
	return nil
}

func TestRegisterModulesMigratesAllBeforeSetup(t *testing.T) {
	app := newLifecycleApp(t)
	app.Disp = runtime.NewLocalDispatcherWithLogger(app.Loggers.File)
	defer app.Close()

	var events []string
	a := &recordingModule{fakeModule: fakeModule{name: "a"}, events: &events}
	b := &recordingModule{fakeModule: fakeModule{name: "b", deps: []string{"a"}}, events: &events}

	if err := app.RegisterModules(b, a); err != nil {
		t.Fatalf("RegisterModules: %v", err)
	}
	want := []string{"migrate:a", "migrate:b", "setup:a", "setup:b"}
	if strings.Join(events, ",") != strings.Join(want, ",") {
		t.Fatalf("events = %v, want %v", events, want)
	}
}

func TestRegisterModulesNamesMigratingModule(t *testing.T) {
	app := newLifecycleApp(t)
	app.Disp = runtime.NewLocalDispatcherWithLogger(app.Loggers.File)
	defer app.Close()

	var events []string
	bad := &recordingModule{
		fakeModule: fakeModule{name: "bad"},
		events:     &events,
		migrateErr: context.DeadlineExceeded,
	}
	err := app.RegisterModules(bad)
	if err == nil {
		t.Fatal("expected migrate failure")
	}
	if !strings.Contains(err.Error(), "bad") || !strings.Contains(err.Error(), "migrate") {
		t.Fatalf("error should name the failing module and phase: %v", err)
	}
	for _, e := range events {
		if strings.HasPrefix(e, "setup:") {
			t.Fatalf("Setup ran after a migration failure: %v", events)
		}
	}
}

type batchService struct{ name string }

type providerModule struct {
	fakeModule
}

// Setup registers a provider, which is what every real module does. A later
// RegisterModules batch must be able to do this even though the previous batch
// already sealed the shared container.
func (m *providerModule) Setup(ctx context.Context, rt abstract.Container) error {
	return abstract.RegisterInstance[*batchService](rt, &batchService{name: m.name})
}

func (m *providerModule) Capabilities(rt abstract.Container) ([]abstract.Capability, error) {
	svc, err := abstract.Resolve[*batchService](rt)
	if err != nil {
		return nil, err
	}
	if svc == nil || svc.name != m.name {
		return nil, fmt.Errorf("resolved %v, want service for %q", svc, m.name)
	}
	return nil, nil
}

func TestRegisterModulesLaterBatchCanRegisterProviders(t *testing.T) {
	app := newLifecycleApp(t)
	app.Disp = runtime.NewLocalDispatcherWithLogger(app.Loggers.File)
	defer app.Close()

	if err := app.RegisterModules(&fakeModule{name: "first"}); err != nil {
		t.Fatalf("first batch: %v", err)
	}
	if err := app.RegisterModules(&providerModule{fakeModule: fakeModule{name: "second"}}); err != nil {
		t.Fatalf("second batch should be able to register a provider in Setup: %v", err)
	}
}
