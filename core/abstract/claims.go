package abstract

import (
	"context"
	"time"
)

// UserIdentity exposes the identity-relevant subset of an active user for
// authentication middleware and session revocation checks.
type UserIdentity interface {
	GetID() string
	GetEmail() string
	GetTenantID() string
	GetPermissions() []string
	GetTokenVersion() int
}

type UserResolver interface {
	GetActiveByID(ctx context.Context, userID string) (UserIdentity, error)
}

type Claims struct {
	UserID     string   `json:"user_id"`
	Email      string   `json:"email"`
	TenantID   string   `json:"tenant_id"`
	Scopes     []string `json:"permissions"`
	Operations []string `json:"operations,omitempty"`
	TokenType  string   `json:"token_type"`
	TokenID    string   `json:"token_id,omitempty"`
	ExpiresAt  int64    `json:"expires_at,omitempty"`
	// APIKeyID is the stable record id of the API key that authenticated the
	// request (empty for session/elevated authentication). It is distinct from
	// TokenID, which identifies a session, so per-key limits can bucket on the
	// key even when an elevation session is involved.
	APIKeyID string `json:"api_key_id,omitempty"`
	// APIKeyRPM/APIKeyRPH are the owning key's per-minute/per-hour request
	// quotas. Zero means unlimited. They are loaded with the key during
	// authentication so the rate-limit dispatcher does not need a DB read.
	APIKeyRPM int64 `json:"api_key_rpm,omitempty"`
	APIKeyRPH int64 `json:"api_key_rph,omitempty"`
}

type SessionInfo struct {
	SessionID    string
	UserID       string
	IssuedAt     int64
	ExpiresAt    int64
	CreatedAt    int64
	TokenVersion int
}

type CredentialsProvider interface {
	CreateSession(userID string, ttl time.Duration) (token string, info *SessionInfo, err error)
	ValidateSession(tokenString string) (*SessionInfo, error)
	RefreshSession(info *SessionInfo) (newToken string, err error)
	IssueResetToken(userID string) (token string, err error)
	ValidateResetToken(tokenString string) (userID string, err error)
	// ConsumeResetToken atomically marks a reset token as used (S-13);
	// a second consumption of the same token must fail.
	ConsumeResetToken(ctx context.Context, tokenString string) error
}
