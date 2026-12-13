package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/system/auth/model"
	"go.uber.org/zap"
)

type credentialProvider struct {
	sessionSvc     *SessionService
	secret         []byte
	getUserVersion func(ctx context.Context, userID string) (int, error)
	blocklist      *TokenBlocklist
	sessionStore   SessionStore
	maxConcurrent  int // 0 = unlimited

	// rotationMu guards rotations: the successor of every recently rotated
	// session ID, kept for sessionRotationGrace.
	rotationMu sync.Mutex
	rotations  map[string]*rotationEntry
}

// sessionRotationGrace is how long a rotated-out session ID keeps validating
// after a sliding refresh.
//
// Refreshes rotate the session ID (S-4) and revoke the previous one. Every tab
// of a browser shares one session cookie, but a request that was already in
// flight when another tab (or another concurrent request) rotated the cookie
// still carries the previous token. Without a grace window that request fails
// validation with TOKEN_REVOKED, the 401 clears the shared browser cookie, and
// the user is signed out of every tab. The window only has to cover request
// latency, so it is deliberately short.
const sessionRotationGrace = 2 * time.Minute

// rotationEntry is the live successor of a session ID that was rotated out.
type rotationEntry struct {
	token     string
	info      *abstract.SessionInfo
	expiresAt time.Time
}

// CredentialsProviderOption configures optional behaviour of the provider.
type CredentialsProviderOption func(*credentialProvider)

// WithSessionStore attaches a positive session store. Required for concurrent
// limits, list, and selective revoke.
func WithSessionStore(store SessionStore) CredentialsProviderOption {
	return func(p *credentialProvider) { p.sessionStore = store }
}

// WithMaxConcurrentSessions sets the maximum number of simultaneous active
// sessions per user. 0 (default) means unlimited. When the limit is reached
// the oldest active session is revoked to make room (FIFO eviction).
func WithMaxConcurrentSessions(n int) CredentialsProviderOption {
	return func(p *credentialProvider) {
		if n < 0 {
			n = 0
		}
		p.maxConcurrent = n
	}
}

func NewCredentialsProvider(sessionSvc *SessionService, resetSecret string, opts ...CredentialsProviderOption) abstract.CredentialsProvider {
	return NewCredentialsProviderWithVersion(sessionSvc, resetSecret, nil, nil, opts...)
}

