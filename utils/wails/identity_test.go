package wails

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/data"
	"github.com/asaidimu/go-anansi/v8/core/document"
	"github.com/asaidimu/hestia/core/abstract"
	httpapi "github.com/asaidimu/hestia/core/interface/http"
	"github.com/asaidimu/hestia/core/runtime"
	runtimecontext "github.com/asaidimu/hestia/core/runtime/context"
	"go.uber.org/zap"
)

type fakeLoopback struct {
	base string
}

func (f *fakeLoopback) BaseURL() string         { return f.base }
func (f *fakeLoopback) AddAllowedOrigin(string) {}

func newConnectionAdapter(mode abstract.RunMode, style abstract.IdentityStyle) *Adapter {
	a := New(Options{Mode: mode, IdentityStyle: style})
	a.SetLoopback(&fakeLoopback{base: "http://127.0.0.1:4321"})
	return a
}

func TestConnectionIdentityMetadata(t *testing.T) {
	tests := []struct {
		name          string
		mode          abstract.RunMode
		style         abstract.IdentityStyle
		wantStyle     abstract.IdentityStyle
		wantLogin     bool
		wantSwitching bool
	}{
		{"local default", runtime.RunModeLocal, "", runtime.IdentityStyleLocalOpen, false, false},
		{"local open", runtime.RunModeLocal, runtime.IdentityStyleLocalOpen, runtime.IdentityStyleLocalOpen, false, false},
		{"local auth", runtime.RunModeLocal, runtime.IdentityStyleLocalAuth, runtime.IdentityStyleLocalAuth, true, false},
		{"local switch", runtime.RunModeLocal, runtime.IdentityStyleLocalSwitch, runtime.IdentityStyleLocalSwitch, true, true},
		{"remote default", runtime.RunModeRemote, "", runtime.IdentityStyleRemote, true, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			info, err := newConnectionAdapter(tc.mode, tc.style).Connection()
			if err != nil {
				t.Fatalf("Connection: %v", err)
			}
			if info.BaseURL != "http://127.0.0.1:4321" {
				t.Fatalf("BaseURL = %q", info.BaseURL)
			}
			if info.IdentityStyle != tc.wantStyle {
				t.Fatalf("IdentityStyle = %q, want %q", info.IdentityStyle, tc.wantStyle)
			}
			if info.RequiresLogin != tc.wantLogin {
				t.Fatalf("RequiresLogin = %v, want %v", info.RequiresLogin, tc.wantLogin)
			}
			if info.SupportsSwitch != tc.wantSwitching {
				t.Fatalf("SupportsSwitch = %v, want %v", info.SupportsSwitch, tc.wantSwitching)
			}
		})
	}
}

func TestConnectionWithoutLoopbackStillReportsIdentity(t *testing.T) {
	a := New(Options{Mode: runtime.RunModeLocal, IdentityStyle: runtime.IdentityStyleLocalAuth})
	info, err := a.Connection()
	if err != nil {
		t.Fatalf("Connection: %v", err)
	}
	if info.BaseURL != "" {
		t.Fatalf("BaseURL = %q, want empty without a loopback server", info.BaseURL)
	}
	if info.IdentityStyle != runtime.IdentityStyleLocalAuth || !info.RequiresLogin || info.SupportsSwitch {
		t.Fatalf("identity metadata = %+v, want local_auth login-required", info)
	}
}

func TestConnectionOmitsAPIKeyForSessionStyles(t *testing.T) {
	for _, style := range []abstract.IdentityStyle{
		runtime.IdentityStyleLocalAuth,
		runtime.IdentityStyleLocalSwitch,
		runtime.IdentityStyleRemote,
	} {
		info, err := newConnectionAdapter(runtime.RunModeLocal, style).Connection()
		if err != nil {
			t.Fatalf("%q Connection: %v", style, err)
		}
		if info.APIKey != "" {
			t.Fatalf("%q Connection leaked an API key for a session-required style", style)
		}
	}
}

func TestSwitchUserRejectsUnsupportedStyles(t *testing.T) {
	for _, style := range []abstract.IdentityStyle{
		runtime.IdentityStyleLocalOpen,
		runtime.IdentityStyleLocalAuth,
		runtime.IdentityStyleRemote,
	} {
		a := New(Options{Mode: runtime.RunModeLocal, IdentityStyle: style})
		_, err := a.SwitchUser("user@test.local", "secret")
		if err == nil {
			t.Fatalf("%q style must reject user switching", style)
		}
		var sysErr *common.SystemError
		if !errors.As(err, &sysErr) || sysErr.Code != "USER_SWITCH_DISABLED" {
			t.Fatalf("%q error = %v, want USER_SWITCH_DISABLED", style, err)
		}
	}
}

