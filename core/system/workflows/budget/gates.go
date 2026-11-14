package budget

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/query"
	"github.com/asaidimu/hestia/core/runtime/ratestore"
	"github.com/asaidimu/hestia/core/system/workflows/identity"
	"github.com/asaidimu/hestia/core/system/workflows/model"

	"go.uber.org/zap"
)

// GatesConfig configures the per-workflow burst gate and the circuit breaker.
type GatesConfig struct {
	// BurstPerMinute is the token-bucket burst size for workflow run starts.
	BurstPerMinute int64
	// SustainedLimit is the rolling per-workflow run count that, when
	// exceeded, counts as a violation feeding the circuit breaker.
	SustainedLimit int64
	// BreakerThreshold is the violation count that trips the breaker and
	// suspends the principal.
	BreakerThreshold int64
	// BreakerWindow is the sliding window violations are counted in.
	BreakerWindow time.Duration
}

// DefaultGates returns the default gate configuration.
func DefaultGates() GatesConfig {
	return GatesConfig{
		BurstPerMinute:   60,
		SustainedLimit:   240,
		BreakerThreshold: 5,
		BreakerWindow:    10 * time.Minute,
	}
}

// Gates implements the per-workflow consequence matrix (V12-corrected):
//
//   - per-run budget        → node fails RateLimited{scope:"run"} (budget.Store)
//   - per-workflow burst    → Run/EmitEvent rejects new starts (ratestore)
//   - sustained abuse       → circuit breaker suspends the principal and
//     notifies the owner (durable — survives restart)
//   - per-tenant aggregate  → fail-closed node gate (TenantGate)
//   - global                → Options.MaxActiveRuns (Hermes, unchanged)
type Gates struct {
	mu       sync.Mutex
	rates    *ratestore.InMemoryStore
	counters *model.SystemWorkflowQuotaCounterss
	log      *zap.Logger
	cfg      GatesConfig

	// notified marks principals already notified for the current suspension
	// window (notification fires once per trip, not per violation).
	notified map[string]time.Time
}

func NewGates(rates *ratestore.InMemoryStore, counters *model.SystemWorkflowQuotaCounterss, log *zap.Logger, cfg GatesConfig) *Gates {
	if cfg.BreakerThreshold <= 0 {
		cfg = DefaultGates()
	}
	return &Gates{
		rates:    rates,
		counters: counters,
		log:      log,
		cfg:      cfg,
		notified: map[string]time.Time{},
	}
}

// AllowStart applies the per-workflow burst gate to a new run start. Returns
// an error when the burst bucket is empty (reject the start — consequence
// matrix row 2).
func (g *Gates) AllowStart(ctx context.Context, definitionID string) error {
	if g.rates == nil {
		return nil
	}
	key := fmt.Sprintf("workflow:%s:burst", definitionID)
	_, ok, err := g.rates.CheckAndConsume(ctx, key, g.cfg.BurstPerMinute, g.cfg.BurstPerMinute/60+1, time.Minute)
	if err != nil {
		// A rate-store failure must not open the floodgates — fail closed.
		return fmt.Errorf("burst gate unavailable: %w", err)
	}
	if !ok {
		return fmt.Errorf("workflow %s exceeded its burst limit (%d/min)", definitionID, g.cfg.BurstPerMinute)
	}
	return nil
}

// RecordViolation bumps the durable violation counter for a workflow. When
// the breaker threshold is reached it reports tripped=true: the CALLER then
// suspends the principal (durable status survives restart) and notifies the
// owner — the suspension write needs the principal model, which lives one
// import level up.
func (g *Gates) RecordViolation(ctx context.Context, definitionID, reason string) (tripped bool) {
	g.mu.Lock()
	defer g.mu.Unlock()

	violations := g.bumpCounter(ctx, "workflow", definitionID, 1)
	if violations < g.cfg.BreakerThreshold {
		return false
	}
	g.log.Warn("circuit breaker threshold reached",
		zap.String("definition_id", definitionID),
		zap.Int64("violations", violations),
		zap.String("reason", reason))
	return true
}

