package di

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type concurrentDep struct{}

type concurrentSvc struct{ dep concurrentDep }

// TestConcurrentTransientResolutionDoesNotReportCycle guards against sharing
// the dependency-cycle tracking across goroutines. Concurrent resolutions of
// the same transient provider used to see each other's in-flight type and fail
// with a bogus "dependency cycle detected" error.
func TestConcurrentTransientResolutionDoesNotReportCycle(t *testing.T) {
	const workers = 8

	var armed atomic.Bool
	var ready sync.WaitGroup
	gate := make(chan struct{})
	ready.Add(workers)

	c := New()
	if err := c.Register(func(*Container) (concurrentDep, error) {
		return concurrentDep{}, nil
	}, WithLifetime(Transient)); err != nil {
		t.Fatal(err)
	}
	if err := c.Register(func(c *Container) (concurrentSvc, error) {
		if armed.Load() {
			ready.Done()
			<-gate
		}
		d, err := c.Resolve[concurrentDep]()
		if err != nil {
			return concurrentSvc{}, err
		}
		return concurrentSvc{dep: d}, nil
	}, WithLifetime(Transient)); err != nil {
		t.Fatal(err)
	}

	if err := c.Build(); err != nil {
		t.Fatalf("build: %v", err)
	}
	armed.Store(true)

	// Release the workers once all of them are inside the constructor, or
	// after a timeout so a regression fails instead of hanging the suite.
	released := make(chan struct{})
	go func() {
		done := make(chan struct{})
		go func() {
			ready.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		close(gate)
		close(released)
	}()

	errs := make([]error, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := range workers {
		go func(i int) {
			defer wg.Done()
			_, errs[i] = c.Resolve[concurrentSvc]()
		}(i)
	}
	wg.Wait()
	<-released

	for i, err := range errs {
		if err != nil {
			t.Errorf("worker %d: %v", i, err)
		}
	}
}

type cycleA struct{}

type cycleB struct{}

// TestBuildDetectsCycle verifies that graph validation still catches cycles
// even though runtime resolution no longer tracks in-flight types.
func TestBuildDetectsCycle(t *testing.T) {
	c := New()
	if err := c.Register(func(c *Container) (cycleA, error) {
		_, err := c.Resolve[cycleB]()
		return cycleA{}, err
	}); err != nil {
		t.Fatal(err)
	}
	if err := c.Register(func(c *Container) (cycleB, error) {
		_, err := c.Resolve[cycleA]()
		return cycleB{}, err
	}); err != nil {
		t.Fatal(err)
	}

	if err := c.Build(); err == nil {
		t.Fatal("expected a dependency cycle error")
	}
}

type reopenDep struct{}

type reopenSvc struct{ dep *reopenDep }

type reopenOther struct{}

// TestReopenAllowsRegisteringAfterBuild covers the batch-module flow: Boot
// registers the system module and seals the container, then a later
// RegisterModules call must still be able to register providers during each
// module's Setup. Reopen must keep already-built singleton instances intact.
func TestReopenAllowsRegisteringAfterBuild(t *testing.T) {
	c := New()
	if err := c.Register(func(*Container) (*reopenDep, error) {
		return &reopenDep{}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := c.Build(); err != nil {
		t.Fatalf("build: %v", err)
	}

	dep, err := c.Resolve[*reopenDep]()
	if err != nil {
		t.Fatalf("resolve dep: %v", err)
	}

	if err := c.Register(func(*Container) (*reopenSvc, error) {
		return &reopenSvc{}, nil
	}); err == nil {
		t.Fatal("register after Build should fail while sealed")
	}

	if err := c.Reopen(); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if err := c.Register(func(c *Container) (*reopenSvc, error) {
		got, err := c.Resolve[*reopenDep]()
		if err != nil {
			return nil, err
		}
		if got != dep {
			t.Fatal("Reopen must preserve the cached singleton instance")
		}
		return &reopenSvc{dep: got}, nil
	}); err != nil {
		t.Fatalf("register after reopen: %v", err)
	}
	if err := c.Rebuild(); err != nil {
		t.Fatalf("rebuild: %v", err)
	}

	svc, err := c.Resolve[*reopenSvc]()
	if err != nil {
		t.Fatalf("resolve svc: %v", err)
	}
	if svc.dep != dep {
		t.Fatal("service should hold the same singleton dependency")
	}

	if err := c.Reopen(); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	_ = c.Build()
	if err := c.Register(func(*Container) (*reopenOther, error) {
		return nil, nil
	}); err == nil {
		t.Fatal("register after the rebuilt container should fail while sealed")
	}
}
