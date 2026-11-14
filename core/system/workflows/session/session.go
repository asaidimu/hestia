// Package session resolves and freezes the runtime principal for each
// workflow run (spec Phase 3). Hermes mints the run ID internally, so the
// snapshot is bound in OnPrepare — the first point where the run ID is known
// and execution can still be aborted: the ephemeral trigger token moves from
// the event payload into the durable snapshot row and is stripped from run
// state, so node code can never read it.
package session

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/document"
	"github.com/asaidimu/hestia/core/system/workflows/budget"
	"github.com/asaidimu/hestia/core/system/workflows/identity"
	"github.com/asaidimu/hestia/core/system/workflows/model"

	hermesruntime "github.com/asaidimu/hermes/pkg/runtime"
	"go.uber.org/zap"
)

// TriggerTokenKey is the event-payload key carrying the ephemeral trigger
// token. OnPrepare moves it into the snapshot row and deletes it from the
// run's state store.
const TriggerTokenKey = "_workflow_trigger_token"

// InvocationMode records how the run's identity was derived.
type InvocationMode string

const (
	// ModeClient: cron/internal trigger — client credentials. Effective caps
	// are manifest ∩ workflow grants.
	ModeClient InvocationMode = "client"
	// ModeOnBehalfOf: a user triggered the run; caps are additionally
	// intersected with the invoker's grants.
	ModeOnBehalfOf InvocationMode = "on_behalf_of"
	// ModeAdhoc: ad-hoc run (no registered workflow) — no principal, no
	// capabilities. hestia.* nodes fail closed.
	ModeAdhoc InvocationMode = "adhoc"
)

// RuntimePrincipal is the frozen execution identity of one run.
type RuntimePrincipal struct {
	RunID        string
	DefinitionID string
	WorkflowID   string
	PrincipalID  string
	OwnerID      string
	TenantID     string
	InvokerID    string
	Mode         InvocationMode
	Tier         identity.Tier
	ManifestHash string
	Capabilities []string
	TriggerToken string
	ActorID      string // "workflow:<definitionID>" — audit actor
}

// GrantSource supplies the currently-approved capability tokens for a
// definition (the workflow grants — the latest approved manifest version).
type GrantSource func(ctx context.Context, definitionID string) (approvedTokens []string, approvedHash string, err error)

// InvokerSource resolves an invoker's capability tokens at trigger time
// (on-behalf-of intersection).
type InvokerSource func(ctx context.Context, invokerID string) []string

// Resolver resolves principals at trigger time and persists snapshots.
type Resolver struct {
	defs       *model.SystemWorkflowDefinitions
	manifests  *model.SystemWorkflowManifestss
	principals *model.SystemWorkflowPrincipalss
	snapshots  *model.SystemWorkflowRunSnapshotss
	grants     GrantSource
	invokers   InvokerSource
	log        *zap.Logger
}

func NewResolver(defs *model.SystemWorkflowDefinitions, manifests *model.SystemWorkflowManifestss, principals *model.SystemWorkflowPrincipalss, snapshots *model.SystemWorkflowRunSnapshotss, grants GrantSource, invokers InvokerSource, log *zap.Logger) *Resolver {
	return &Resolver{defs: defs, manifests: manifests, principals: principals, snapshots: snapshots, grants: grants, invokers: invokers, log: log}
}

