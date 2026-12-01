package runtime

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/asaidimu/hestia/core/abstract"
)

// stubLink records its name when Send passes through it.
type stubLink struct {
	name string
}

func (l *stubLink) Wrap(next abstract.Dispatcher) abstract.Dispatcher { return next }

type validateNoopDispatcher struct{}

func (validateNoopDispatcher) Send(ctx context.Context, msg abstract.Message, onComplete abstract.CompletionFunc) error {
	return nil
}

func canonicalTestChain() *DispatcherChain {
	return NewDispatcherChain(
		LinkEntry{Name: "sanitization", Link: &stubLink{name: "sanitization"}},
		LinkEntry{Name: "bootstrap", Link: &stubLink{name: "bootstrap"}},
		LinkEntry{Name: "secure", Link: &stubLink{name: "secure"}},
		LinkEntry{Name: "ratelimit", Link: &stubLink{name: "ratelimit"}},
		LinkEntry{Name: "throttle", Link: &stubLink{name: "throttle"}},
		LinkEntry{Name: "tenant", Link: &stubLink{name: "tenant"}},
		LinkEntry{Name: "blob", Link: &stubLink{name: "blob"}},
		LinkEntry{Name: "audit", Link: &stubLink{name: "audit"}},
	)
}

func localTestChain() *DispatcherChain {
	return NewDispatcherChain(
		LinkEntry{Name: "sanitization", Link: &stubLink{name: "sanitization"}},
		LinkEntry{Name: "bootstrap", Link: &stubLink{name: "bootstrap"}},
		LinkEntry{Name: "localIdentity", Link: &stubLink{name: "localIdentity"}},
		LinkEntry{Name: "tenant", Link: &stubLink{name: "tenant"}},
		LinkEntry{Name: "blob", Link: &stubLink{name: "blob"}},
		LinkEntry{Name: "audit", Link: &stubLink{name: "audit"}},
	)
}

func TestCanonicalChainValidates(t *testing.T) {
	if err := canonicalTestChain().Validate(); err != nil {
		t.Fatalf("canonical chain must validate, got: %v", err)
	}
}

func TestLocalChainValidates(t *testing.T) {
	if err := localTestChain().ValidateForMode(RunModeLocal); err != nil {
		t.Fatalf("local canonical chain must validate, got: %v", err)
	}
}

func TestLocalChainOmitsServerOnlyLinks(t *testing.T) {
	c := localTestChain()
	for _, name := range []string{"secure", "ratelimit", "throttle"} {
		if c.has(name) {
			t.Fatalf("local chain must not contain %q", name)
		}
	}
	if !c.has("localIdentity") {
		t.Fatal("local chain must contain localIdentity")
	}
}

func TestRemoteChainOrderAndLocalChainOrderDiffer(t *testing.T) {
	remote := CanonicalChainOrder(RunModeRemote)
	local := CanonicalChainOrder(RunModeLocal)
	if slices.Equal(remote, local) {
		t.Fatal("remote and local canonical orders must differ")
	}
	if !slices.Contains(local, "localIdentity") {
		t.Fatal("local canonical order must include localIdentity")
	}
	for _, name := range []string{"secure", "ratelimit", "throttle"} {
		if slices.Contains(local, name) {
			t.Fatalf("local canonical order must not include %q", name)
		}
	}
}

func TestLocalValidateRejectsRemovedIdentity(t *testing.T) {
	c := localTestChain()
	c.Remove("localIdentity")
	err := c.ValidateForMode(RunModeLocal)
	if err == nil || !strings.Contains(err.Error(), "localIdentity") {
		t.Fatalf("removing localIdentity must fail local validation, got: %v", err)
	}
}

func TestRemoteValidateRejectsLocalChain(t *testing.T) {
	if err := localTestChain().ValidateForMode(RunModeRemote); err == nil {
		t.Fatal("remote validation must reject a chain missing secure/ratelimit/throttle")
	}
}

func TestValidateRejectsRemovedSecurityLink(t *testing.T) {
	c := canonicalTestChain()
	c.Remove("secure")
	err := c.Validate()
	if err == nil {
		t.Fatal("removing the secure link must fail validation")
	}
	if !strings.Contains(err.Error(), "secure") {
		t.Fatalf("error should name the missing link, got: %v", err)
	}
}

