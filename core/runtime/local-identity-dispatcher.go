package runtime

import (
	"context"

	"github.com/asaidimu/hestia/core/abstract"
	runtimecontext "github.com/asaidimu/hestia/core/runtime/context"
)

// LocalIdentityOptions configures identity selection in the local dispatcher
// chain. The declared user is the fallback for local_open; session-required
// styles ignore the fallback and insist on validated claims.
type LocalIdentityOptions struct {
	UserID   string
	Email    string
	TenantID string

	// RequireSession rejects messages that have no validated user session.
	// Bootstrap-safe auth messages and system identities still pass.
	RequireSession bool

	// IsBootstrapSafe lets session-required styles permit unauthenticated
	// entry points such as system:auth:session:create.
	IsBootstrapSafe func(string) bool
}

// LocalIdentityDispatcher supplies the declared local user's identity in
// local/desktop run mode. It is the explicit replacement for the server-only
// secure link: no policy evaluation, rate limit, or throttle is involved.
//
// With RequireSession disabled (the local_open style), a message with no
// claims receives the declared local identity. Existing claims — for example a
// live session or system context — are always preserved.
//
// With RequireSession enabled (local_auth/local_switch), no identity is
// injected. Ordinary messages must arrive with validated session claims, so a
// failed or expired login cannot silently fall back to the seeded admin.
type LocalIdentityDispatcher struct {
	next abstract.Dispatcher
	opts LocalIdentityOptions
}

var _ abstract.Dispatcher = (*LocalIdentityDispatcher)(nil)
var _ abstract.DispatcherLink = (*LocalIdentityDispatcher)(nil)

func NewLocalIdentityDispatcher(next abstract.Dispatcher, userID, email, tenantID string) *LocalIdentityDispatcher {
	return NewLocalIdentityDispatcherWithOptions(next, LocalIdentityOptions{
		UserID:   userID,
		Email:    email,
		TenantID: tenantID,
	})
}

func NewLocalIdentityDispatcherWithOptions(next abstract.Dispatcher, opts LocalIdentityOptions) *LocalIdentityDispatcher {
	return &LocalIdentityDispatcher{next: next, opts: opts}
}

func (d *LocalIdentityDispatcher) Wrap(next abstract.Dispatcher) abstract.Dispatcher {
	return &LocalIdentityDispatcher{next: next, opts: d.opts}
}

func (d *LocalIdentityDispatcher) Send(ctx context.Context, msg abstract.Message, onComplete abstract.CompletionFunc) error {
	msgCtx := msg.Context()

	// System work and an already validated session always pass, regardless of
	// the local style.
	if IsSystemIdentity(msgCtx) || hasValidSessionClaims(msgCtx) {
		return d.next.Send(ctx, msg, onComplete)
	}

	if d.opts.RequireSession {
		if d.opts.IsBootstrapSafe != nil && d.opts.IsBootstrapSafe(msg.Name()) {
			return d.next.Send(ctx, msg, onComplete)
		}
		return ErrAuthRequired.WithOperation(msg.Name()).
			WithMessage("this app requires a validated user session")
	}

	if d.opts.UserID == "" {
		return ErrAuthRequired.WithOperation(msg.Name()).
			WithMessage("local run mode requires a local user identity")
	}

	if _, ok := runtimecontext.ClaimsFromContext(msgCtx); ok {
		return d.next.Send(ctx, msg, onComplete)
	}

	claims := &abstract.Claims{
		UserID:    d.opts.UserID,
		Email:     d.opts.Email,
		TenantID:  d.opts.TenantID,
		TokenType: "local",
	}
	return d.next.Send(ctx, &localIdentityMessage{
		Message: msg,
		ctx:     runtimecontext.ContextWithClaims(msgCtx, claims),
	}, onComplete)
}

// hasValidSessionClaims distinguishes a validated user session from the
// anonymous/API-key claims the HTTP middleware also places in context. An
// empty token type is accepted for custom in-process identity links; API keys
// and the implicit "local" identity are not user sessions.
func hasValidSessionClaims(ctx context.Context) bool {
	claims, ok := runtimecontext.ClaimsFromContext(ctx)
	if !ok || claims == nil || claims.UserID == "" {
		return false
	}
	switch claims.TokenType {
	case "", "session", "elevated":
		return true
	default:
		return false
	}
}

type localIdentityMessage struct {
	abstract.Message
	ctx context.Context
}

func (m *localIdentityMessage) Context() context.Context { return m.ctx }
