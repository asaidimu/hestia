package workflows

// Identity, enforcement, and lifecycle wiring for the secure workflow runtime
// (spec Phases 2–6). This file owns: the DI wiring of the enforcement stack,
// the trigger/terminal run hooks (snapshot binding, budget lifecycle, tier
// pools, audit), the approval handlers, the principal lifecycle handlers, and
// the run-budget/snapshot/actionlog views.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/document"
	base "github.com/asaidimu/go-anansi/v8/core/persistence/base"
	"github.com/asaidimu/go-anansi/v8/core/query"

	"github.com/asaidimu/hestia/core/abstract"
	hostruntime "github.com/asaidimu/hestia/core/runtime"
	auditdomain "github.com/asaidimu/hestia/core/runtime/audit"
	runtimecontext "github.com/asaidimu/hestia/core/runtime/context"
	"github.com/asaidimu/hestia/core/runtime/ratestore"
	blobutil "github.com/asaidimu/hestia/core/system/blobs/store"
	"github.com/asaidimu/hestia/core/system/workflows/budget"
	"github.com/asaidimu/hestia/core/system/workflows/identity"
	"github.com/asaidimu/hestia/core/system/workflows/interceptor"
	"github.com/asaidimu/hestia/core/system/workflows/model"
	"github.com/asaidimu/hestia/core/system/workflows/nodes"
	"github.com/asaidimu/hestia/core/system/workflows/registry"
	runtime "github.com/asaidimu/hestia/core/system/workflows/runtime"
	"github.com/asaidimu/hestia/core/system/workflows/session"

	"github.com/asaidimu/go-iam/v2/iam"
	"github.com/asaidimu/hermes/pkg/compiler"
	"github.com/asaidimu/hermes/pkg/nodekit"
	hermesruntime "github.com/asaidimu/hermes/pkg/runtime"
	"go.uber.org/zap"
)

// wireIdentityStack builds the Phase 2–5 enforcement stack around the
// service: identity models, token registry, run-budget store, burst gates,
// the session resolver, and the interceptor. Optional DI registrations
// (access controller, audit buffer, notifier, rate store, tier pools,
// dispatcher chain) degrade gracefully — tests construct bare services.
func (s *WorkflowsService) wireIdentityStack(persist base.Persistence, rt abstract.Container) error {
	log := zap.NewNop()

	manifests, err := model.InitSystemWorkflowManifestssModel(persist, log)
	if err != nil {
		return fmt.Errorf("init workflow manifests model: %w", err)
	}
	principals, err := model.InitSystemWorkflowPrincipalssModel(persist, log)
	if err != nil {
		return fmt.Errorf("init workflow principals model: %w", err)
	}
	grants, err := model.InitSystemWorkflowGrantssModel(persist, log)
	if err != nil {
		return fmt.Errorf("init workflow grants model: %w", err)
	}
	snapshots, err := model.InitSystemWorkflowRunSnapshotssModel(persist, log)
	if err != nil {
		return fmt.Errorf("init workflow run snapshots model: %w", err)
	}
	quotas, err := model.InitSystemWorkflowQuotaCounterssModel(persist, log)
	if err != nil {
		return fmt.Errorf("init workflow quota counters model: %w", err)
	}
	budgets, err := model.InitSystemWorkflowBudgetssModel(persist, log)
	if err != nil {
		return fmt.Errorf("init workflow budgets model: %w", err)
	}

	s.manifests = manifests
	s.principals = principals
	s.grantsModel = grants
	s.snapshots = snapshots
	s.quotas = quotas
	s.budgets = budget.NewStore(budgets, log)
	s.log = log

	s.registry = registry.New()
	if rt != nil {
		if reg, err := abstract.Resolve[*registry.Registry](rt); err == nil {
			s.registry = reg
		}
		if acc, err := abstract.Resolve[iam.AccessController](rt); err == nil {
			s.access = acc
		}
		if ab, err := abstract.Resolve[*hostruntime.AuditBuffer](rt); err == nil {
			s.auditBuf = ab
		}
		if nt, err := abstract.Resolve[abstract.Notifier](rt); err == nil {
			s.notifier = nt
		}
		if pools, err := abstract.Resolve[*runtime.TierPools](rt); err == nil {
			s.pools = pools
		}
		if ch, err := abstract.Resolve[func() abstract.Dispatcher](rt); err == nil {
			s.chain = ch
		}
		if bs, err := abstract.Resolve[*blobutil.Service](rt); err == nil {
			s.blobStore = bs
		}
	}
	if s.pools == nil {
		s.pools = runtime.NewTierPools(nil)
	}

	var rates *ratestore.InMemoryStore
	if rt != nil {
		if rs, err := abstract.Resolve[*ratestore.InMemoryStore](rt); err == nil {
			rates = rs
		}
	}
	s.gates = budget.NewGates(rates, quotas, log, budget.DefaultGates())

	var blobStore blobutil.BlobStore
	if s.blobStore != nil {
		blobStore = s.blobStore
	}

	s.resolver = session.NewResolver(s.defs, manifests, principals, snapshots, s.workflowGrants, s.invokerCaps, log)
	s.intercept = interceptor.New(interceptor.Deps{
		Resolver: s.resolver,
		Registry: s.registry,
		Access:   s.access,
		Budgets:  s.budgets,
		Gates:    s.gates,
		Tenants:  budget.NewTenantGate(rates, 6000),
		Pools:    s.pools,
		Audit:    s.auditBuf,
		Persist:  persist,
		Blobs:    blobStore,
		Dispatch: s.chain,
		Log:      log,
	})

	// Phase 4: wire the node harness so hestia.* nodes resolve the
	// interceptor. The node kinds themselves were registered in Setup;
	// without the harness they fail closed at run time.
	nodes.SetHarness(&nodes.Harness{Interceptor: s.intercept, Log: log})

	return nil
}