func TestSwitchUserRequiresAuthDispatcher(t *testing.T) {
	a := New(Options{Mode: runtime.RunModeLocal, IdentityStyle: runtime.IdentityStyleLocalSwitch})
	_, err := a.SwitchUser("user@test.local", "secret")
	if err == nil {
		t.Fatal("SwitchUser without an auth dispatcher must fail")
	}
	var sysErr *common.SystemError
	if !errors.As(err, &sysErr) || sysErr.Code != "ADAPTER_NOT_READY" {
		t.Fatalf("error = %v, want ADAPTER_NOT_READY", err)
	}
}

func TestIdentityStyleAppliesEvenWithoutExplicitMode(t *testing.T) {
	a := New(Options{IdentityStyle: runtime.IdentityStyleLocalSwitch})
	if got := a.identityStyle(); got != runtime.IdentityStyleLocalSwitch {
		t.Fatalf("identityStyle = %q, want local_switch", got)
	}
	if !strings.EqualFold(string(a.identityStyle()), "local_switch") {
		t.Fatalf("unexpected style %q", a.identityStyle())
	}
}

type staticCredProvider struct {
	userID string
}

func (p staticCredProvider) CreateSession(string, time.Duration) (string, *abstract.SessionInfo, error) {
	return "", nil, errors.New("not supported")
}

func (p staticCredProvider) ValidateSession(token string) (*abstract.SessionInfo, error) {
	if token != "session-token" {
		return nil, errors.New("invalid token")
	}
	return &abstract.SessionInfo{
		SessionID: "session-1",
		UserID:    p.userID,
		IssuedAt:  time.Now().Unix(),
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
	}, nil
}

func (staticCredProvider) RefreshSession(*abstract.SessionInfo) (string, error) {
	return "", errors.New("not supported")
}

func (staticCredProvider) IssueResetToken(string) (string, error) {
	return "", errors.New("not supported")
}

func (staticCredProvider) ValidateResetToken(string) (string, error) {
	return "", errors.New("not supported")
}

func (staticCredProvider) ConsumeResetToken(context.Context, string) error { return nil }

// userLookupDispatcher answers the adapter's user lookup so resolveClaims can
// build session claims without a booted application.
type userLookupDispatcher struct {
	userID string
}

func (d userLookupDispatcher) Send(ctx context.Context, _ abstract.Message, onComplete abstract.CompletionFunc) error {
	doc := document.Record(map[string]any{
		"_id_":        d.userID,
		"email":       "teller@test.local",
		"permissions": []string{"sales:read"},
	}, ctx)
	onComplete(ctx, &abstract.Result{
		Kind:     abstract.ResultKindDocument,
		Document: doc,
	}, nil)
	return nil
}

func TestLoopbackAuthMiddlewareOverlaysActiveSession(t *testing.T) {
	_ = data.ConfigureDocumentFactory(data.DocumentFactoryConfig{}, zap.NewNop())
	a := New(Options{
		Mode:          runtime.RunModeLocal,
		IdentityStyle: runtime.IdentityStyleLocalSwitch,
		CredProvider:  staticCredProvider{userID: "user-1"},
		Internal:      userLookupDispatcher{userID: "user-1"},
	})
	a.setSession("session-token", "user-1", nil)

	called := false
	mw := a.LoopbackAuthMiddleware()
	_, err := mw(context.Background(), httpapi.Request{}, func(ctx context.Context, _ httpapi.Request) (httpapi.Response, error) {
		called = true
		claims, ok := runtimecontext.ClaimsFromContext(ctx)
		if !ok || claims == nil {
			t.Fatal("loopback request did not receive session claims")
		}
		if claims.UserID != "user-1" || claims.Email != "teller@test.local" {
			t.Fatalf("claims = %+v, want the active session user", claims)
		}
		if claims.TokenType != "session" {
			t.Fatalf("token type = %q, want session", claims.TokenType)
		}
		return httpapi.Response{}, nil
	})
	if err != nil {
		t.Fatalf("middleware: %v", err)
	}
	if !called {
		t.Fatal("middleware did not call the next handler")
	}
}

func TestLoopbackAuthMiddlewarePassesThroughWithoutSession(t *testing.T) {
	a := New(Options{
		Mode:          runtime.RunModeLocal,
		IdentityStyle: runtime.IdentityStyleLocalAuth,
		CredProvider:  staticCredProvider{userID: "user-1"},
	})

	called := false
	mw := a.LoopbackAuthMiddleware()
	_, err := mw(context.Background(), httpapi.Request{}, func(ctx context.Context, _ httpapi.Request) (httpapi.Response, error) {
		called = true
		if claims, ok := runtimecontext.ClaimsFromContext(ctx); ok && claims.UserID != "" {
			t.Fatalf("anonymous loopback request received claims: %+v", claims)
		}
		return httpapi.Response{}, nil
	})
	if err != nil {
		t.Fatalf("middleware: %v", err)
	}
	if !called {
		t.Fatal("middleware blocked an anonymous request; the auth chain must decide")
	}
}