// ResolveForWorkflow builds the principal for a registered workflow at
// trigger time. Status is checked here AND re-checked at resume time — a
// principal suspended between trigger and prepare still refuses to arm.
func (r *Resolver) ResolveForWorkflow(ctx context.Context, definitionID, invokerID string, triggerToken string) (*RuntimePrincipal, error) {
	def, err := r.defs.GetDefinition(ctx, definitionID)
	if err != nil {
		return nil, err
	}
	if def == nil {
		return nil, fmt.Errorf("workflow definition %q not found", definitionID)
	}
	principal, err := r.principals.GetPrincipalByDefinition(ctx, definitionID)
	if err != nil {
		return nil, err
	}
	if principal == nil {
		// Definition without a principal (legacy row): T0 with an empty
		// manifest — the migration/back-compat rule (spec §3.4).
		return &RuntimePrincipal{
			DefinitionID: definitionID,
			Mode:         ModeClient,
			Tier:         identity.TierT0,
			ManifestHash: "",
			Capabilities: []string{},
			TriggerToken: triggerToken,
			ActorID:      "workflow:" + definitionID,
		}, nil
	}

	switch identity.PrincipalStatus(principal.Status) {
	case identity.StatusActive:
		// ok
	case identity.StatusSuspended:
		return nil, fmt.Errorf("%w: workflow %s is suspended (circuit breaker)", budget.ErrSuspended, definitionID)
	case identity.StatusRevoked:
		return nil, fmt.Errorf("workflow %s is revoked", definitionID)
	default: // pending_approval / rejected
		return nil, fmt.Errorf("workflow %s is %s and cannot run", definitionID, principal.Status)
	}

	manifestHash := deref(principal.ManifestHash)
	manifestTokens := r.manifestTokens(def, definitionID)

	// Effective caps: manifest ∩ workflow grants (the approved manifest
	// version) — a drifted manifest only ever narrows to the approval.
	approvedTokens, _, err := r.grants(ctx, definitionID)
	if err != nil {
		return nil, fmt.Errorf("resolve workflow grants: %w", err)
	}
	var invokerTokens []string
	mode := ModeClient
	if invokerID != "" && r.invokers != nil {
		invokerTokens = r.invokers(ctx, invokerID)
		mode = ModeOnBehalfOf
	}
	caps := identity.EffectiveCaps(manifestTokens, approvedTokens, invokerTokens)

	return &RuntimePrincipal{
		DefinitionID: definitionID,
		PrincipalID:  principal.ID,
		OwnerID:      principal.OwnerID,
		TenantID:     deref(principal.TenantID),
		InvokerID:    invokerID,
		Mode:         mode,
		Tier:         identity.ParseTier(principal.Tier),
		ManifestHash: manifestHash,
		Capabilities: caps,
		TriggerToken: triggerToken,
		ActorID:      "workflow:" + definitionID,
	}, nil
}

// manifestTokens reads the capability rows of the manifest a definition
// references. Legacy definitions without a manifest have none. The
// definitions collection returns documents, so the manifest ref is read by
// field name.
func (r *Resolver) manifestTokens(def *document.Document, definitionID string) []string {
	if r.manifests == nil {
		return []string{}
	}
	manifestRef := ""
	if v, err := def.Get("manifest_ref"); err == nil {
		if s, ok := v.(string); ok {
			manifestRef = s
		}
	}
	if manifestRef == "" {
		return []string{}
	}
	manifest, err := r.manifests.GetManifestByID(context.Background(), manifestRef)
	if err != nil || manifest == nil {
		return []string{}
	}
	m, err := identity.NewManifest(definitionID, int(manifest.Version), manifest.Capabilities, nil)
	if err != nil {
		return []string{}
	}
	return m.Tokens()
}

// Bind freezes the principal into a durable snapshot row once the run ID is
// known (OnPrepare). It moves the trigger token out of the run state and
// strips it from the store. Binding fails closed: without a snapshot the
// interceptor denies every node call.
func (r *Resolver) Bind(ctx context.Context, p *RuntimePrincipal, handle *hermesruntime.RunHandle) (*RuntimePrincipal, error) {
	p.RunID = handle.RunID
	p.WorkflowID = handle.WorkflowID

	// The ephemeral trigger token may live in the event payload (bus
	// trigger) or in the run's initial state (explicit Run). Either way it
	// ends up ONLY in the snapshot row.
	if p.TriggerToken == "" {
		if v, ok := handle.Event.Payload[TriggerTokenKey].(string); ok {
			p.TriggerToken = v
		}
	}
	if handle.Store != nil && p.TriggerToken != "" {
		if err := handle.Store.Update(context.Background(), func(state map[string]any) error {
			delete(state, TriggerTokenKey)
			return nil
		}); err != nil {
			r.log.Warn("strip trigger token from run state", zap.String("run_id", handle.RunID), zap.Error(err))
		}
	}

	caps := make([]any, len(p.Capabilities))
	for i, c := range p.Capabilities {
		caps[i] = c
	}
	token := p.TriggerToken
	tenant := p.TenantID
	invoker := p.InvokerID
	wfID := p.WorkflowID
	principalID := p.PrincipalID
	_, err := r.snapshots.CreateRunSnapshot(ctx, &model.SystemWorkflowRunSnapshots{
		RunID:        handle.RunID,
		DefinitionID: p.DefinitionID,
		WorkflowID:   &wfID,
		PrincipalID:  &principalID,
		TenantID:     &tenant,
		InvokerID:    &invoker,
		Mode:         string(p.Mode),
		Tier:         string(p.Tier),
		ManifestHash: p.ManifestHash,
		Capabilities: caps,
		TriggerToken: &token,
	})
	if err != nil {
		return nil, fmt.Errorf("persist run snapshot: %w", err)
	}
	return p, nil
}