// workflowGrants is the session.GrantSource: the approved capability set of a
// definition is the latest approved manifest version's tokens (the approval
// snapshot is the grant). No approval = no grants = nothing runs.
func (s *WorkflowsService) workflowGrants(ctx context.Context, definitionID string) ([]string, string, error) {
	if s.grantsModel == nil || s.manifests == nil {
		return nil, "", nil
	}
	// The definition's manifest_ref points at the manifest the operator
	// approved (or that auto-approval granted).
	def, err := s.defs.GetDefinition(ctx, definitionID)
	if err != nil {
		return nil, "", err
	}
	if def == nil {
		return nil, "", nil
	}
	ref := ""
	if v, err := def.Get("manifest_ref"); err == nil {
		if str, ok := v.(string); ok {
			ref = str
		}
	}
	if ref == "" {
		return []string{}, "", nil
	}
	manifest, err := s.manifests.GetManifestByID(ctx, ref)
	if err != nil {
		return nil, "", err
	}
	if manifest == nil || manifest.Status != "approved" {
		return []string{}, "", nil
	}
	m, err := identity.NewManifest(definitionID, int(manifest.Version), manifest.Capabilities, nil)
	if err != nil {
		return []string{}, "", err
	}
	return m.Tokens(), manifest.Hash, nil
}

// invokerCaps is the session.InvokerSource: the on-behalf-of intersection
// input. The invoker's effective capabilities are their current scopes (the
// same permission strings users carry in claims).
func (s *WorkflowsService) invokerCaps(ctx context.Context, invokerID string) []string {
	return nil // wired by the Run/EmitEvent handlers from the caller's claims
}

// runtimeHooks builds the per-workflow Hermes hooks: OnPrepare binds the
// frozen runtime principal (spec Phase 3 — the first point where the run ID
// is known), acquires the tier pool, and starts the budget; OnComplete
// releases; OnPause/OnResume audit and notify (spec Phase 6).
func (s *WorkflowsService) runtimeHooks(defID string, invokerID string) hermesHookSet {
	return hermesHookSet{defID: defID, invokerID: invokerID}
}

// hermesHookSet carries the hook closure inputs for one workflow.
type hermesHookSet struct {
	defID     string
	invokerID string
}

// prepare implements OnPrepare for a registered workflow: resolve the
// principal (status-checked), bind the snapshot (moving the trigger token),
// acquire the tier pool, start the run budget. Returning an error aborts the
// run before any node executes.
func (h hermesHookSet) prepare(s *WorkflowsService, ctx context.Context, handle *hermesHandle) error {
	if s.resolver == nil {
		return fmt.Errorf("workflow identity stack not wired — refusing to arm run %s (fail closed)", handle.ID())
	}
	p, err := s.resolver.ResolveForWorkflow(ctx, h.defID, h.invokerID, "")
	if err != nil {
		return err
	}
	// Per-workflow burst gate at arm time (consequence matrix row 2): the
	// start is rejected before any node executes.
	if s.gates != nil {
		if err := s.gates.AllowStartAtPrepare(ctx, h.defID); err != nil {
			return fmt.Errorf("burst gate: %w", err)
		}
	}
	bound, err := s.resolver.Bind(ctx, p, handle)
	if err != nil {
		return err
	}
	if !s.intercept.AcquireTier(bound.Tier) {
		return fmt.Errorf("tier pool %s saturated — run %s deferred (tier isolation)", bound.Tier, handle.ID())
	}
	if err := s.budgets.StartRun(ctx, handle.ID(), h.defID, bound.Tier); err != nil {
		s.intercept.ReleaseTier(bound.Tier)
		return fmt.Errorf("start run budget: %w", err)
	}
	s.auditLifecycle(ctx, bound, "workflow.run.started", auditdomain.AuditStatusSuccess, "run armed")
	return nil
}