func TestValidateRejectsReorderedSecurityLinks(t *testing.T) {
	// secure behind ratelimit: rejected requests would still have consumed
	// rate-limit tokens — the exact regression A-2 guards against.
	c := NewDispatcherChain(
		LinkEntry{Name: "sanitization", Link: &stubLink{}},
		LinkEntry{Name: "bootstrap", Link: &stubLink{}},
		LinkEntry{Name: "ratelimit", Link: &stubLink{}},
		LinkEntry{Name: "secure", Link: &stubLink{}},
		LinkEntry{Name: "throttle", Link: &stubLink{}},
		LinkEntry{Name: "tenant", Link: &stubLink{}},
		LinkEntry{Name: "blob", Link: &stubLink{}},
		LinkEntry{Name: "audit", Link: &stubLink{}},
	)
	err := c.Validate()
	if err == nil {
		t.Fatal("reordering secure behind ratelimit must fail validation")
	}
}

func TestValidateRejectsDuplicateNames(t *testing.T) {
	c := canonicalTestChain()
	c.InsertAfter("audit", "extra", &stubLink{})
	// simulate a duplicate by inserting a canonical name again
	c.InsertAfter("extra", "audit", &stubLink{})
	if err := c.Validate(); err == nil {
		t.Fatal("duplicate canonical names must fail validation")
	}
}

func TestValidateAcceptsNewLinksAnywhere(t *testing.T) {
	c := canonicalTestChain()
	c.InsertBefore("audit", "idempotency", &stubLink{})
	c.InsertAfter("ratelimit", "circuitbreaker", &stubLink{})
	if err := c.Validate(); err != nil {
		t.Fatalf("new links at declared positions must validate, got: %v", err)
	}
}

func TestGuardedEditorRefusesRemovalOfCanonicalLinks(t *testing.T) {
	c := canonicalTestChain()
	g := NewGuardedChainEditor(c)
	g.Remove("secure")
	if len(g.Violations()) == 0 {
		t.Fatal("Remove(secure) must record a violation")
	}
	if !c.has("secure") {
		t.Fatal("guarded Remove must not mutate the chain")
	}
	if err := c.Validate(); err != nil {
		t.Fatalf("chain must still validate after refused removal: %v", err)
	}
}

func TestGuardedEditorRefusesCanonicalNameCollisions(t *testing.T) {
	c := canonicalTestChain()
	g := NewGuardedChainEditor(c)
	g.InsertBefore("audit", "secure", &stubLink{})
	if len(g.Violations()) == 0 {
		t.Fatal("inserting a link named 'secure' must record a violation")
	}
}

func TestGuardedEditorAllowsNewLinks(t *testing.T) {
	c := canonicalTestChain()
	g := NewGuardedChainEditor(c)
	g.InsertBefore("audit", "idempotency", &stubLink{})
	if len(g.Violations()) != 0 {
		t.Fatalf("new links must be allowed, violations: %v", g.Violations())
	}
	// the guarded editor edits the wrapped chain in place
	if !c.has("idempotency") {
		t.Fatal("inserted link missing from chain")
	}
}

func TestGuardedEditorLocalRefusesIdentityRemoval(t *testing.T) {
	c := localTestChain()
	g := NewGuardedChainEditorForMode(c, RunModeLocal)
	g.Remove("localIdentity")
	if len(g.Violations()) == 0 {
		t.Fatal("local Remove(localIdentity) must record a violation")
	}
	if !c.has("localIdentity") {
		t.Fatal("guarded Remove must not mutate the local chain")
	}
	if err := c.ValidateForMode(RunModeLocal); err != nil {
		t.Fatalf("local chain must still validate: %v", err)
	}
}

func TestGuardedEditorLocalAllowsCustomLinks(t *testing.T) {
	c := localTestChain()
	g := NewGuardedChainEditorForMode(c, RunModeLocal)
	g.InsertBefore("audit", "idempotency", &stubLink{})
	if len(g.Violations()) != 0 {
		t.Fatalf("custom links must be allowed in local mode, violations: %v", g.Violations())
	}
	if !c.has("idempotency") {
		t.Fatal("inserted local link missing from chain")
	}
}