func NewCredentialsProviderWithVersion(
	sessionSvc *SessionService,
	resetSecret string,
	getUserVersion func(ctx context.Context, userID string) (int, error),
	blocklist *TokenBlocklist,
	opts ...CredentialsProviderOption,
) abstract.CredentialsProvider {
	if getUserVersion == nil {
		getUserVersion = func(_ context.Context, _ string) (int, error) { return 0, nil }
	}
	p := &credentialProvider{
		sessionSvc:     sessionSvc,
		secret:         []byte(resetSecret),
		getUserVersion: getUserVersion,
		blocklist:      blocklist,
		rotations:      make(map[string]*rotationEntry),
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

func (p *credentialProvider) CreateSession(userID string, ttl time.Duration) (string, *abstract.SessionInfo, error) {
	ctx := context.Background()
	tokenVersion, _ := p.getUserVersion(ctx, userID)

	// Enforce concurrent session limit before minting a new token.
	if p.sessionStore != nil && p.maxConcurrent > 0 {
		if err := p.enforceConcurrentLimit(ctx, userID); err != nil {
			return "", nil, err
		}
	}

	token, st, err := p.sessionSvc.Create(userID, ttl, tokenVersion)
	if err != nil {
		return "", nil, err
	}

	info := &abstract.SessionInfo{
		SessionID:    st.SessionID,
		UserID:       st.UserID,
		IssuedAt:     st.IssuedAt,
		ExpiresAt:    st.ExpiresAt,
		CreatedAt:    st.CreatedAt,
		TokenVersion: st.TokenVersion,
	}

	// Positive session tracking.
	if p.sessionStore != nil {
		rec := &SessionRecord{
			SessionID:    st.SessionID,
			UserID:       st.UserID,
			TokenVersion: st.TokenVersion,
			IssuedAt:     st.IssuedAt,
			ExpiresAt:    st.ExpiresAt,
			LastSeenAt:   st.IssuedAt,
			Revoked:      false,
		}
		if err := p.sessionStore.Create(ctx, rec); err != nil {
			// Fail closed: if we cannot track the session we must not issue it.
			return "", nil, common.SystemErrorFrom(err).
				WithOperation("CreateSession").
				WithMessage("persist active session")
		}
	}

	return token, info, nil
}

// enforceConcurrentLimit revokes the oldest active sessions until the user
// is under the configured maximum. Called under the create path.
func (p *credentialProvider) enforceConcurrentLimit(ctx context.Context, userID string) error {
	active, err := p.sessionStore.ListByUser(ctx, userID, false)
	if err != nil {
		return common.SystemErrorFrom(err).WithOperation("enforceConcurrentLimit")
	}
	if len(active) < p.maxConcurrent {
		return nil
	}

	// Sort by IssuedAt ascending (oldest first) and revoke excess.
	// Simple insertion sort is fine for the small N we expect per user.
	for i := 1; i < len(active); i++ {
		j := i
		for j > 0 && active[j-1].IssuedAt > active[j].IssuedAt {
			active[j-1], active[j] = active[j], active[j-1]
			j--
		}
	}
	toRevoke := len(active) - p.maxConcurrent + 1 // make room for the new one
	for i := 0; i < toRevoke && i < len(active); i++ {
		sid := active[i].SessionID
		_ = p.sessionStore.Revoke(ctx, sid)
		if p.blocklist != nil {
			_ = p.blocklist.Revoke(ctx, sid, userID, active[i].ExpiresAt)
		}
	}
	return nil
}

// @note #validatesession-must-reject-miss-c4110758 issue : ValidateSession must reject missing SessionStore records
// @status resolved
// @priority high
// @tags #auth #sessions #desktop #security
// @assignee opencode
//
// ValidateSession accepted a signed token when a SessionStore was configured but no record existed (it only rejected records that were present and revoked). This made the in-memory SessionStore non-authoritative: after a desktop/process restart the memory store is empty but previously issued tokens remained valid until expiry ("stale session" after app kill).
// Resolved: ValidateSession now fails closed when the store has no record or the lookup errors (TOKEN_REVOKED "session is no longer active"), and only active records are touched/accepted. RefreshSession pre-checks the store so stale/revoked sessions cannot be rotated, and returns an error if the rotated record cannot be persisted. Covered by TestValidateSession_RejectsMissingStoreRecord and TestRefreshSession_RejectsRevokedStoreRecord.
func (p *credentialProvider) ValidateSession(tokenString string) (*abstract.SessionInfo, error) {
	st, err := p.sessionSvc.Validate(tokenString)
	if err != nil {
		return nil, err
	}
	// A session rotated out by a sliding refresh within the grace window still
	// authenticates — as its live successor. Another tab (or a request already
	// in flight) may be holding the previous cookie while the browser jar has
	// already moved on; failing it would clear the shared cookie and sign the
	// user out everywhere. The successor is re-checked so a logout performed in
	// the meantime still wins.
	if successor := p.rotatedSuccessor(st.SessionID); successor != nil {
		if p.blocklist != nil && p.blocklist.RevokedSafe(context.Background(), successor.SessionID) {
			return nil, common.NewSystemError("TOKEN_REVOKED", "session has been revoked")
		}
		if p.sessionStore != nil {
			rec, err := p.sessionStore.Get(context.Background(), successor.SessionID)
			if err != nil {
				return nil, common.SystemErrorFrom(err).
					WithOperation("ValidateSession").
					WithMessage("session store lookup failed")
			}
			if rec == nil || rec.Revoked {
				return nil, common.NewSystemError("TOKEN_REVOKED", "session is no longer active")
			}
			_ = p.sessionStore.Touch(context.Background(), successor.SessionID, time.Now().Unix())
		}
		return successor, nil
	}
	// S-4 enforcement: a revoked (logged-out or rotated-out) session ID
	// fails validation on every transport, because they all funnel through
	// this choke point. Query errors fail open (a blocklist outage must
	// not lock out every session) but are logged by the blocklist.
	if p.blocklist != nil && p.blocklist.RevokedSafe(context.Background(), st.SessionID) {
		return nil, common.NewSystemError("TOKEN_REVOKED", "session has been revoked")
	}

	// A configured session store is authoritative. A signed token whose record
	// is missing (for example after a desktop process restart with an
	// ephemeral in-memory store) or whose lookup fails must be rejected —
	// otherwise logout/revocation cannot be enforced and "stale" tokens stay
	// valid until expiry. Access tokens remain transport only; the store is
	// the source of truth for liveness.
	if p.sessionStore != nil {
		rec, err := p.sessionStore.Get(context.Background(), st.SessionID)
		if err != nil {
			return nil, common.SystemErrorFrom(err).
				WithOperation("ValidateSession").
				WithMessage("session store lookup failed")
		}
		if rec == nil || rec.Revoked {
			return nil, common.NewSystemError("TOKEN_REVOKED", "session is no longer active")
		}
		// Best-effort last-seen update.
		_ = p.sessionStore.Touch(context.Background(), st.SessionID, time.Now().Unix())
	}

	return &abstract.SessionInfo{
		SessionID:    st.SessionID,
		UserID:       st.UserID,
		IssuedAt:     st.IssuedAt,
		ExpiresAt:    st.ExpiresAt,
		CreatedAt:    st.CreatedAt,
		TokenVersion: st.TokenVersion,
	}, nil
}

func (p *credentialProvider) RefreshSession(info *abstract.SessionInfo) (string, error) {
	// Serialise rotations: concurrent refreshes for the same session (two tabs,
	// or two requests of one tab) must converge on a single successor instead
	// of each minting one and revoking the other's predecessor.
	p.rotationMu.Lock()
	defer p.rotationMu.Unlock()

	// A session that was rotated out moments ago already has a live successor
	// (and a fresh cookie is on its way to the browser). Hand that token back
	// instead of rotating again: a request that raced the rotation gets the
	// current token rather than a failure.
	previous := info.SessionID
	if entry, ok := p.rotations[previous]; ok {
		if time.Now().Before(entry.expiresAt) {
			return entry.token, nil
		}
		delete(p.rotations, previous)
	}

	// A store-backed session must still be live before it can be rotated:
	// stale or revoked sessions must not be refreshed back into a valid token.
	ctx := context.Background()
	if p.sessionStore != nil {
		rec, err := p.sessionStore.Get(ctx, previous)
		if err != nil {
			return "", common.SystemErrorFrom(err).
				WithOperation("RefreshSession").
				WithMessage("session store lookup failed")
		}
		if rec == nil || rec.Revoked {
			return "", common.NewSystemError("TOKEN_REVOKED", "session is no longer active")
		}
	}

	// S-4: rotate the session ID on refresh — a refreshed session must not
	// keep the identifier it was created with. The previous ID is revoked
	// (best effort) so a stolen pre-refresh token dies at the next refresh.
	st := &SessionToken{
		SessionID:    uuid.Must(uuid.NewV7()).String(),
		UserID:       info.UserID,
		IssuedAt:     info.IssuedAt,
		ExpiresAt:    info.ExpiresAt,
		CreatedAt:    info.CreatedAt,
		TokenVersion: info.TokenVersion,
	}
	token, refreshed, err := p.sessionSvc.Refresh(st)
	if err != nil {
		return "", err
	}

	if p.blocklist != nil && previous != "" && previous != refreshed.SessionID {
		if err := p.blocklist.Revoke(ctx, previous, info.UserID, info.ExpiresAt); err != nil {
			// Losing this revocation keeps the old token valid until its
			// absolute expiry — make that loud.
			p.blocklist.logger.Error("session rotation: failed to revoke previous sid",
				zap.String("previous_sid", previous), zap.Error(err))
		}
	}

	// Keep the positive store in sync: revoke the old record and create a
	// new one under the rotated session ID. Failing to record the new session
	// is fatal: the store is authoritative, so handing back a token with no
	// record would just produce a 401 on the next request.
	if p.sessionStore != nil {
		_ = p.sessionStore.Revoke(ctx, previous)
		if err := p.sessionStore.Create(ctx, &SessionRecord{
			SessionID:    refreshed.SessionID,
			UserID:       refreshed.UserID,
			TokenVersion: refreshed.TokenVersion,
			IssuedAt:     refreshed.IssuedAt,
			ExpiresAt:    refreshed.ExpiresAt,
			LastSeenAt:   time.Now().Unix(),
			Revoked:      false,
		}); err != nil {
			return "", common.SystemErrorFrom(err).
				WithOperation("RefreshSession").
				WithMessage("persist rotated session")
		}
	}

	// Remember the successor so an in-flight request still carrying the
	// previous token keeps working (and gets handed the current token).
	if previous != "" {
		p.pruneRotationsLocked()
		p.rotations[previous] = &rotationEntry{
			token: token,
			info: &abstract.SessionInfo{
				SessionID:    refreshed.SessionID,
				UserID:       refreshed.UserID,
				IssuedAt:     refreshed.IssuedAt,
				ExpiresAt:    refreshed.ExpiresAt,
				CreatedAt:    refreshed.CreatedAt,
				TokenVersion: refreshed.TokenVersion,
			},
			expiresAt: time.Now().Add(sessionRotationGrace),
		}
	}

	return token, nil
}

// pruneRotationsLocked drops expired grace entries. Callers must hold
// rotationMu.
func (p *credentialProvider) pruneRotationsLocked() {
	now := time.Now()
	for id, entry := range p.rotations {
		if now.After(entry.expiresAt) {
			delete(p.rotations, id)
		}
	}
}

// rotatedSuccessor returns the live successor of a session ID that was rotated
// out within the grace window. It lets a request that raced a sliding refresh
// validate instead of failing with TOKEN_REVOKED (which would clear the shared
// browser cookie and deauthenticate every tab).
func (p *credentialProvider) rotatedSuccessor(id string) *abstract.SessionInfo {
	if id == "" {
		return nil
	}
	p.rotationMu.Lock()
	defer p.rotationMu.Unlock()
	entry, ok := p.rotations[id]
	if !ok {
		return nil
	}
	if time.Now().After(entry.expiresAt) {
		delete(p.rotations, id)
		return nil
	}
	info := *entry.info
	return &info
}

func (p *credentialProvider) IssueResetToken(userID string) (string, error) {
	now := time.Now()
	exp := now.Add(5 * time.Minute).Unix()
	payload := fmt.Sprintf("%s:%d:%s", userID, exp, uuid.Must(uuid.NewV7()).String())
	mac := hmac.New(sha256.New, p.secret)
	mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:16])
	encoded := base64.RawURLEncoding.EncodeToString([]byte(payload))
	return encoded + "." + sig, nil
}