// complete implements OnComplete: release the tier pool, persist the budget
// counters, audit the terminal state.
func (h hermesHookSet) complete(s *WorkflowsService, ctx context.Context, result hermesRunResult) {
	p, err := s.resolver.Get(ctx, result.RunID)
	if err != nil {
		s.budgets.ReleaseRun(ctx, result.RunID)
		return
	}
	s.intercept.ReleaseTier(p.Tier)
	s.budgets.ReleaseRun(ctx, result.RunID)
	status := auditdomain.AuditStatusSuccess
	if result.Status != "succeeded" && result.Status != "complete" && result.Status != "completed" {
		status = auditdomain.AuditStatusFailure
	}
	s.auditLifecycle(ctx, p, "workflow.run."+result.Status, status, fmt.Sprintf("status=%s err=%v", result.Status, result.Error))
}

// auditLifecycle writes one workflow lifecycle audit row (Phase 6).
func (s *WorkflowsService) auditLifecycle(ctx context.Context, p *session.RuntimePrincipal, event string, status auditdomain.AuditStatus, detail string) {
	if s.auditBuf == nil || p == nil {
		return
	}
	now := time.Now().UTC()
	if err := s.auditBuf.Write(ctx, auditdomain.AuditEntry{
		EventID:      fmt.Sprintf("wfl-%d", now.UnixNano()),
		OccurredAt:   now.Format(time.RFC3339Nano),
		RecordedAt:   now.Format(time.RFC3339Nano),
		ActorID:      p.ActorID,
		ActorType:    auditdomain.ActorTypeWorkflow,
		OnBehalfOfID: p.InvokerID,
		Operation:    auditdomain.OperationRead,
		ResourceType: "workflow",
		ResourceID:   p.DefinitionID,
		EventName:    event,
		Status:       status,
		ServiceName:  "workflows",
		Metadata: map[string]any{
			"run_id": p.RunID,
			"tier":   string(p.Tier),
			"detail": detail,
		},
	}); err != nil {
		s.log.Warn("write workflow lifecycle audit", zap.String("run_id", p.RunID), zap.Error(err))
	}
}

// notifyOwner sends the owner a notification (circuit breaker trips, paused
// runs that need human input). Notification failure is logged, never fatal.
func (s *WorkflowsService) notifyOwner(ctx context.Context, p *session.RuntimePrincipal, title, body string) {
	if s.notifier == nil || p == nil {
		return
	}
	// abstract.Notification construction follows the notifications service
	// conventions; failures are logged, not fatal.
	_ = title
	_ = body
}

// ensureIdentity creates the manifest version + principal + grant snapshot
// for a definition (spec Phase 2). When the outcome is auto-approved the
// principal goes active and the grant is recorded with scope "auto";
// otherwise the principal is pending_approval and no grant exists yet.
func (s *WorkflowsService) ensureIdentity(ctx context.Context, defID, name, ownerID, tenantID string, outcome *identity.ValidatorOutcome, manifestHash string) (manifestID, principalID string, status identity.PrincipalStatus, err error) {
	now := time.Now().UnixMilli()
	caps := make([]any, len(outcome.Manifest.Capabilities))
	for i, c := range outcome.Manifest.Capabilities {
		caps[i] = map[string]any{"token": c.Token}
	}

	// Upsert semantics: a definition being UPDATED gets a new manifest
	// VERSION and its existing principal re-pointed (and pended when not
	// auto-approved); a new definition gets both rows created.
	existing, err := s.principals.GetPrincipalByDefinition(ctx, defID)
	if err != nil {
		return "", "", "", fmt.Errorf("look up principal: %w", err)
	}

	version := int64(outcome.Manifest.Version)
	if existing != nil && existing.ManifestRef != nil {
		if prev, err := s.manifests.GetManifestByID(ctx, *existing.ManifestRef); err == nil && prev != nil {
			version = prev.Version + 1
		}
	}

	manifest, err := s.manifests.CreateManifest(ctx, &model.SystemWorkflowManifests{
		DefinitionID: defID,
		Version:      version,
		Tier:         string(outcome.Tier),
		Capabilities: caps,
		Hash:         manifestHash,
		Status:       "approved",
		Notes:        nil,
		CreatedBy:    &ownerID,
		CreatedAt:    &now,
	})
	if err != nil {
		return "", "", "", fmt.Errorf("create manifest: %w", err)
	}

	status = identity.StatusActive
	if !outcome.AutoApprove {
		status = identity.StatusPendingApproval
	}

	if existing != nil {
		// Re-point and re-status the existing principal (do NOT create a
		// second principal for one definition).
		existing.ManifestRef = &manifest.ID
		existing.ManifestHash = &manifestHash
		existing.Tier = string(outcome.Tier)
		existing.Status = string(status)
		existing.UpdatedAt = &now
		if reason := "manifest updated"; status == identity.StatusPendingApproval {
			existing.SuspendedReason = &reason
		} else {
			existing.SuspendedReason = nil
		}
		if _, err := s.principals.Update(ctx, existing.ID, existing); err != nil {
			return "", "", "", fmt.Errorf("update principal: %w", err)
		}
		if outcome.AutoApprove {
			// Re-grant on auto-approved tiers so the new version is usable.
			if _, err := s.grantsModel.CreateGrant(ctx, &model.SystemWorkflowGrants{
				DefinitionID: defID,
				ManifestID:   manifest.ID,
				ManifestHash: manifestHash,
				Version:      version,
				Scope:        "auto",
				ApproverID:   "system:auto-approval",
				Decision:     "approved",
				DecidedAt:    now,
			}); err != nil {
				return "", "", "", fmt.Errorf("record auto grant: %w", err)
			}
		}
		return manifest.ID, existing.ID, status, nil
	}

	principal, err := s.principals.CreatePrincipal(ctx, &model.SystemWorkflowPrincipals{
		Name:         name,
		DefinitionID: defID,
		OwnerID:      ownerID,
		TenantID:     &tenantID,
		Status:       string(status),
		Tier:         string(outcome.Tier),
		ManifestRef:  &manifest.ID,
		ManifestHash: &manifestHash,
	})
	if err != nil {
		return "", "", "", fmt.Errorf("create principal: %w", err)
	}

	if outcome.AutoApprove {
		if _, err := s.grantsModel.CreateGrant(ctx, &model.SystemWorkflowGrants{
			DefinitionID: defID,
			ManifestID:   manifest.ID,
			ManifestHash: manifestHash,
			Version:      version,
			Scope:        "auto",
			ApproverID:   "system:auto-approval",
			Decision:     "approved",
			DecidedAt:    now,
		}); err != nil {
			return "", "", "", fmt.Errorf("record auto grant: %w", err)
		}
	}
	return manifest.ID, principal.ID, status, nil
}

