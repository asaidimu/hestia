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

func TestLocalIdentityDispatcherRequireSessionRejectsAnonymous(t *testing.T) {
	capture := &identityCaptureDispatcher{}
	d := NewLocalIdentityDispatcherWithOptions(capture, LocalIdentityOptions{
		UserID:         "local-user",
		RequireSession: true,
	})
	err := d.Send(context.Background(), &fakeMessage{name: "system:core:heartbeat", ctx: context.Background()}, nil)
	if err == nil {
		t.Fatal("session-required style must reject anonymous messages")
	}
	if capture.called {
		t.Fatal("anonymous message must not reach the terminal dispatcher")
	}
}

func TestLocalIdentityDispatcherRequireSessionRejectsImplicitAndAPIKeyClaims(t *testing.T) {
	for _, tokenType := range []string{"local", "api_key"} {
		capture := &identityCaptureDispatcher{}
		d := NewLocalIdentityDispatcherWithOptions(capture, LocalIdentityOptions{
			UserID:         "local-user",
			RequireSession: true,
		})
		ctx := runtimecontext.ContextWithClaims(context.Background(), &abstract.Claims{
			UserID:    "someone",
			TokenType: tokenType,
		})
		err := d.Send(context.Background(), &fakeMessage{name: "system:core:heartbeat", ctx: ctx}, nil)
		if err == nil {
			t.Fatalf("token type %q must not satisfy a required session", tokenType)
		}
		if capture.called {
			t.Fatalf("token type %q must not reach the terminal dispatcher", tokenType)
		}
	}
}

func TestLocalIdentityDispatcherRequireSessionAllowsSessionClaims(t *testing.T) {
	for _, tokenType := range []string{"session", "elevated", ""} {
		capture := &identityCaptureDispatcher{}
		d := NewLocalIdentityDispatcherWithOptions(capture, LocalIdentityOptions{
			UserID:         "local-user",
			RequireSession: true,
		})
		ctx := runtimecontext.ContextWithClaims(context.Background(), &abstract.Claims{
			UserID:    "session-user",
			TokenType: tokenType,
		})
		if err := d.Send(context.Background(), &fakeMessage{name: "system:core:heartbeat", ctx: ctx}, nil); err != nil {
			t.Fatalf("token type %q should be accepted: %v", tokenType, err)
		}
		if !capture.called || capture.claims == nil || capture.claims.UserID != "session-user" {
			t.Fatalf("token type %q did not preserve session claims: %+v", tokenType, capture.claims)
		}
	}
}

func TestLocalIdentityDispatcherRequireSessionAllowsBootstrapSafe(t *testing.T) {
	capture := &identityCaptureDispatcher{}
	d := NewLocalIdentityDispatcherWithOptions(capture, LocalIdentityOptions{
		UserID:         "local-user",
		RequireSession: true,
		IsBootstrapSafe: func(name string) bool {
			return name == "system:auth:session:create"
		},
	})
	msg := &fakeMessage{name: "system:auth:session:create", ctx: context.Background()}
	if err := d.Send(context.Background(), msg, nil); err != nil {
		t.Fatalf("bootstrap-safe message should pass: %v", err)
	}
	if !capture.called {
		t.Fatal("bootstrap-safe message did not reach the terminal dispatcher")
	}
}
