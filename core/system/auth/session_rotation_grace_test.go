package auth_test

import (
	"context"
	"testing"
	"time"
)

// A sliding refresh rotates the session ID. Requests that were already in
// flight (another tab, or another request of the same tab) still carry the
// previous cookie; they must keep validating for a short grace window instead
// of failing with TOKEN_REVOKED, which would clear the shared browser cookie.
func TestValidateSession_AcceptsRotatedPredecessorDuringGrace(t *testing.T) {
	prov, _ := newTrackingProvider(0)

	oldToken, oldInfo, err := prov.CreateSession("user-grace", time.Hour)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	newToken, err := prov.RefreshSession(oldInfo)
	if err != nil {
		t.Fatalf("RefreshSession: %v", err)
	}
	successor, err := prov.ValidateSession(newToken)
	if err != nil {
		t.Fatalf("ValidateSession(successor): %v", err)
	}

	got, err := prov.ValidateSession(oldToken)
	if err != nil {
		t.Fatalf("predecessor token must validate during the rotation grace window: %v", err)
	}
	if got.SessionID != successor.SessionID {
		t.Fatalf("predecessor must resolve to the live successor: got %q want %q", got.SessionID, successor.SessionID)
	}
	if got.UserID != oldInfo.UserID {
		t.Fatalf("user mismatch: %q", got.UserID)
	}
}

// Two tabs refreshing the same session concurrently must converge on one
// successor: both callers get the same token and the store keeps a single
// active session instead of leaking an unmintable one.
func TestRefreshSession_ConcurrentRefreshIsIdempotent(t *testing.T) {
	prov, store := newTrackingProvider(0)
	ctx := context.Background()

	_, info, err := prov.CreateSession("user-concurrent", time.Hour)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	first, err := prov.RefreshSession(info)
	if err != nil {
		t.Fatalf("first RefreshSession: %v", err)
	}
	second, err := prov.RefreshSession(info)
	if err != nil {
		t.Fatalf("second RefreshSession: %v", err)
	}
	if first != second {
		t.Fatal("concurrent refresh minted two different tokens for one session")
	}

	active, err := store.CountActive(ctx, "user-concurrent")
	if err != nil {
		t.Fatalf("CountActive: %v", err)
	}
	if active != 1 {
		t.Fatalf("expected exactly one active session after concurrent refresh, got %d", active)
	}
}

// The grace window must not resurrect a session that was logged out after the
// rotation: the successor's liveness is re-checked.
func TestValidateSession_RotatedPredecessorDiesAfterSuccessorRevoked(t *testing.T) {
	prov, store := newTrackingProvider(0)
	ctx := context.Background()

	oldToken, oldInfo, err := prov.CreateSession("user-revoked", time.Hour)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	newToken, err := prov.RefreshSession(oldInfo)
	if err != nil {
		t.Fatalf("RefreshSession: %v", err)
	}
	successor, err := prov.ValidateSession(newToken)
	if err != nil {
		t.Fatalf("ValidateSession(successor): %v", err)
	}
	if err := store.Revoke(ctx, successor.SessionID); err != nil {
		t.Fatalf("Revoke: %v", err)
	}

	if _, err := prov.ValidateSession(oldToken); err == nil {
		t.Fatal("predecessor token must not validate once the successor was revoked")
	}
}