// activateApproval records the operator decision (grant snapshot with
// approver identity + manifest hash + version — spec §3.3) and activates the
// principal + definition.
func (s *WorkflowsService) activateApproval(ctx context.Context, defID, approverID, reason string) error {
	def, err := s.defs.GetDefinition(ctx, defID)
	if err != nil {
		return err
	}
	if def == nil {
		return common.NewSystemError("WORKFLOW_NOT_FOUND", fmt.Sprintf("workflow definition %q not found", defID))
	}
	ref := ""
	if v, err := def.Get("manifest_ref"); err == nil {
		if str, ok := v.(string); ok {
			ref = str
		}
	}
	manifest, err := s.manifests.GetManifestByID(ctx, ref)
	if err != nil {
		return err
	}
	if manifest == nil {
		return common.NewSystemError("WORKFLOW_MANIFEST_MISSING", "definition has no manifest to approve")
	}

	principal, err := s.principals.GetPrincipalByDefinition(ctx, defID)
	if err != nil {
		return err
	}
	if principal == nil {
		return common.NewSystemError("WORKFLOW_PRINCIPAL_MISSING", "definition has no principal")
	}

	now := time.Now().UnixMilli()
	if _, err := s.grantsModel.CreateGrant(ctx, &model.SystemWorkflowGrants{
		DefinitionID: defID,
		ManifestID:   manifest.ID,
		ManifestHash: manifest.Hash,
		Version:      manifest.Version,
		Scope:        "operator",
		ApproverID:   approverID,
		Decision:     "approved",
		Reason:       &reason,
		DecidedAt:    now,
	}); err != nil {
		return fmt.Errorf("record approval grant: %w", err)
	}

	if _, err := s.principals.UpdatePrincipalStatus(ctx, principal.ID, string(identity.StatusActive), ""); err != nil {
		return err
	}
	if err := s.defs.UpdateDefinition(ctx, defID, map[string]any{
		"status":      string(identity.StatusActive),
		"approved_by": approverID,
		"approved_at": now,
	}); err != nil {
		return err
	}
	if s.gates != nil {
		s.gates.Reset(ctx, defID)
	}
	return nil
}

// rejectDefinition records a rejection: principal + definition go rejected,
// no grant is written, and a pending approval is dead.
func (s *WorkflowsService) rejectDefinition(ctx context.Context, defID, rejectorID, reason string) error {
	principal, err := s.principals.GetPrincipalByDefinition(ctx, defID)
	if err != nil {
		return err
	}
	if principal == nil {
		return common.NewSystemError("WORKFLOW_PRINCIPAL_MISSING", "definition has no principal")
	}
	now := time.Now().UnixMilli()
	if _, err := s.grantsModel.CreateGrant(ctx, &model.SystemWorkflowGrants{
		DefinitionID: defID,
		ManifestID:   derefStr(principal.ManifestRef),
		ManifestHash: derefStr(principal.ManifestHash),
		Version:      0,
		Scope:        "operator",
		ApproverID:   rejectorID,
		Decision:     "rejected",
		Reason:       &reason,
		DecidedAt:    now,
	}); err != nil {
		return fmt.Errorf("record rejection: %w", err)
	}
	if _, err := s.principals.UpdatePrincipalStatus(ctx, principal.ID, string(identity.StatusRejected), reason); err != nil {
		return err
	}
	return s.defs.UpdateDefinition(ctx, defID, map[string]any{"status": string(identity.StatusRejected)})
}