// parseResetToken verifies the HMAC and decodes the payload into its
// userID, nonce and expiry components.
func (p *credentialProvider) parseResetToken(tokenString string) (string, string, int64, error) {
	parts := strings.SplitN(tokenString, ".", 2)
	if len(parts) != 2 {
		return "", "", 0, common.NewSystemError("INVALID_TOKEN_FORMAT", "invalid token format")
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", "", 0, common.SystemErrorFrom(err).WithOperation("ValidateResetToken").WithMessage("invalid token payload")
	}

	sig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", "", 0, common.SystemErrorFrom(err).WithOperation("ValidateResetToken").WithMessage("invalid token signature")
	}

	mac := hmac.New(sha256.New, p.secret)
	mac.Write(payload)
	expected := mac.Sum(nil)[:16]
	if !hmac.Equal(sig, expected) {
		return "", "", 0, common.NewSystemError("INVALID_TOKEN_SIGNATURE", "invalid token signature")
	}

	fields := strings.SplitN(string(payload), ":", 3)
	if len(fields) != 3 {
		return "", "", 0, common.NewSystemError("INVALID_TOKEN_PAYLOAD", "invalid token payload")
	}

	exp, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return "", "", 0, common.SystemErrorFrom(err).WithOperation("ValidateResetToken").WithMessage("invalid token expiry")
	}

	if time.Now().Unix() > exp {
		return "", "", 0, common.NewSystemError("TOKEN_EXPIRED", "token expired")
	}

	return fields[0], fields[2], exp, nil
}

