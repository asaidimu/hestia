package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/asaidimu/hestia/core/system/auth"
	"go.uber.org/zap"
)

func TestMemorySessionStore_CreateListRevoke(t *testing.T) {
	store := auth.NewMemorySessionStore(zap.NewNop())
	ctx := context.Background()
	now := time.Now().Unix()

	rec1 := &auth.SessionRecord{
		SessionID:    "sid-1",
		UserID:       "user-a",
		TokenVersion: 1,
		IssuedAt:     now,
		ExpiresAt:    now + 3600,
		LastSeenAt:   now,
	}
	rec2 := &auth.SessionRecord{
		SessionID:    "sid-2",
		UserID:       "user-a",
		TokenVersion: 1,
		IssuedAt:     now + 1,
		ExpiresAt:    now + 3600,
		LastSeenAt:   now + 1,
	}
	recOther := &auth.SessionRecord{
		SessionID:    "sid-other",
		UserID:       "user-b",
		TokenVersion: 0,
		IssuedAt:     now,
		ExpiresAt:    now + 3600,
		LastSeenAt:   now,
	}

	if err := store.Create(ctx, rec1); err != nil {
		t.Fatalf("Create rec1: %v", err)
	}
	if err := store.Create(ctx, rec2); err != nil {
		t.Fatalf("Create rec2: %v", err)
	}
	if err := store.Create(ctx, recOther); err != nil {
		t.Fatalf("Create recOther: %v", err)
	}

	// List active for user-a
	list, err := store.ListByUser(ctx, "user-a", false)
	if err != nil {
		t.Fatalf("ListByUser: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("expected 2 active sessions for user-a, got %d", len(list))
	}

	// Count
	n, err := store.CountActive(ctx, "user-a")
	if err != nil || n != 2 {
		t.Fatalf("CountActive = %d, %v; want 2", n, err)
	}

	// Revoke one
	if err := store.Revoke(ctx, "sid-1"); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	list, _ = store.ListByUser(ctx, "user-a", false)
	if len(list) != 1 {
		t.Fatalf("after revoke expected 1 active, got %d", len(list))
	}
	listAll, _ := store.ListByUser(ctx, "user-a", true)
	if len(listAll) != 2 {
		t.Fatalf("includeRevoked should still show 2, got %d", len(listAll))
	}

	// Revoke others (keep sid-2)
	revoked, err := store.RevokeAllForUser(ctx, "user-a", "sid-2")
	if err != nil {
		t.Fatalf("RevokeAllForUser: %v", err)
	}
	// sid-1 was already revoked, so revoked count may be 0
	_ = revoked
	list, _ = store.ListByUser(ctx, "user-a", false)
	if len(list) != 1 || list[0].SessionID != "sid-2" {
		t.Fatalf("expected only sid-2 active, got %+v", list)
	}

	// user-b untouched
	listB, _ := store.ListByUser(ctx, "user-b", false)
	if len(listB) != 1 {
		t.Fatalf("user-b should still have 1 session, got %d", len(listB))
	}
}

func TestMemorySessionStore_PruneExpired(t *testing.T) {
	store := auth.NewMemorySessionStore(zap.NewNop())
	ctx := context.Background()
	now := time.Now().Unix()

	_ = store.Create(ctx, &auth.SessionRecord{
		SessionID: "expired",
		UserID:    "u1",
		IssuedAt:  now - 7200,
		ExpiresAt: now - 3600,
		LastSeenAt: now - 7200,
	})
	_ = store.Create(ctx, &auth.SessionRecord{
		SessionID: "live",
		UserID:    "u1",
		IssuedAt:  now,
		ExpiresAt: now + 3600,
		LastSeenAt: now,
	})

	removed, err := store.Prune(ctx, 100)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if removed != 1 {
		t.Fatalf("expected 1 pruned, got %d", removed)
	}
	list, _ := store.ListByUser(ctx, "u1", true)
	if len(list) != 1 || list[0].SessionID != "live" {
		t.Fatalf("only live session should remain, got %+v", list)
	}
}

func TestMemorySessionStore_IdempotentCreate(t *testing.T) {
	store := auth.NewMemorySessionStore(zap.NewNop())
	ctx := context.Background()
	now := time.Now().Unix()
	rec := &auth.SessionRecord{
		SessionID: "sid-dup",
		UserID:    "u",
		IssuedAt:  now,
		ExpiresAt: now + 60,
		LastSeenAt: now,
	}
	if err := store.Create(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if err := store.Create(ctx, rec); err != nil {
		t.Fatalf("second Create should be idempotent: %v", err)
	}
	n, _ := store.CountActive(ctx, "u")
	if n != 1 {
		t.Fatalf("expected 1, got %d", n)
	}
}