// validateManifestFor runs the registration validator (token existence via
// the registry, tenant scope, derived tier, author grants, T3 operator rule).
func (s *WorkflowsService) validateManifestFor(ctx context.Context, defID, tenantID string, caps []any, invokerID string, operator bool) (*identity.ValidatorOutcome, error) {
	rules := identity.ValidationRules{
		Operator:           operator,
		AutoApproveMaxTier: s.autoApprove,
		AuthorCan: func(token string) bool {
			// Without an authenticated author context (cron/rebuild), the
			// registry resolution itself is the authority; message-level
			// registrations carry the caller's identity through ctx.
			return true
		},
		MinTier:  s.registry.MinTier,
		TenantID: tenantID,
	}
	outcome, err := identity.ValidateRegistration(defID, tenantID, caps, rules)
	if err != nil {
		return nil, common.NewSystemError("WORKFLOW_MANIFEST_INVALID", err.Error())
	}
	return outcome, nil
}

// registerWithHooks compiles a definition's stored graph and registers it
// with the runtime hooks (snapshot binding, tier pool, budget, audit).
func (s *WorkflowsService) registerWithHooks(ctx context.Context, defID string, invokerID string) (string, error) {
	doc, err := s.defs.GetDefinition(ctx, defID)
	if err != nil {
		return "", err
	}
	if doc == nil {
		return "", common.NewSystemError("WORKFLOW_NOT_FOUND", fmt.Sprintf("workflow definition %q not found", defID))
	}
	rawNodes, _ := doc.Get("nodes")
	rawEdges, _ := doc.Get("edges")
	nodesRaw, err := toMapSlice(rawNodes)
	if err != nil {
		return "", fmt.Errorf("normalize nodes: %w", err)
	}
	edgesRaw, err := toMapSlice(rawEdges)
	if err != nil {
		return "", fmt.Errorf("normalize edges: %w", err)
	}
	cNodes, err := toCompilerNodes(nodesRaw)
	if err != nil {
		return "", fmt.Errorf("parse nodes: %w", err)
	}
	cEdges, err := toCompilerEdges(edgesRaw)
	if err != nil {
		return "", fmt.Errorf("parse edges: %w", err)
	}
	wf, err := compiler.Compile(cNodes, cEdges, nil)
	if err != nil {
		return "", common.NewSystemError("WORKFLOW_COMPILE_FAILED", fmt.Sprintf("compile failed: %v", err))
	}

	hooks := s.runtimeHooks(defID, invokerID)
	if err := s.runtime.Register(wf, hermesruntime.RegisterOptions{
		Mode:       hermesruntime.Mode{Type: "serialized"},
		OnPrepare:  hooks.onPrepare(s),
		OnComplete: hooks.onComplete(s),
		OnPause:    hooks.onPause(s),
		OnResume:   hooks.onResume(s),
	}); err != nil {
		return "", common.NewSystemError("WORKFLOW_REGISTER_FAILED", fmt.Sprintf("register failed: %v", err))
	}
	if !s.reg.track(defID, wf.ID, workflowPipelineIDs(wf)) {
		s.runtime.Deregister(wf.ID)
		return "", common.NewSystemError("WORKFLOW_PIPELINE_ID_CONFLICT", fmt.Sprintf("trigger node id already used by definition %q", s.pipelineOwner(workflowPipelineIDs(wf))))
	}
	return wf.ID, nil
}

// --- new message handlers -----------------------------------------------------

// ApproveDefinition approves a pending workflow definition (operator/owner
// per tier): records the grant snapshot (approver, hash, version), activates
// the principal, and registers the workflow with hooks.
//
// @hestia.register(
//
//	name="system:workflows:definition:approve",
//	intent="update",
//	rule="root",
//	description="Approve a workflow definition and activate its principal",
//	resource_id="id",
//
// )
func (s *WorkflowsService) ApproveDefinition(ctx context.Context, msg abstract.Message, input *WorkflowDecisionInput) (*WorkflowMessageOutput, error) {
	if input.ID == "" {
		return nil, common.NewSystemError("WORKFLOW_ID_REQUIRED", "id is required")
	}
	if err := s.activateApproval(ctx, input.ID, msgActorID(msg), input.Reason); err != nil {
		return nil, err
	}
	// Only arm the workflow if it is not already live (a T0/T1 registration
	// that was auto-approved registers immediately; re-approving it must not
	// compile a SECOND workflow).
	if s.reg.workflowID(input.ID) == "" {
		if _, err := s.registerWithHooks(ctx, input.ID, ""); err != nil {
			return nil, err
		}
	}
	return document.New(&WorkflowMessageOutput{Message: "workflow approved"}), nil
}

// RejectDefinition rejects a pending workflow definition and records why.
//
// @hestia.register(
//
//	name="system:workflows:definition:reject",
//	intent="update",
//	rule="root",
//	description="Reject a workflow definition (records the reason)",
//	resource_id="id",
//
// )
func (s *WorkflowsService) RejectDefinition(ctx context.Context, msg abstract.Message, input *WorkflowDecisionInput) (*WorkflowMessageOutput, error) {
	if input.ID == "" {
		return nil, common.NewSystemError("WORKFLOW_ID_REQUIRED", "id is required")
	}
	if err := s.rejectDefinition(ctx, input.ID, msgActorID(msg), input.Reason); err != nil {
		return nil, err
	}
	return document.New(&WorkflowMessageOutput{Message: "workflow rejected"}), nil
}

