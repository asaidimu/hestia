// Package workflowsruntime owns the Hermes workflow runtime lifecycle for
// Hestia (secure workflow runtime spec §3.1 — durable runtime and ownership).
//
// The holder is constructed during SystemModule.Setup (via
// ProviderSet.InitModels), started during SystemModule.Start, and shut down in
// SystemModule.Stop. Construction implicitly runs Hermes' Recover: the action
// log is scanned, terminal runs are recorded, and paused runs are staged as
// pending pauses (Hermes' docs/RECOVERY.md — the host never calls Recover
// itself). Start then re-registers persisted definitions in a deterministic
// order, which binds those pauses (first-match by pipeline ID), and fails
// closed if any pause remains unbound.
package workflowsruntime

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/persistence/base"

	"github.com/asaidimu/hestia/core/runtime/scheduler"

	"github.com/asaidimu/hermes/pkg/actionlog"
	hermesruntime "github.com/asaidimu/hermes/pkg/runtime"
	hermesstore "github.com/asaidimu/hermes/pkg/store"
	"go.uber.org/zap"
)

// Default collection names for the durable run log and per-run state stores.
const (
	DefaultActionLogCollection = "_pipeline_actionlog_"
	DefaultStateCollection     = "_pipeline_state_"
)

// Config carries the durability/retention knobs (Phase 1). Zero values keep
// Hermes' documented defaults; see runtime.WorkflowsRuntimeConfig for the
// per-field semantics.
type Config struct {
	ActionLogCollection  string
	StateCollection      string
	DefinitionPolicy     string
	StoreGrace           time.Duration
	RunHistoryTTL        time.Duration
	MaxLogAge            time.Duration
	EventTTL             time.Duration
	MaxStateBytes        int64
	MaxActiveRuns        int
	DisableFoldSnapshots bool
}

func (c *Config) fillDefaults() {
	if c.ActionLogCollection == "" {
		c.ActionLogCollection = DefaultActionLogCollection
	}
	if c.StateCollection == "" {
		c.StateCollection = DefaultStateCollection
	}
}

// Deps are the Hestia-owned dependencies the holder needs.
type Deps struct {
	Persist   base.Persistence
	Logger    *zap.Logger
	Scheduler *scheduler.Scheduler
}

// StartupRegistrar is implemented by the workflows service: it re-registers
// persisted definitions after the runtime is constructed. Registration is
// what binds Recover-staged pauses to their owning workflows — without it the
// pauses stay staged forever and the paused runs are invisible but unusable.
type StartupRegistrar interface {
	RebuildRegistrations(ctx context.Context) error
}

// RebuildStats records what the last Start's startup rebuild did.
type RebuildStats struct {
	StartedAt time.Time
	// RegisteredIDs lists definition IDs in the exact order they were
	// registered (sorted by definition ID — deterministic, see the
	// first-match pause-binding note below).
	RegisteredIDs []string
	FailedIDs     []string
	RebuildError  string
	// PendingPauses mirrors RuntimeHealth.PendingPauses at the end of Start:
	// Recover-staged pauses that no registration claimed.
	PendingPauses int
}

// Runtime is the DI-visible holder over the Hermes workflow runtime. Safe for
// concurrent use.
type Runtime struct {
	mu      sync.RWMutex
	started bool

	hermes    *hermesruntime.WorkflowRuntime
	cfg       Config
	deps      Deps
	log       *zap.Logger
	registrar StartupRegistrar
	stats     RebuildStats
	pools     *TierPools
}