func (p *credentialProvider) ValidateResetToken(tokenString string) (string, error) {
	userID, nonce, _, err := p.parseResetToken(tokenString)
	if err != nil {
		return "", err
	}
	// S-13: reject already-consumed tokens early (best-effort; the
	// authoritative enforcement is the unique-index insert below).
	if p.blocklist.RevokedSafe(context.Background(), "reset:"+nonce) {
		return "", common.NewSystemError("TOKEN_ALREADY_USED", "reset token has already been used")
	}
	return userID, nil
}

// ConsumeResetToken marks a validated reset token as used (S-13). The
// `jti` unique index makes concurrent double-spend impossible: exactly one
// insert wins and the loser is rejected as a replay.
func (p *credentialProvider) ConsumeResetToken(ctx context.Context, tokenString string) error {
	if p.blocklist == nil {
		return nil
	}
	userID, nonce, exp, err := p.parseResetToken(tokenString)
	if err != nil {
		return err
	}
	jti := "reset:" + nonce
	row := model.SystemTokenBlocklist{Jti: jti, UserID: userID, Exp: exp}
	if _, err := p.blocklist.model.Create(ctx, model.NewSystemTokenBlocklist(row)); err != nil {
		if revoked, rerr := p.blocklist.Revoked(ctx, jti); rerr == nil && revoked {
			return common.NewSystemError("TOKEN_ALREADY_USED", "reset token has already been used")
		}
		return common.SystemErrorFrom(err).WithOperation("ConsumeResetToken").WithMessage("persist consumed reset token")
	}
	return nil
}