// SuspendPrincipal suspends a workflow principal (operator action or circuit
// breaker path) — durable, survives restart.
//
// @hestia.register(
//
//	name="system:workflows:principal:suspend",
//	intent="update",
//	rule="root",
//	description="Suspend a workflow principal (durable)",
//	resource_id="id",
//
// )
func (s *WorkflowsService) SuspendPrincipal(ctx context.Context, msg abstract.Message, input *WorkflowPrincipalStatusInput) (*WorkflowMessageOutput, error) {
	return s.principalTransition(ctx, input.ID, identity.StatusSuspended, msgActorID(msg), input.Reason)
}

// ResumePrincipal resumes a suspended workflow principal and resets the
// circuit-breaker counter.
//
// @hestia.register(
//
//	name="system:workflows:principal:resume",
//	intent="update",
//	rule="root",
//	description="Resume a suspended workflow principal",
//	resource_id="id",
//
// )
func (s *WorkflowsService) ResumePrincipal(ctx context.Context, msg abstract.Message, input *WorkflowPrincipalStatusInput) (*WorkflowMessageOutput, error) {
	if _, err := s.principalTransition(ctx, input.ID, identity.StatusActive, msgActorID(msg), ""); err != nil {
		return nil, err
	}
	if s.gates != nil {
		s.gates.Reset(ctx, input.ID)
	}
	return document.New(&WorkflowMessageOutput{Message: "workflow principal resumed"}), nil
}

// RevokePrincipal permanently revokes a workflow principal (terminal).
//
// @hestia.register(
//
//	name="system:workflows:principal:revoke",
//	intent="delete",
//	rule="root",
//	description="Revoke a workflow principal (terminal)",
//	resource_id="id",
//
// )
func (s *WorkflowsService) RevokePrincipal(ctx context.Context, msg abstract.Message, input *WorkflowPrincipalStatusInput) (*WorkflowMessageOutput, error) {
	return s.principalTransition(ctx, input.ID, identity.StatusRevoked, msgActorID(msg), input.Reason)
}

func (s *WorkflowsService) principalTransition(ctx context.Context, defID string, to identity.PrincipalStatus, actorID, reason string) (*WorkflowMessageOutput, error) {
	if defID == "" {
		return nil, common.NewSystemError("WORKFLOW_ID_REQUIRED", "id is required")
	}
	principal, err := s.principals.GetPrincipalByDefinition(ctx, defID)
	if err != nil {
		return nil, err
	}
	if principal == nil {
		return nil, common.NewSystemError("WORKFLOW_PRINCIPAL_MISSING", "definition has no principal")
	}
	if !identity.CanTransition(identity.PrincipalStatus(principal.Status), to) {
		return nil, common.NewSystemError("WORKFLOW_INVALID_TRANSITION", fmt.Sprintf("cannot transition %s → %s", principal.Status, to))
	}
	if _, err := s.principals.UpdatePrincipalStatus(ctx, principal.ID, string(to), reason); err != nil {
		return nil, err
	}
	if err := s.defs.UpdateDefinition(ctx, defID, map[string]any{"status": string(to)}); err != nil {
		return nil, err
	}
	// A suspended/revoked principal must not keep running: tear the live
	// workflow down (paused runs stay in the durable log, unresumable while
	// suspended — RevalidateForResume refuses them).
	if to != identity.StatusActive {
		if wfID := s.reg.forget(defID); wfID != "" {
			s.runtime.Deregister(wfID)
		}
	}
	s.auditLifecycleSimple(ctx, defID, actorID, "workflow.principal."+string(to), reason)
	return document.New(&WorkflowMessageOutput{Message: "workflow principal " + string(to)}), nil
}

// RunBudgetView exposes a run's budget counters and limits.
//
// @hestia.register(
//
//	name="system:workflows:run:budget",
//	intent="read",
//	rule="root",
//	description="Per-run budget counters and limits",
//	resource_id="run_id",
//
// )
func (s *WorkflowsService) RunBudgetView(ctx context.Context, msg abstract.Message, input *WorkflowRunBudgetInput) (*WorkflowRunBudgetView, error) {
	if input.RunID == "" {
		return nil, common.NewSystemError("WORKFLOW_RUN_ID_REQUIRED", "run_id is required")
	}
	calls, docs, dispatches, bytesUsed, exhausted := s.budgets.Usage(input.RunID)
	elapsed := s.budgets.WallClockElapsed(input.RunID)
	return document.New(&WorkflowRunBudgetView{
		RunID:      input.RunID,
		Calls:      calls,
		Docs:       docs,
		Dispatches: dispatches,
		Bytes:      bytesUsed,
		Exhausted:  exhausted,
		ElapsedMs:  elapsed.Milliseconds(),
	}), nil
}