// New builds the durable action log, the per-run state collection, and the
// Hermes runtime itself. Recover runs inside NewWorkflowRuntime when the
// action log implements RunEnumerator (actionlog.NewAnansiStore does), so by
// the time New returns, terminal runs are recorded and paused runs are staged.
func New(ctx context.Context, cfg Config, deps Deps) (*Runtime, error) {
	if deps.Persist == nil {
		return nil, fmt.Errorf("workflows runtime: persistence is required")
	}
	if deps.Logger == nil {
		deps.Logger = zap.NewNop()
	}
	cfg.fillDefaults()

	actionLog, err := actionlog.NewAnansiStore(ctx, deps.Persist, cfg.ActionLogCollection)
	if err != nil {
		return nil, fmt.Errorf("init hermes action log: %w", err)
	}

	stateModels, err := hermesstore.NewAnansiStateCollection(ctx, deps.Persist, cfg.StateCollection)
	if err != nil {
		return nil, fmt.Errorf("init hermes state collection: %w", err)
	}

	opts := hermesruntime.Options{
		StoreFactory: func() (hermesstore.Store, error) {
			return hermesstore.NewPersistentStore(stateModels, nil), nil
		},
		ActionLog: actionLog,
		Logger:    deps.Logger.Sugar(),

		DefinitionPolicy:     cfg.DefinitionPolicy,
		StoreGrace:           cfg.StoreGrace,
		RunHistoryTTL:        cfg.RunHistoryTTL,
		MaxLogAge:            cfg.MaxLogAge,
		EventTTL:             cfg.EventTTL,
		MaxStateBytes:        cfg.MaxStateBytes,
		MaxActiveRuns:        cfg.MaxActiveRuns,
		DisableFoldSnapshots: cfg.DisableFoldSnapshots,
	}
	if deps.Scheduler != nil {
		// Hermes calls Shutdown on the scheduler when the runtime stops.
		// Hestia's scheduler is owned by SystemModule.Stop, so the shim
		// deliberately does not stop it.
		opts.Scheduler = &hestiaScheduler{sched: deps.Scheduler}
	} // nil keeps Hermes' in-memory scheduler (no cron workflows).

	hermes := hermesruntime.NewWorkflowRuntime(opts)

	deps.Logger.Info("workflow runtime constructed",
		zap.String("action_log_collection", cfg.ActionLogCollection),
		zap.String("state_collection", cfg.StateCollection),
		zap.String("definition_policy", cfg.DefinitionPolicy),
	)

	return &Runtime{
		hermes: hermes,
		cfg:    cfg,
		deps:   deps,
		log:    deps.Logger,
		pools:  NewTierPools(nil),
	}, nil
}

// Pools exposes the per-tier reservation pools (spec §3.7 tier isolation).
func (r *Runtime) Pools() *TierPools {
	return r.pools
}

// SetRegistrar wires the workflows service used by Start to re-register
// persisted definitions. It must be called before Start.
func (r *Runtime) SetRegistrar(reg StartupRegistrar) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.registrar = reg
}

// Start re-registers persisted definitions (binding Recover-staged pauses via
// first-match pipeline-ID binding), then fails closed if any pause remains
// unbound — a paused run that cannot be re-armed is data stuck in the log
// with no owner. Per-definition rebuild failures are logged and surfaced
// through Health, but only unbound pauses fail the start.
func (r *Runtime) Start(ctx context.Context) error {
	r.mu.Lock()
	r.started = true
	reg := r.registrar
	r.mu.Unlock()

	startedAt := time.Now()
	var rebuildErr error
	if reg == nil {
		r.log.Warn("workflow runtime started without a startup registrar; persisted definitions were not re-registered and Recover-staged pauses cannot bind")
	} else if err := reg.RebuildRegistrations(ctx); err != nil {
		rebuildErr = err
		r.log.Error("workflow startup rebuild reported failures", zap.Error(err))
	}

	health := r.hermes.Health(ctx)

	// RecordRebuild (called by the registrar during RebuildRegistrations)
	// already stored the registered/failed lists; merge in the remaining
	// fields without clobbering them.
	r.mu.Lock()
	if r.stats.StartedAt.IsZero() {
		r.stats.StartedAt = startedAt
	}
	if rebuildErr != nil {
		r.stats.RebuildError = rebuildErr.Error()
	}
	r.stats.PendingPauses = health.PendingPauses
	stats := r.stats
	r.mu.Unlock()

	r.log.Info("workflow runtime started",
		zap.Int("registered_definitions", len(stats.RegisteredIDs)),
		zap.Int("failed_definitions", len(stats.FailedIDs)),
		zap.Int("pending_pauses", health.PendingPauses),
		zap.Int("paused_runs", health.PausedRuns),
	)

	if health.PendingPauses > 0 {
		return fmt.Errorf("workflow runtime: %d paused run(s) could not be re-armed after restart — their definitions failed to register or their pipeline IDs drifted (fail closed per spec §7)", health.PendingPauses)
	}
	return nil
}

