package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/system/auth"
	"go.uber.org/zap"
)

// newTrackingProvider builds a CredentialsProvider with an in-memory
// session store and optional concurrent limit.
func newTrackingProvider(maxConcurrent int) (abstract.CredentialsProvider, auth.SessionStore) {
	svc := auth.NewSessionService("test-session-secret")
	store := auth.NewMemorySessionStore(zap.NewNop())
	opts := []auth.CredentialsProviderOption{
		auth.WithSessionStore(store),
	}
	if maxConcurrent > 0 {
		opts = append(opts, auth.WithMaxConcurrentSessions(maxConcurrent))
	}
	prov := auth.NewCredentialsProvider(svc, "reset-secret", opts...)
	return prov, store
}

func TestCreateSession_TracksInStore(t *testing.T) {
	prov, store := newTrackingProvider(0)
	ctx := context.Background()

	token, info, err := prov.CreateSession("user-1", time.Hour)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if token == "" || info == nil || info.SessionID == "" {
		t.Fatal("expected non-empty token and session info")
	}

	rec, err := store.Get(ctx, info.SessionID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if rec == nil {
		t.Fatal("session was not recorded in the store")
	}
	if rec.UserID != "user-1" || rec.Revoked {
		t.Fatalf("unexpected record: %+v", rec)
	}

	// Validate should succeed and touch last_seen
	got, err := prov.ValidateSession(token)
	if err != nil {
		t.Fatalf("ValidateSession: %v", err)
	}
	if got.SessionID != info.SessionID {
		t.Fatalf("session id mismatch")
	}
}

func TestCreateSession_ConcurrentLimitEvictsOldest(t *testing.T) {
	const max = 2
	prov, store := newTrackingProvider(max)
	ctx := context.Background()

	var tokens []string
	var infos []*abstract.SessionInfo
	for i := 0; i < 3; i++ {
		// Small sleep so IssuedAt values differ and ordering is stable.
		time.Sleep(2 * time.Millisecond)
		tok, info, err := prov.CreateSession("user-limit", time.Hour)
		if err != nil {
			t.Fatalf("CreateSession %d: %v", i, err)
		}
		tokens = append(tokens, tok)
		infos = append(infos, info)
	}

	// Only max sessions should be active.
	n, err := store.CountActive(ctx, "user-limit")
	if err != nil {
		t.Fatalf("CountActive: %v", err)
	}
	if n != max {
		t.Fatalf("expected %d active sessions, got %d", max, n)
	}

	// The oldest token (tokens[0]) should now be rejected.
	if _, err := prov.ValidateSession(tokens[0]); err == nil {
		t.Fatal("expected oldest session to be revoked by concurrent limit")
	}

	// The two newest should still validate.
	for i := 1; i < 3; i++ {
		if _, err := prov.ValidateSession(tokens[i]); err != nil {
			t.Fatalf("token %d should still be valid: %v", i, err)
		}
	}
}

func TestRefreshSession_RotatesStoreRecord(t *testing.T) {
	prov, store := newTrackingProvider(0)
	ctx := context.Background()

	token, info, err := prov.CreateSession("user-rot", time.Hour)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	oldSID := info.SessionID

	newToken, err := prov.RefreshSession(info)
	if err != nil {
		t.Fatalf("RefreshSession: %v", err)
	}
	if newToken == "" || newToken == token {
		t.Fatal("expected a new token after refresh")
	}

	// Old record should be revoked.
	oldRec, _ := store.Get(ctx, oldSID)
	if oldRec == nil || !oldRec.Revoked {
		t.Fatalf("old session should be revoked in store, got %+v", oldRec)
	}

	// New token must validate.
	newInfo, err := prov.ValidateSession(newToken)
	if err != nil {
		t.Fatalf("ValidateSession after refresh: %v", err)
	}
	if newInfo.SessionID == oldSID {
		t.Fatal("session ID should have rotated")
	}

	newRec, _ := store.Get(ctx, newInfo.SessionID)
	if newRec == nil || newRec.Revoked {
		t.Fatalf("new session should be active in store, got %+v", newRec)
	}
}

func TestValidateSession_RejectsStoreRevoked(t *testing.T) {
	prov, store := newTrackingProvider(0)

	token, info, err := prov.CreateSession("user-rev", time.Hour)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	// Manually revoke in the store (simulates "revoke others" or admin action).
	if err := store.Revoke(context.Background(), info.SessionID); err != nil {
		t.Fatalf("Revoke: %v", err)
	}

	if _, err := prov.ValidateSession(token); err == nil {
		t.Fatal("expected validation to fail for store-revoked session")
	}
}

// A session store is authoritative: a signed token with no stored record
// (e.g. after a desktop restart with an ephemeral memory store) must be
// rejected instead of remaining valid until expiry.
func TestValidateSession_RejectsMissingStoreRecord(t *testing.T) {
	svc := auth.NewSessionService("test-session-secret")
	store := auth.NewMemorySessionStore(zap.NewNop())
	prov := auth.NewCredentialsProvider(svc, "reset-secret", auth.WithSessionStore(store))

	// Mint a token directly on the service so the store never sees it.
	token, _, err := svc.Create("user-ghost", time.Hour, 0)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, err := prov.ValidateSession(token); err == nil {
		t.Fatal("expected validation to fail for a token with no store record")
	}
}

// Refresh must not resurrect a session that has been revoked in the store.
func TestRefreshSession_RejectsRevokedStoreRecord(t *testing.T) {
	prov, store := newTrackingProvider(0)
	ctx := context.Background()

	token, info, err := prov.CreateSession("user-stale", time.Hour)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := store.Revoke(ctx, info.SessionID); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if _, err := prov.ValidateSession(token); err == nil {
		t.Fatal("expected validation to fail for store-revoked session")
	}
	if _, err := prov.RefreshSession(info); err == nil {
		t.Fatal("expected refresh to fail for store-revoked session")
	}
}

func TestUnlimitedConcurrent_WhenMaxZero(t *testing.T) {
	prov, store := newTrackingProvider(0) // unlimited
	ctx := context.Background()

	for i := 0; i < 5; i++ {
		if _, _, err := prov.CreateSession("user-unlim", time.Hour); err != nil {
			t.Fatalf("CreateSession %d: %v", i, err)
		}
	}
	n, _ := store.CountActive(ctx, "user-unlim")
	if n != 5 {
		t.Fatalf("expected 5 concurrent sessions when unlimited, got %d", n)
	}
}