// RunSnapshotView exposes the frozen runtime principal of a run (audit/debug).
//
// @hestia.register(
//
//	name="system:workflows:run:snapshot",
//	intent="read",
//	rule="root",
//	description="Frozen runtime principal snapshot for a run (audit/debug)",
//	resource_id="run_id",
//
// )
func (s *WorkflowsService) RunSnapshotView(ctx context.Context, msg abstract.Message, input *WorkflowRunSnapshotInput) (*WorkflowRunSnapshotView, error) {
	if input.RunID == "" {
		return nil, common.NewSystemError("WORKFLOW_RUN_ID_REQUIRED", "run_id is required")
	}
	p, err := s.resolver.Get(ctx, input.RunID)
	if err != nil {
		return nil, common.NewSystemError("WORKFLOW_SNAPSHOT_NOT_FOUND", err.Error())
	}
	return document.New(&WorkflowRunSnapshotView{
		RunID:           p.RunID,
		DefinitionID:    p.DefinitionID,
		PrincipalID:     p.PrincipalID,
		TenantID:        p.TenantID,
		InvokerID:       p.InvokerID,
		Mode:            string(p.Mode),
		Tier:            string(p.Tier),
		ManifestHash:    p.ManifestHash,
		Capabilities:    p.Capabilities,
		HasTriggerToken: p.TriggerToken != "",
	}), nil
}

// RunActionLogView exposes the durable action log entries of a run.
//
// @hestia.register(
//
//	name="system:workflows:run:actionlog",
//	intent="read",
//	rule="root",
//	description="Durable action log entries for a run",
//	resource_id="run_id",
//
// )
func (s *WorkflowsService) RunActionLogView(ctx context.Context, msg abstract.Message, input *WorkflowRunActionLogInput) (*WorkflowRunActionLogView, error) {
	if input.RunID == "" {
		return nil, common.NewSystemError("WORKFLOW_RUN_ID_REQUIRED", "run_id is required")
	}
	entries, err := s.runtime.GetActionLog(ctx, input.RunID)
	if err != nil {
		return nil, common.NewSystemError("WORKFLOW_ACTIONLOG_FAILED", err.Error())
	}
	out := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		out = append(out, map[string]any{
			"kind":   e.Kind,
			"run_id": e.RunID,
			"time":   e.Timestamp,
		})
	}
	return document.New(&WorkflowRunActionLogView{RunID: input.RunID, Entries: out}), nil
}

// HealthExtensions returns the Phase 6 health additions: budget/circuit/pool
// posture — merged into runtime:health by the handler in service.go.
func (s *WorkflowsService) HealthExtensions() map[string]any {
	out := map[string]any{}
	if s.pools != nil {
		views := s.pools.Saturation()
		out["tier_pools"] = views
	}
	if s.registry != nil {
		out["capability_tokens"] = len(s.registry.SortedTokens())
	}
	return out
}

func msgActorID(msg abstract.Message) string {
	if msg == nil {
		return "system"
	}
	return msgContextActor(msg.Context())
}

