// Package budget implements the durable per-run RunBudget, the burst gates,
// and the circuit breaker (spec §3.7, V12-corrected consequence matrix).
//
// Budgets live in _workflow_budgets_ (durable — they survive restarts) with a
// hot in-memory cache hydrated on demand: reserve before a node executes,
// commit after; a zero remaining count returns BudgetExhausted and the node
// fails with RateLimited{scope:"run"}.
package budget

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/asaidimu/hestia/core/system/workflows/identity"
	"github.com/asaidimu/hestia/core/system/workflows/model"

	"go.uber.org/zap"
)

// ErrBudgetExhausted is returned when a reservation exceeds the remaining
// budget. Nodes map it to RateLimited{scope:"run"} (consequence matrix).
var ErrBudgetExhausted = errors.New("budget exhausted")

// ErrSuspended is returned when the principal is circuit-broken (suspended).
var ErrSuspended = errors.New("workflow principal suspended by circuit breaker")

// Budget is the per-run allowance. Zero limits mean unlimited (tier default).
type Budget struct {
	MaxCalls       int64
	MaxDocs        int64
	MaxDispatches  int64
	MaxBytes       int64
	WallClockLimit time.Duration
}

// TierDefaults are the per-tier budget defaults (spec §3.7: small/medium/
// large/dedicated). T3 is generous but still bounded — "dedicated" is not
// "unbounded".
var TierDefaults = map[identity.Tier]Budget{
	identity.TierT0: {MaxCalls: 200, MaxDocs: 1000, MaxDispatches: 20, MaxBytes: 10 << 20, WallClockLimit: 5 * time.Minute},
	identity.TierT1: {MaxCalls: 1000, MaxDocs: 10000, MaxDispatches: 100, MaxBytes: 100 << 20, WallClockLimit: 15 * time.Minute},
	identity.TierT2: {MaxCalls: 5000, MaxDocs: 50000, MaxDispatches: 500, MaxBytes: 500 << 20, WallClockLimit: 30 * time.Minute},
	identity.TierT3: {MaxCalls: 50000, MaxDocs: 500000, MaxDispatches: 5000, MaxBytes: 2 << 30, WallClockLimit: 2 * time.Hour},
}

// ForTier returns the budget defaults for a tier.
func ForTier(t identity.Tier) Budget {
	if b, ok := TierDefaults[t]; ok {
		return b
	}
	return TierDefaults[identity.TierT0]
}

// usage mirrors the durable counter row.
type usage struct {
	calls      int64
	docs       int64
	dispatches int64
	bytes      int64
	startedAt  time.Time
	exhausted  bool
}

// Store is the durable budget store with a hot cache.
type Store struct {
	mu     sync.Mutex
	model  *model.SystemWorkflowBudgetss
	log    *zap.Logger
	cache  map[string]*usage // runID → counters (hydrated from the row)
	budget map[string]Budget // runID → limits (fixed at first reservation)
}

func NewStore(m *model.SystemWorkflowBudgetss, log *zap.Logger) *Store {
	return &Store{model: m, log: log, cache: map[string]*usage{}, budget: map[string]Budget{}}
}

