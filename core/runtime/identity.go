package runtime

import (
	"context"

	"github.com/asaidimu/go-iam/v2/iam"
)

// GetIdentityProperty extracts a typed property from the IAM identity in the
// context. Returns the value and true if the identity exists and the property
// has the expected type, zero value and false otherwise.
func GetIdentityProperty[T any](ctx context.Context, key string) (T, bool) {
	ident, ok := iam.GetIdentity(ctx)
	if !ok {
		var zero T
		return zero, false
	}
	props, ok := ident.Properties.(map[string]any)
	if !ok {
		var zero T
		return zero, false
	}
	v, ok := props[key].(T)
	return v, ok
}

// GetIdentityProperties returns the raw properties map from the IAM identity
// in the context, or nil if no identity is present.
func GetIdentityProperties(ctx context.Context) map[string]any {
	ident, ok := iam.GetIdentity(ctx)
	if !ok {
		return nil
	}
	props, _ := ident.Properties.(map[string]any)
	return props
}

// GetUserID is a convenience wrapper for extracting user_id from the identity.
func GetUserID(ctx context.Context) string {
	uid, _ := GetIdentityProperty[string](ctx, "user_id")
	return uid
}

// GetTokenID is a convenience wrapper for extracting token_id from the identity.
func GetTokenID(ctx context.Context) string {
	tid, _ := GetIdentityProperty[string](ctx, "token_id")
	return tid
}

// GetAPIKeyID returns the id of the API key that authenticated the request, or
// "" when the request was not authenticated by an API key. Unlike TokenID
// (a session id), this identifies the key itself and is stable across
// elevation.
func GetAPIKeyID(ctx context.Context) string {
	id, _ := GetIdentityProperty[string](ctx, "api_key_id")
	return id
}

// APIKeyLimits holds per-key request quotas loaded during authentication.
type APIKeyLimits struct {
	RPM int64
	RPH int64
}

// Set reports whether any quota is configured.
func (l APIKeyLimits) Set() bool { return l.RPM > 0 || l.RPH > 0 }

// GetAPIKeyLimits returns the authenticated key's quotas. The bool is true when
// the identity carries a key id, even if both quotas are zero.
func GetAPIKeyLimits(ctx context.Context) (APIKeyLimits, bool) {
	id, ok := GetIdentityProperty[string](ctx, "api_key_id")
	if !ok || id == "" {
		return APIKeyLimits{}, false
	}
	rpm, _ := GetIdentityProperty[int64](ctx, "api_key_rpm")
	rph, _ := GetIdentityProperty[int64](ctx, "api_key_rph")
	return APIKeyLimits{RPM: rpm, RPH: rph}, true
}

// IsAnonymous reports whether the context carries no identity or has an empty
// user_id, indicating an unauthenticated request.
func IsAnonymous(ctx context.Context) bool {
	return GetUserID(ctx) == ""
}
