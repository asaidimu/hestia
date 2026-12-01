package runtime

import (
	"context"

	"github.com/asaidimu/hestia/core/abstract"
	runtimecontext "github.com/asaidimu/hestia/core/runtime/context"
)

// LocalIdentityDispatcher supplies the declared local user's identity to every
// message in local/desktop run mode. It is the explicit replacement for the
// server-only secure link: no token validation, policy evaluation, rate limit,
// or throttle is involved.
//
// An existing claims context (for example a live session or a system context)
// is preserved, so local mode still supports login and scheduled system work.
type LocalIdentityDispatcher struct {
	next     abstract.Dispatcher
	userID   string
	email    string
	tenantID string
}

var _ abstract.Dispatcher = (*LocalIdentityDispatcher)(nil)
var _ abstract.DispatcherLink = (*LocalIdentityDispatcher)(nil)

func NewLocalIdentityDispatcher(next abstract.Dispatcher, userID, email, tenantID string) *LocalIdentityDispatcher {
	return &LocalIdentityDispatcher{
		next:     next,
		userID:   userID,
		email:    email,
		tenantID: tenantID,
	}
}

func (d *LocalIdentityDispatcher) Wrap(next abstract.Dispatcher) abstract.Dispatcher {
	return &LocalIdentityDispatcher{
		next:     next,
		userID:   d.userID,
		email:    d.email,
		tenantID: d.tenantID,
	}
}

func (d *LocalIdentityDispatcher) Send(ctx context.Context, msg abstract.Message, onComplete abstract.CompletionFunc) error {
	if d.userID == "" {
		return ErrAuthRequired.WithOperation(msg.Name()).
			WithMessage("local run mode requires a local user identity")
	}

	msgCtx := msg.Context()
	if _, ok := runtimecontext.ClaimsFromContext(msgCtx); ok || IsSystemIdentity(msgCtx) {
		return d.next.Send(ctx, msg, onComplete)
	}

	claims := &abstract.Claims{
		UserID:    d.userID,
		Email:     d.email,
		TenantID:  d.tenantID,
		TokenType: "local",
	}
	return d.next.Send(ctx, &localIdentityMessage{
		Message: msg,
		ctx:     runtimecontext.ContextWithClaims(msgCtx, claims),
	}, onComplete)
}

type localIdentityMessage struct {
	abstract.Message
	ctx context.Context
}

func (m *localIdentityMessage) Context() context.Context { return m.ctx }