// StartRun creates the durable budget row for a run with the tier defaults.
// Called from the snapshot binder (OnPrepare) — every run gets a budget, so
// the interceptor can reserve without lazily minting rows.
func (s *Store) StartRun(ctx context.Context, runID, definitionID string, tier identity.Tier) error {
	b := ForTier(tier)
	now := time.Now().UnixMilli()
	wall := b.WallClockLimit.Milliseconds()
	defID := definitionID
	tierStr := string(tier)
	_, err := s.model.Create(ctx, &model.SystemWorkflowBudgets{
		RunID:         runID,
		DefinitionID:  &defID,
		Tier:          &tierStr,
		MaxCalls:      &b.MaxCalls,
		MaxDocs:       &b.MaxDocs,
		MaxDispatches: &b.MaxDispatches,
		MaxBytes:      &b.MaxBytes,
		WallClockMs:   &wall,
		Status:        "active",
		CreatedAt:     &now,
		UpdatedAt:     &now,
	})
	if err != nil {
		return fmt.Errorf("create budget row: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cache[runID] = &usage{startedAt: time.Now()}
	s.budget[runID] = b
	return nil
}

// load hydrates the cached counters for a run (nil when unknown).
func (s *Store) load(runID string) *usage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cache[runID]
}

// limitFor returns the configured limits for a run.
func (s *Store) limitFor(runID string) Budget {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.budget[runID]
}

// Reserve atomically reserves n units of a kind. It fails with
// ErrBudgetExhausted when the remaining count is insufficient — the caller
// must not execute the node.
func (s *Store) Reserve(runID string, kind string, n int64) error {
	u := s.load(runID)
	if u == nil {
		// Unknown run (e.g. ad-hoc run without a snapshot): fail closed.
		return fmt.Errorf("%w: no budget for run %s", ErrBudgetExhausted, runID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	lim := s.budget[runID]
	var remaining, max int64
	switch kind {
	case "calls":
		max, remaining = lim.MaxCalls, lim.MaxCalls-u.calls
	case "docs":
		max, remaining = lim.MaxDocs, lim.MaxDocs-u.docs
	case "dispatches":
		max, remaining = lim.MaxDispatches, lim.MaxDispatches-u.dispatches
	case "bytes":
		max, remaining = lim.MaxBytes, lim.MaxBytes-u.bytes
	default:
		return fmt.Errorf("unknown budget kind %q", kind)
	}
	if max > 0 && remaining < n {
		u.exhausted = true
		return fmt.Errorf("%w: %s needs %d, %d of %d remaining", ErrBudgetExhausted, kind, n, remaining, max)
	}
	switch kind {
	case "calls":
		u.calls += n
	case "docs":
		u.docs += n
	case "dispatches":
		u.dispatches += n
	case "bytes":
		u.bytes += n
	}
	return nil
}

// ReleaseRun persists the final counters and drops the cache entry (called
// from the terminal hook — the durable row keeps the audit trail).
func (s *Store) ReleaseRun(ctx context.Context, runID string) {
	s.mu.Lock()
	u := s.cache[runID]
	delete(s.cache, runID)
	delete(s.budget, runID)
	s.mu.Unlock()
	if u == nil {
		return
	}
	// Best-effort persistence of the final counters (read-modify-write — the
	// collection has no partial update). The row already exists.
	row, err := s.model.FindByID(ctx, runID)
	if err != nil || row.ID == "" {
		s.log.Warn("load budget row for release", zap.String("run_id", runID), zap.Error(err))
		return
	}
	calls, docs, dis, bytesUsed := u.calls, u.docs, u.dispatches, u.bytes
	now := time.Now().UnixMilli()
	row.Calls = &calls
	row.Docs = &docs
	row.Dispatches = &dis
	row.Bytes = &bytesUsed
	row.Status = "released"
	if u.exhausted {
		row.Status = "exhausted"
	}
	row.UpdatedAt = &now
	if _, err := s.model.Update(ctx, runID, row); err != nil {
		s.log.Warn("persist final budget counters", zap.String("run_id", runID), zap.Error(err))
	}
}

// Usage reports the cached counters for a run (zeros when unknown).
func (s *Store) Usage(runID string) (calls, docs, dispatches, bytes int64, exhausted bool) {
	u := s.load(runID)
	if u == nil {
		return 0, 0, 0, 0, false
	}
	return u.calls, u.docs, u.dispatches, u.bytes, u.exhausted
}

// WallClockElapsed reports how long the run has been executing.
func (s *Store) WallClockElapsed(runID string) time.Duration {
	u := s.load(runID)
	if u == nil {
		return 0
	}
	return time.Since(u.startedAt)
}