// IsSuspended reports the durable suspension state for a principal (the
// principal status row is the source of truth — suspension survives restart).
func (g *Gates) IsSuspended(status identity.PrincipalStatus) bool {
	return status == identity.StatusSuspended || status == identity.StatusRevoked
}

// Reset clears the violation counter after an operator resumes a principal.
func (g *Gates) Reset(ctx context.Context, definitionID string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.bumpCounter(ctx, "workflow", definitionID, 0)
	delete(g.notified, definitionID)
}

// bumpCounter reads, adds, and persists the violation counter. add=0 resets.
// Caller must hold g.mu.
func (g *Gates) bumpCounter(ctx context.Context, scope, key string, add int64) int64 {
	if g.counters == nil {
		return add
	}
	q := query.NewQueryBuilder().Where("scope").Eq(scope).Where("key").Eq(key).Build()
	rows, err := g.counters.Read(ctx, &q)
	if err != nil {
		g.log.Warn("read quota counter", zap.String("key", key), zap.Error(err))
		return add
	}
	now := time.Now().UnixMilli()
	if len(rows) == 0 {
		if add == 0 {
			return 0
		}
		if _, err := g.counters.Create(ctx, &model.SystemWorkflowQuotaCounters{
			Scope: scope, Key: key, Count: &add, Violations: &add, UpdatedAt: &now,
		}); err != nil {
			g.log.Warn("create quota counter", zap.String("key", key), zap.Error(err))
		}
		return add
	}
	row := rows[0]
	total := derefInt64(row.Count) + add
	if add == 0 {
		total = 0
	}
	row.Count = &total
	row.Violations = &total
	row.UpdatedAt = &now
	if _, err := g.counters.Update(ctx, row.ID, row); err != nil {
		g.log.Warn("update quota counter", zap.String("key", key), zap.Error(err))
	}
	return total
}

func derefInt64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// TenantGate is the per-tenant aggregate fail-closed node gate (consequence
// matrix row 4). A small rolling counter keyed per tenant.
type TenantGate struct {
	rates *ratestore.InMemoryStore
	limit int64
}

func NewTenantGate(rates *ratestore.InMemoryStore, limit int64) *TenantGate {
	return &TenantGate{rates: rates, limit: limit}
}

// AllowNode rejects node execution when the tenant's aggregate node-call rate
// is exhausted (fail closed — in-flight runs are NOT paused; that needs an
// upstream Hermes API, tracked as the spec's open question).
func (t *TenantGate) AllowNode(ctx context.Context, tenantID string) error {
	if t.rates == nil || t.limit <= 0 {
		return nil
	}
	key := fmt.Sprintf("workflow:tenant:%s:nodes", tenantID)
	_, ok, err := t.rates.CheckAndConsume(ctx, key, t.limit, t.limit/60+1, time.Minute)
	if err != nil {
		return fmt.Errorf("tenant gate unavailable: %w", err)
	}
	if !ok {
		return fmt.Errorf("tenant %s node-call gate exhausted", tenantID)
	}
	return nil
}

// AllowEmit is the coarse event-scoped emit gate for untargeted bus events
// ( EmitEvent has no single owning workflow; the per-workflow burst gate
// runs per matched workflow at arm time in the OnPrepare hook).
func (g *Gates) AllowEmit(ctx context.Context, eventType string) (allowed bool, err error) {
	if g.rates == nil {
		return true, nil
	}
	key := fmt.Sprintf("workflow:emit:%s", eventType)
	_, ok, err := g.rates.CheckAndConsume(ctx, key, g.cfg.BurstPerMinute*4, g.cfg.BurstPerMinute/15+1, time.Minute)
	if err != nil {
		return false, fmt.Errorf("emit gate unavailable: %w", err)
	}
	return ok, nil
}

// AllowStartAtPrepare is the per-workflow burst gate applied at arm time
// (OnPrepare) — rejecting a start here aborts the run before any node runs.
func (g *Gates) AllowStartAtPrepare(ctx context.Context, definitionID string) error {
	return g.AllowStart(ctx, definitionID)
}