// Get resolves the frozen principal for a run (interceptor path — node
// contexts are context.Background(), so identity always comes from the
// snapshot keyed by run ID).
func (r *Resolver) Get(ctx context.Context, runID string) (*RuntimePrincipal, error) {
	snap, err := r.snapshots.GetRunSnapshot(ctx, runID)
	if err != nil {
		return nil, err
	}
	if snap == nil {
		return nil, errors.New("no runtime principal snapshot for run " + runID)
	}
	return principalFromSnapshot(snap), nil
}

// RevalidateForResume re-validates a snapshot against current policy before
// a paused run resumes (spec Phase 3 gate): fail closed when the manifest
// hash changed (drift) or any granted capability was revoked (no longer
// covered by the current approval).
func (r *Resolver) RevalidateForResume(ctx context.Context, runID string) (*RuntimePrincipal, error) {
	p, err := r.Get(ctx, runID)
	if err != nil {
		return nil, err
	}
	if p.DefinitionID == "" {
		return nil, fmt.Errorf("snapshot for run %s has no definition", runID)
	}
	if p.PrincipalID != "" {
		principal, err := r.principals.GetPrincipalByID(ctx, p.PrincipalID)
		if err != nil {
			return nil, err
		}
		if principal != nil && identity.PrincipalStatus(principal.Status) != identity.StatusActive {
			return nil, fmt.Errorf("%w: workflow %s is %s", budget.ErrSuspended, p.DefinitionID, principal.Status)
		}
	}
	approvedTokens, approvedHash, err := r.grants(ctx, p.DefinitionID)
	if err != nil {
		return nil, fmt.Errorf("resolve workflow grants for resume: %w", err)
	}
	if p.ManifestHash != "" && approvedHash != "" && p.ManifestHash != approvedHash {
		return nil, fmt.Errorf("run %s was approved under manifest %s…, current approval is %s… — refusing drifted resume (DefinitionPolicy)",
			runID, shortHash(p.ManifestHash), shortHash(approvedHash))
	}
	for _, c := range p.Capabilities {
		if !contains(approvedTokens, c) {
			return nil, fmt.Errorf("capability %q was revoked — refusing resume of run %s", c, runID)
		}
	}
	return p, nil
}

func principalFromSnapshot(snap *model.SystemWorkflowRunSnapshots) *RuntimePrincipal {
	caps := make([]string, 0, len(snap.Capabilities))
	for _, row := range snap.Capabilities {
		switch v := row.(type) {
		case string:
			caps = append(caps, v)
		case map[string]any:
			if t, ok := v["token"].(string); ok {
				caps = append(caps, t)
			}
		}
	}
	return &RuntimePrincipal{
		RunID:        snap.RunID,
		DefinitionID: snap.DefinitionID,
		WorkflowID:   deref(snap.WorkflowID),
		PrincipalID:  deref(snap.PrincipalID),
		TenantID:     deref(snap.TenantID),
		InvokerID:    deref(snap.InvokerID),
		Mode:         InvocationMode(snap.Mode),
		Tier:         identity.ParseTier(snap.Tier),
		ManifestHash: snap.ManifestHash,
		Capabilities: caps,
		TriggerToken: deref(snap.TriggerToken),
		ActorID:      "workflow:" + snap.DefinitionID,
	}
}

// Has reports whether the frozen principal carries a capability token.
func (p *RuntimePrincipal) Has(token string) bool {
	for _, c := range p.Capabilities {
		if c == token {
			return true
		}
	}
	return false
}

// SnapshotAge is a small helper for audit metadata.
func SnapshotAge(snap *model.SystemWorkflowRunSnapshots) time.Duration {
	if snap.CreatedAt == nil {
		return 0
	}
	return time.Since(time.UnixMilli(*snap.CreatedAt))
}

func shortHash(h string) string {
	if len(h) > 12 {
		return h[:12] + "…"
	}
	return h
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
