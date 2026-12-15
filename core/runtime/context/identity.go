package context

import (
	"context"

	"github.com/asaidimu/go-iam/v2/iam"

	"github.com/asaidimu/hestia/core/abstract"
)

type contextKey string

const claimsKey contextKey = "auth.claims"

func ContextWithClaims(ctx context.Context, claims *abstract.Claims) context.Context {
	ctx = context.WithValue(ctx, claimsKey, claims)

	perms := claims.Scopes
	if perms == nil {
		perms = []string{}
	}

	props := map[string]any{
		"user_id":     claims.UserID,
		"email":       claims.Email,
		"permissions": perms,
		"token_type":  claims.TokenType,
		"tenant_id":   claims.TenantID,
		// S-4: expose the session identity so handlers (logout) can address
		// the live session.
		"token_id":   claims.TokenID,
		"expires_at": claims.ExpiresAt,
	}
	// API-key identity is separate from the session token id so per-key limits
	// still work when a request is authenticated by a key via session
	// elevation.
	if claims.APIKeyID != "" {
		props["api_key_id"] = claims.APIKeyID
	}
	if claims.APIKeyRPM > 0 {
		props["api_key_rpm"] = claims.APIKeyRPM
	}
	if claims.APIKeyRPH > 0 {
		props["api_key_rph"] = claims.APIKeyRPH
	}
	if claims.Operations != nil {
		props["operations"] = claims.Operations
	}

	return iam.WithIdentity(ctx, iam.Identity{
		Permissions: perms,
		Properties:  props,
	})
}

func ClaimsFromContext(ctx context.Context) (*abstract.Claims, bool) {
	claims, ok := ctx.Value(claimsKey).(*abstract.Claims)
	return claims, ok
}

var systemIdentity = iam.Identity{
	Permissions: []string{abstract.SystemScopePrefix + ":http"},
	Properties:  map[string]any{"system": "http"},
}

func SystemContext(ctx context.Context) context.Context {
	return iam.WithIdentity(ctx, systemIdentity)
}
