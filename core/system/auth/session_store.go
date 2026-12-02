package auth

import (
	"context"
	"sync"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"go.uber.org/zap"
)

// SessionRecord is the positive record of an active (or recently revoked)
// session. Unlike the token blocklist (negative list), this table is the
// source of truth for "which sessions does this user currently have".
type SessionRecord struct {
	SessionID    string
	UserID       string
	TokenVersion int
	IssuedAt     int64
	ExpiresAt    int64
	LastSeenAt   int64
	IP           string
	UserAgent    string
	DeviceLabel  string
	Revoked      bool
}

// SessionStore tracks active sessions so the system can enforce concurrent
// limits, list sessions, and selectively revoke them. The hot validation
// path still relies on the signed token + blocklist; this store is the
// management and policy layer required for ERP-grade session control.
type SessionStore interface {
	// Create records a newly minted session. Callers must have already
	// enforced any concurrent-session policy.
	Create(ctx context.Context, rec *SessionRecord) error

	// Get returns the record for a session ID, or nil if unknown.
	Get(ctx context.Context, sessionID string) (*SessionRecord, error)

	// ListByUser returns non-expired sessions for the user. When
	// includeRevoked is false only active (Revoked == false) rows are
	// returned.
	ListByUser(ctx context.Context, userID string, includeRevoked bool) ([]*SessionRecord, error)

	// CountActive returns the number of non-revoked, non-expired sessions
	// for the user. Used to enforce MaxConcurrent.
	CountActive(ctx context.Context, userID string) (int, error)

	// Touch updates last_seen_at. Best-effort; errors are logged, not
	// returned to the hot path.
	Touch(ctx context.Context, sessionID string, at int64) error

	// Revoke marks a single session as revoked. Idempotent.
	Revoke(ctx context.Context, sessionID string) error

	// RevokeAllForUser marks every active session for the user as revoked.
	// When exceptSessionID is non-empty that session is left alone
	// (used by "revoke others").
	RevokeAllForUser(ctx context.Context, userID, exceptSessionID string) (int, error)

	// Prune removes expired rows (both active and revoked) up to a limit.
	// Called opportunistically.
	Prune(ctx context.Context, limit int) (int, error)
}

// ---------------------------------------------------------------------------
// In-memory implementation — used by unit tests and as a reference.
// Production deployments should use a persistence-backed store once the
// _sessions_ schema has been code-generated and migrated.
// ---------------------------------------------------------------------------

// MemorySessionStore is a concurrency-safe in-memory SessionStore.
type MemorySessionStore struct {
	mu      sync.RWMutex
	byID    map[string]*SessionRecord
	byUser  map[string]map[string]struct{} // userID -> set of sessionIDs
	logger  *zap.Logger
}

// NewMemorySessionStore creates an empty in-memory store.
func NewMemorySessionStore(logger *zap.Logger) *MemorySessionStore {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &MemorySessionStore{
		byID:   make(map[string]*SessionRecord),
		byUser: make(map[string]map[string]struct{}),
		logger: logger,
	}
}

func (s *MemorySessionStore) Create(ctx context.Context, rec *SessionRecord) error {
	if rec == nil || rec.SessionID == "" || rec.UserID == "" {
		return common.NewSystemError("INVALID_SESSION", "session_id and user_id are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.byID[rec.SessionID]; exists {
		// Idempotent create — treat as success (matches blocklist behaviour).
		return nil
	}
	cp := *rec
	s.byID[rec.SessionID] = &cp
	if s.byUser[rec.UserID] == nil {
		s.byUser[rec.UserID] = make(map[string]struct{})
	}
	s.byUser[rec.UserID][rec.SessionID] = struct{}{}
	return nil
}

func (s *MemorySessionStore) Get(ctx context.Context, sessionID string) (*SessionRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.byID[sessionID]
	if !ok {
		return nil, nil
	}
	cp := *rec
	return &cp, nil
}

func (s *MemorySessionStore) ListByUser(ctx context.Context, userID string, includeRevoked bool) ([]*SessionRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := time.Now().Unix()
	ids := s.byUser[userID]
	out := make([]*SessionRecord, 0, len(ids))
	for sid := range ids {
		rec := s.byID[sid]
		if rec == nil {
			continue
		}
		if rec.ExpiresAt <= now {
			continue
		}
		if !includeRevoked && rec.Revoked {
			continue
		}
		cp := *rec
		out = append(out, &cp)
	}
	return out, nil
}

func (s *MemorySessionStore) CountActive(ctx context.Context, userID string) (int, error) {
	list, err := s.ListByUser(ctx, userID, false)
	if err != nil {
		return 0, err
	}
	return len(list), nil
}

func (s *MemorySessionStore) Touch(ctx context.Context, sessionID string, at int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec, ok := s.byID[sessionID]; ok && !rec.Revoked {
		rec.LastSeenAt = at
	}
	return nil
}

func (s *MemorySessionStore) Revoke(ctx context.Context, sessionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec, ok := s.byID[sessionID]; ok {
		rec.Revoked = true
	}
	return nil
}

func (s *MemorySessionStore) RevokeAllForUser(ctx context.Context, userID, exceptSessionID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	n := 0
	for sid := range s.byUser[userID] {
		if sid == exceptSessionID {
			continue
		}
		rec := s.byID[sid]
		if rec == nil || rec.Revoked || rec.ExpiresAt <= now {
			continue
		}
		rec.Revoked = true
		n++
	}
	return n, nil
}

func (s *MemorySessionStore) Prune(ctx context.Context, limit int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	removed := 0
	for sid, rec := range s.byID {
		if removed >= limit {
			break
		}
		if rec.ExpiresAt > now {
			continue
		}
		delete(s.byID, sid)
		if set := s.byUser[rec.UserID]; set != nil {
			delete(set, sid)
			if len(set) == 0 {
				delete(s.byUser, rec.UserID)
			}
		}
		removed++
	}
	return removed, nil
}

// Ensure MemorySessionStore satisfies the interface.
var _ SessionStore = (*MemorySessionStore)(nil)
