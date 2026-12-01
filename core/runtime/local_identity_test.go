package runtime

import (
	"context"
	"testing"

	"github.com/asaidimu/hestia/core/abstract"
	runtimecontext "github.com/asaidimu/hestia/core/runtime/context"
)

type identityCaptureDispatcher struct {
	called bool
	claims *abstract.Claims
}

func (d *identityCaptureDispatcher) Send(ctx context.Context, msg abstract.Message, onComplete abstract.CompletionFunc) error {
	d.called = true
	d.claims, _ = runtimecontext.ClaimsFromContext(msg.Context())
	return nil
}

func (d *identityCaptureDispatcher) Wrap(next abstract.Dispatcher) abstract.Dispatcher { return d }

func TestLocalIdentityDispatcherInjectsClaims(t *testing.T) {
	capture := &identityCaptureDispatcher{}
	d := NewLocalIdentityDispatcher(capture, "local-user", "local@test.local", "tenant-1")
	if err := d.Send(context.Background(), &fakeMessage{name: "system:core:heartbeat", ctx: context.Background()}, nil); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if !capture.called {
		t.Fatal("terminal dispatcher was not called")
	}
	if capture.claims == nil {
		t.Fatal("local identity claims were not injected")
	}
	if capture.claims.UserID != "local-user" || capture.claims.Email != "local@test.local" || capture.claims.TenantID != "tenant-1" {
		t.Fatalf("unexpected claims: %+v", capture.claims)
	}
	if capture.claims.TokenType != "local" {
		t.Fatalf("token type = %q, want local", capture.claims.TokenType)
	}
}

func TestLocalIdentityDispatcherRequiresUser(t *testing.T) {
	d := NewLocalIdentityDispatcher(&identityCaptureDispatcher{}, "", "", "")
	err := d.Send(context.Background(), &fakeMessage{name: "system:core:heartbeat", ctx: context.Background()}, nil)
	if err == nil {
		t.Fatal("empty local user must fail closed")
	}
}

func TestLocalIdentityDispatcherPreservesExistingClaims(t *testing.T) {
	ctx := runtimecontext.ContextWithClaims(context.Background(), &abstract.Claims{UserID: "session-user"})
	capture := &identityCaptureDispatcher{}
	d := NewLocalIdentityDispatcher(capture, "local-user", "", "")
	if err := d.Send(context.Background(), &fakeMessage{name: "system:core:heartbeat", ctx: ctx}, nil); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if capture.claims == nil || capture.claims.UserID != "session-user" {
		t.Fatalf("existing session claims must be preserved, got %+v", capture.claims)
	}
}

func TestLocalIdentityDispatcherPreservesSystemIdentity(t *testing.T) {
	ctx := runtimecontext.SystemContext(context.Background())
	capture := &identityCaptureDispatcher{}
	d := NewLocalIdentityDispatcher(capture, "local-user", "", "")
	if err := d.Send(context.Background(), &fakeMessage{name: "system:core:heartbeat", ctx: ctx}, nil); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if capture.claims != nil {
		t.Fatalf("system identity must not be overwritten, got %+v", capture.claims)
	}
}