// Shutdown stops the Hermes runtime (and through it the workflow-scoped
// resources). Hestia's own scheduler is NOT stopped here — SystemModule.Stop
// owns it.
func (r *Runtime) Shutdown(ctx context.Context) error {
	r.mu.Lock()
	r.started = false
	hermes := r.hermes
	r.mu.Unlock()

	if hermes == nil {
		return nil
	}
	return hermes.Shutdown(ctx)
}

// Hermes exposes the underlying runtime for the workflows service. It is
// non-nil from New onward; Start only performs the definition rebuild.
func (r *Runtime) Hermes() *hermesruntime.WorkflowRuntime {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.hermes
}

// Started reports whether Start has been called (and Shutdown not yet).
func (r *Runtime) Started() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.started
}

// RebuildStats returns a snapshot of the last Start's rebuild outcome.
func (r *Runtime) RebuildStats() RebuildStats {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.stats
}

// RecordRebuild is called by the startup registrar (the workflows service)
// to report which definitions registered and which failed. Start merges this
// into the stats snapshot it publishes.
func (r *Runtime) RecordRebuild(registeredIDs, failedIDs []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stats.RegisteredIDs = registeredIDs
	r.stats.FailedIDs = failedIDs
}

// HealthSnapshot is the Hestia-side projection of Hermes' runtime health.
// Hermes returns the snapshot by value but does not export the type name, so
// the holder copies the fields into this struct.
type HealthSnapshot struct {
	ActiveRuns     int
	PausedRuns     int
	PendingPauses  int
	CachedRunMetas int
	CachedOutcomes int
	LiveStores     int

	Uptime               time.Duration
	JanitorRunning       bool
	StoreGrace           time.Duration
	RunHistoryTTL        time.Duration
	MaxLogAge            time.Duration
	DefinitionPolicy     string
	FoldSnapshotsEnabled bool
	LogBackend           string
}

// Health returns the Hermes runtime snapshot alongside the Hestia rebuild
// stats. The backend usage query runs inside Hermes without its lock, so this
// never blocks dispatch (Hermes P4.6 discipline).
func (r *Runtime) Health(ctx context.Context) (HealthSnapshot, RebuildStats) {
	r.mu.RLock()
	stats := r.stats
	r.mu.RUnlock()

	h := r.hermes.Health(ctx) // type inferred; the type name is not importable
	return HealthSnapshot{
		ActiveRuns:           h.ActiveRuns,
		PausedRuns:           h.PausedRuns,
		PendingPauses:        h.PendingPauses,
		CachedRunMetas:       h.CachedRunMetas,
		CachedOutcomes:       h.CachedOutcomes,
		LiveStores:           h.LiveStores,
		Uptime:               h.Uptime,
		JanitorRunning:       h.JanitorRunning,
		StoreGrace:           h.StoreGrace,
		RunHistoryTTL:        h.RunHistoryTTL,
		MaxLogAge:            h.MaxLogAge,
		DefinitionPolicy:     h.DefinitionPolicy,
		FoldSnapshotsEnabled: h.FoldSnapshotsEnabled,
		LogBackend:           h.LogBackend,
	}, stats
}

// StorageUsage reports the durable action log footprint (UsageReporter
// capability). Diagnostics only — implementations may scan.
func (r *Runtime) StorageUsage(ctx context.Context) (actionlog.LogUsage, error) {
	return r.hermes.StorageUsage(ctx)
}

// hestiaScheduler adapts Hestia's scheduler to hermes' scheduler.Scheduler
// interface (Schedule/Cancel/Shutdown). It moved here from provider.go in
// Phase 1 together with the rest of the runtime construction.
type hestiaScheduler struct {
	sched *scheduler.Scheduler
}

func (h *hestiaScheduler) Schedule(id, cron string, callback func(ctx context.Context)) error {
	h.sched.Register(id, cron, func(ctx context.Context) error {
		callback(ctx)
		return nil
	})
	return nil
}

func (h *hestiaScheduler) Cancel(id string) error {
	h.sched.Remove(id)
	return nil
}

func (h *hestiaScheduler) Shutdown(ctx context.Context) error {
	// Hermes calls this when the workflow runtime shuts down, but Hestia's
	// scheduler is owned by SystemModule.Stop (it also runs non-workflow
	// jobs like notification cleanup), so the shim deliberately no-ops.
	return nil
}