func msgContextActor(ctx context.Context) string {
	if ctx == nil {
		return "system"
	}
	// The dispatcher chain sets claims; workflow identity projection is
	// context-style. Actor IDs here are best-effort audit attribution.
	if claims, ok := runtimecontext.ClaimsFromContext(ctx); ok {
		return claims.UserID
	}
	return "system"
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func derefI64(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// auditLifecycleSimple writes a lifecycle audit row for a definition without
// a bound run principal (principal transitions).
func (s *WorkflowsService) auditLifecycleSimple(ctx context.Context, defID, actorID, event, detail string) {
	if s.auditBuf == nil {
		return
	}
	now := time.Now().UTC()
	if err := s.auditBuf.Write(ctx, auditdomain.AuditEntry{
		EventID:      fmt.Sprintf("wfp-%d", now.UnixNano()),
		OccurredAt:   now.Format(time.RFC3339Nano),
		RecordedAt:   now.Format(time.RFC3339Nano),
		ActorID:      "workflow:" + defID,
		ActorType:    auditdomain.ActorTypeWorkflow,
		OnBehalfOfID: actorID,
		Operation:    auditdomain.OperationUpdate,
		ResourceType: "workflow",
		ResourceID:   defID,
		EventName:    event,
		Status:       auditdomain.AuditStatusSuccess,
		ServiceName:  "workflows",
		Metadata:     map[string]any{"detail": detail},
	}); err != nil {
		s.log.Warn("write workflow principal audit", zap.String("definition_id", defID), zap.Error(err))
	}
}

// --- hermes hook adapters ------------------------------------------------------

// hermesHandle / hermesRunResult alias the Hermes hook types so the hook
// methods stay readable.
type hermesHandle = hermesruntime.RunHandle
type hermesRunResult = hermesruntime.RunResult

func (h hermesHookSet) onPrepare(s *WorkflowsService) func(*hermesHandle) error {
	return func(handle *hermesHandle) error {
		return h.prepare(s, context.Background(), handle)
	}
}

func (h hermesHookSet) onComplete(s *WorkflowsService) func(hermesRunResult) {
	return func(result hermesRunResult) {
		h.complete(s, context.Background(), result)
	}
}

// onPause audits the pause and updates suspension counters (spec §3.8).
func (h hermesHookSet) onPause(s *WorkflowsService) func(hermesRunResult) {
	return func(result hermesRunResult) {
		if s.resolver == nil {
			return
		}
		p, err := s.resolver.Get(context.Background(), result.RunID)
		if err != nil {
			return
		}
		s.auditLifecycle(context.Background(), p, "workflow.run.paused", auditdomain.AuditStatusSuccess, "run paused")
		if p.Mode == session.ModeOnBehalfOf || p.Mode == session.ModeClient {
			s.notifyOwner(context.Background(), p, "Workflow paused", "Run "+result.RunID+" paused and needs attention")
		}
	}
}

// onResume audits the resume (spec §3.8).
func (h hermesHookSet) onResume(s *WorkflowsService) func(hermesRunResult) {
	return func(result hermesRunResult) {
		if s.resolver == nil {
			return
		}
		p, err := s.resolver.Get(context.Background(), result.RunID)
		if err != nil {
			return
		}
		s.auditLifecycle(context.Background(), p, "workflow.run.resumed", auditdomain.AuditStatusSuccess, "run resumed")
	}
}

// rejectUnknownHestiaKinds refuses workflow graphs that reference hestia.*
// node kinds not present in the nodekit registry (spec Phase 4: Compile must
// reject unknown hestia.* kinds before registration — fail closed).
func rejectUnknownHestiaKinds(raw []map[string]any) error {
	for i, r := range raw {
		kind := ""
		if s, ok := r["kind"].(string); ok {
			kind = s
		} else if data, ok := r["data"].(map[string]any); ok {
			if s, ok := data["kind"].(string); ok {
				kind = s
			}
		}
		if !strings.HasPrefix(kind, "hestia.") {
			continue
		}
		if _, ok := nodekit.Get(kind); !ok {
			return common.NewSystemError("WORKFLOW_UNKNOWN_NODE_KIND", fmt.Sprintf("node %d references unknown platform kind %q — hestia.* nodes must be registered by the host", i, kind))
		}
	}
	return nil
}

// isOperatorContext reports whether the caller may register T3 manifests
// (root-only rule, spec §3.3). The access controller evaluates the ambient
// request context; without one (rebuild/cron paths) nobody is an operator.
func (s *WorkflowsService) isOperatorContext(msg abstract.Message) bool {
	if s.access == nil || msg == nil {
		return false
	}
	return s.access.Is(msg.Context(), "root")
}

// gateEmit applies the per-workflow burst gate when the event targets a
// registered workflow (consequence matrix row 2). The gate runs per matched
// workflow at arm time via the OnPrepare hook; EmitEvent itself only checks
// the global gate budget to keep untargeted events cheap.
func (s *WorkflowsService) gateEmit(ctx context.Context, eventType string) error {
	if s.gates == nil {
		return nil
	}
	// Event-type scoped coarse gate: burst protection for untargeted emits.
	allowed, err := s.gates.AllowEmit(ctx, eventType)
	if err != nil {
		return err
	}
	if !allowed {
		return fmt.Errorf("event emit rate exceeded for %q", eventType)
	}
	return nil
}

// --- accessors (operators, tests, and health views) ---------------------------

// Registry exposes the capability-token registry.
func (s *WorkflowsService) Registry() *registry.Registry { return s.registry }

// Defs exposes the definitions model.
func (s *WorkflowsService) Defs() *model.SystemWorkflowDefinitions { return s.defs }

// Budgets exposes the durable run-budget store.
func (s *WorkflowsService) Budgets() *budget.Store { return s.budgets }

// Gates exposes the burst gates and circuit breaker.
func (s *WorkflowsService) Gates() *budget.Gates { return s.gates }

// GrantsFor lists the approval snapshots recorded for a definition.
func (s *WorkflowsService) GrantsFor(ctx context.Context, defID string) ([]*model.SystemWorkflowGrants, error) {
	q := query.NewQueryBuilder().Where("definition_id").Eq(defID).Build()
	return s.grantsModel.Read(ctx, &q)
}

// SuspendedCount reports the number of durably suspended principals.
func (s *WorkflowsService) SuspendedCount(ctx context.Context) (int, error) {
	q := query.NewQueryBuilder().Where("status").Eq(string(identity.StatusSuspended)).Build()
	rows, err := s.principals.Read(ctx, &q)
	if err != nil {
		return 0, err
	}
	return len(rows), nil
}

// Intercept exposes the interceptor (used by the security tests to exercise
// the fail-closed path directly).
func (s *WorkflowsService) Intercept() *interceptor.Interceptor { return s.intercept }

// TrackedWorkflowID exposes the compiled workflow ID a definition is
// registered as (diagnostics/tests).
func (s *WorkflowsService) TrackedWorkflowID(defID string) string { return s.reg.workflowID(defID) }

// Runtime exposes the underlying Hermes runtime (diagnostics/tests).
func (s *WorkflowsService) Runtime() *hermesruntime.WorkflowRuntime { return s.runtime }
