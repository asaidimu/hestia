package workflows

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/data"
	"github.com/asaidimu/go-anansi/v8/core/document"
	base "github.com/asaidimu/go-anansi/v8/core/persistence/base"
	"github.com/asaidimu/go-anansi/v8/core/query"

	"github.com/asaidimu/hestia/core/abstract"
	hostruntime "github.com/asaidimu/hestia/core/runtime"
	"github.com/asaidimu/hestia/core/runtime/streamsink"
	blobutil "github.com/asaidimu/hestia/core/system/blobs/store"
	"github.com/asaidimu/hestia/core/system/workflows/budget"
	"github.com/asaidimu/hestia/core/system/workflows/identity"
	"github.com/asaidimu/hestia/core/system/workflows/interceptor"
	"github.com/asaidimu/hestia/core/system/workflows/model"
	"github.com/asaidimu/hestia/core/system/workflows/registry"
	workflowsruntime "github.com/asaidimu/hestia/core/system/workflows/runtime"
	"github.com/asaidimu/hestia/core/system/workflows/session"

	"github.com/asaidimu/hermes/pkg/compiler"
	"github.com/asaidimu/hermes/pkg/events"
	"github.com/asaidimu/hermes/pkg/nodekit"
	_ "github.com/asaidimu/hermes/pkg/nodes" // register built-in node types
	"github.com/asaidimu/hermes/pkg/pipeline"
	hermesruntime "github.com/asaidimu/hermes/pkg/runtime"
	"github.com/asaidimu/hermes/pkg/timeline"

	"github.com/asaidimu/go-iam/v2/iam"
	"go.uber.org/zap"
)

// WorkflowsService exposes the hermes workflow engine as hestia message handlers.
type WorkflowsService struct {
	defs    *model.SystemWorkflowDefinitions
	runtime *hermesruntime.WorkflowRuntime
	holder  *workflowsruntime.Runtime

	// reg tracks the mapping between Hestia definition IDs and the Hermes
	// workflow IDs minted by compiler.Compile. Hermes registers workflows
	// under the compiled ID (a fresh UUID per compile), so calling
	// Deregister with a definition ID silently did nothing: updated
	// definitions accumulated stale versions and deleted definitions stayed
	// live until restart. The map is rebuilt on every startup rebuild.
	reg workflowRegistry

	// Secure workflow runtime enforcement (spec Phases 2–5). All fields are
	// nil in the ForTest construction paths, where the identity/interceptor
	// stack is not wired; handlers degrade to the pre-Phase-2 behavior and
	// hestia.* nodes fail closed through the unwired harness.
	registry    *registry.Registry
	manifests   *model.SystemWorkflowManifestss
	principals  *model.SystemWorkflowPrincipalss
	grantsModel *model.SystemWorkflowGrantss
	snapshots   *model.SystemWorkflowRunSnapshotss
	quotas      *model.SystemWorkflowQuotaCounterss
	resolver    *session.Resolver
	intercept   *interceptor.Interceptor
	budgets     *budget.Store
	gates       *budget.Gates
	access      iam.AccessController
	notifier    abstract.Notifier
	auditBuf    *hostruntime.AuditBuffer
	pools       *workflowsruntime.TierPools
	chain       func() abstract.Dispatcher
	blobStore   *blobutil.Service
	autoApprove identity.Tier
	log         *zap.Logger
}

// workflowRegistry is the definition-ID ↔ Hermes-workflow-ID mapping plus the
// pipeline-ID claims used to enforce uniqueness across definitions.
type workflowRegistry struct {
	mu sync.RWMutex
	// defToWf maps definition ID → compiled Hermes workflow ID.
	defToWf map[string]string
	// wfToDef is the reverse of defToWf.
	wfToDef map[string]string
	// pipelines maps Hermes pipeline ID (a trigger node ID) → definition ID.
	// Pause binding in Hermes is first-match by pipeline ID, so two
	// definitions sharing a pipeline ID could claim each other's paused runs.
	pipelines map[string]string
}

func newWorkflowRegistry() workflowRegistry {
	return workflowRegistry{
		defToWf:   map[string]string{},
		wfToDef:   map[string]string{},
		pipelines: map[string]string{},
	}
}

// track records a freshly registered workflow and claims its pipeline IDs.
// It returns false when any pipeline ID is already claimed by another
// definition (the caller must then refuse the registration).
func (r *workflowRegistry) track(defID, wfID string, pipelineIDs []string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, pid := range pipelineIDs {
		if owner, ok := r.pipelines[pid]; ok && owner != defID {
			return false
		}
	}
	for _, pid := range pipelineIDs {
		r.pipelines[pid] = defID
	}
	r.defToWf[defID] = wfID
	r.wfToDef[wfID] = defID
	return true
}

// forget drops a definition's mapping and releases its pipeline claims,
// returning the Hermes workflow ID it was registered under ("" if unknown).
func (r *workflowRegistry) forget(defID string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	wfID := r.defToWf[defID]
	delete(r.defToWf, defID)
	delete(r.wfToDef, wfID)
	for pid, owner := range r.pipelines {
		if owner == defID {
			delete(r.pipelines, pid)
		}
	}
	return wfID
}

// pipelineIDsFree reports whether none of the given pipeline IDs is claimed
// by a definition other than exceptDefID.
func (r *workflowRegistry) pipelineIDsFree(exceptDefID string, pipelineIDs []string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, pid := range pipelineIDs {
		if owner, ok := r.pipelines[pid]; ok && owner != exceptDefID {
			return false
		}
	}
	return true
}

// workflowID resolves the Hermes workflow ID a definition is registered as.
func (r *workflowRegistry) workflowID(defID string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.defToWf[defID]
}

// definitionID resolves the owning definition of a Hermes workflow ID.
func (r *workflowRegistry) definitionID(wfID string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.wfToDef[wfID]
}

// NewWorkflowsService constructs the service, resolving dependencies from DI.
// The holder is usable (Hermes constructed, Recover already run) before any
// Start — service handlers work, but nothing is re-registered until the
// holder's startup rebuild runs in SystemModule.Start. The identity and
// interceptor stack (spec Phases 2–5) is wired in wireIdentityStack; missing
// optional registrations degrade that stack (unit-test paths) rather than
// failing the service — hestia.* nodes still fail closed through the
// unwired harness.
func NewWorkflowsService(rt abstract.Container) (*WorkflowsService, error) {
	persist := abstract.MustResolve[base.Persistence](rt)
	defs, err := model.InitSystemWorkflowDefinitionsModel(persist, nil)
	if err != nil {
		return nil, err
	}
	holder := abstract.MustResolve[*workflowsruntime.Runtime](rt)
	svc := &WorkflowsService{
		defs:        defs,
		holder:      holder,
		runtime:     holder.Hermes(),
		reg:         newWorkflowRegistry(),
		autoApprove: identity.TierT1,
	}
	if err := svc.wireIdentityStack(persist, rt); err != nil {
		return nil, err
	}
	return svc, nil
}

// NewWorkflowsServiceForTest constructs the service with explicit dependencies
// for testing, wiring the identity stack over the same persistence as the
// definitions model (empty registry, no access controller — hestia.* nodes
// fail closed as designed).
func NewWorkflowsServiceForTest(persist base.Persistence, defs *model.SystemWorkflowDefinitions, rt *hermesruntime.WorkflowRuntime) *WorkflowsService {
	svc := &WorkflowsService{defs: defs, runtime: rt, reg: newWorkflowRegistry(), autoApprove: identity.TierT1}
	if err := svc.wireIdentityStack(persist, nil); err != nil {
		panic("wire test identity stack: " + err.Error())
	}
	return svc
}

// NewWorkflowsServiceForTestWithHolder constructs the service over an explicit
// holder — used by the restart tests, where the startup rebuild must publish
// its stats back into that holder.
func NewWorkflowsServiceForTestWithHolder(persist base.Persistence, defs *model.SystemWorkflowDefinitions, holder *workflowsruntime.Runtime) *WorkflowsService {
	svc := &WorkflowsService{defs: defs, holder: holder, runtime: holder.Hermes(), reg: newWorkflowRegistry(), autoApprove: identity.TierT1}
	if err := svc.wireIdentityStack(persist, nil); err != nil {
		panic("wire test identity stack: " + err.Error())
	}
	return svc
}

// Compile compiles a workflow graph into a pipeline definition.
//
// @hestia.register(
//
//	name="system:workflows:definition:compile",
//	intent="create",
//	rule="root",
//	description="Compile a workflow graph into a pipeline definition",
//
// )
func (s *WorkflowsService) Compile(ctx context.Context, msg abstract.Message, input *WorkflowCompileInput) (*WorkflowCompiledView, error) {
	if err := rejectUnknownHestiaKinds(input.Nodes); err != nil {
		return nil, err
	}
	nodes, err := toCompilerNodes(input.Nodes)
	if err != nil {
		return nil, common.NewSystemError("WORKFLOW_INVALID_NODES", fmt.Sprintf("invalid nodes: %v", err))
	}
	edges, err := toCompilerEdges(input.Edges)
	if err != nil {
		return nil, common.NewSystemError("WORKFLOW_INVALID_EDGES", fmt.Sprintf("invalid edges: %v", err))
	}

	wf, err := compiler.Compile(nodes, edges, nil)
	if err != nil {
		return nil, common.NewSystemError("WORKFLOW_COMPILE_FAILED", fmt.Sprintf("compile failed: %v", err))
	}

	return document.New(&WorkflowCompiledView{
		WorkflowID: wf.ID,
		Label:      wf.Label,
		Triggers:   len(wf.Triggers),
		Pipelines:  len(wf.Pipelines),
	}), nil
}

// Register stores a workflow definition and registers it with the runtime.
//
// @hestia.register(
//
//	name="system:workflows:definition:create",
//	intent="create",
//	rule="root",
//	description="Store and register a workflow definition",
//
// )
func (s *WorkflowsService) Register(ctx context.Context, msg abstract.Message, input *WorkflowRegisterInput) (*WorkflowRegisteredView, error) {
	nodes, err := toCompilerNodes(input.Nodes)
	if err != nil {
		return nil, common.NewSystemError("WORKFLOW_INVALID_NODES", fmt.Sprintf("invalid nodes: %v", err))
	}
	edges, err := toCompilerEdges(input.Edges)
	if err != nil {
		return nil, common.NewSystemError("WORKFLOW_INVALID_EDGES", fmt.Sprintf("invalid edges: %v", err))
	}

	wf, err := compiler.Compile(nodes, edges, nil)
	if err != nil {
		return nil, common.NewSystemError("WORKFLOW_COMPILE_FAILED", fmt.Sprintf("compile failed: %v", err))
	}

	// Identity first (spec Phase 2): validate the manifest BEFORE anything
	// is registered. Unapproved workflows never reach Hermes.
	invokerID := msgActorID(msg)
	operator := s.isOperatorContext(msg)
	outcome, err := s.validateManifestFor(ctx, "", "", input.Manifest, invokerID, operator)
	if err != nil {
		return nil, err
	}
	for _, token := range outcome.Manifest.Tokens() {
		if err := identity.SanitizeToken(token); err != nil {
			return nil, common.NewSystemError("WORKFLOW_MANIFEST_INVALID", err.Error())
		}
	}

	doc := data.MustNewDocument(map[string]any{
		"name":        input.Name,
		"description": input.Description,
		"nodes":       input.Nodes,
		"edges":       input.Edges,
	})
	saved, err := s.defs.CreateDefinition(ctx, doc)
	if err != nil {
		return nil, err
	}
	defID := saved.ID()

	// Pipeline-ID guard before any runtime state: two definitions sharing a
	// trigger node ID could claim each other's paused runs (first-match
	// binding) — refuse instead (R2).
	if !s.reg.pipelineIDsFree(defID, workflowPipelineIDs(wf)) {
		owner := s.pipelineOwner(workflowPipelineIDs(wf))
		_ = s.defs.DeleteDefinition(ctx, defID)
		return nil, common.NewSystemError("WORKFLOW_PIPELINE_ID_CONFLICT", fmt.Sprintf("trigger node id already used by definition %q", owner))
	}

	// Mint the manifest version + principal (+ grant when auto-approved).
	tenantID := ""
	manifestHash := outcome.Manifest.Hash()
	manifestID, _, principalStatus, err := s.ensureIdentity(ctx, defID, input.Name, invokerID, tenantID, outcome, manifestHash)
	if err != nil {
		_ = s.defs.DeleteDefinition(ctx, defID)
		return nil, err
	}

	// Stamp the definition's identity fields (spec §3.4: manifest_ref/hash,
	// tier, status, owner).
	if err := s.defs.UpdateDefinition(ctx, defID, map[string]any{
		"manifest_ref":  manifestID,
		"manifest_hash": manifestHash,
		"tier":          string(outcome.Tier),
		"status":        string(principalStatus),
		"owner_id":      invokerID,
	}); err != nil {
		return nil, err
	}

	if principalStatus != identity.StatusActive {
		// Pending approval: the workflow stays INERT until an operator (or
		// the auto-approval policy) activates it — unapproved workflows
		// cannot register (spec Phase 2 gate).
		return document.New(&WorkflowRegisteredView{
			ID:         defID,
			WorkflowID: "",
			Message:    "workflow stored; pending approval",
		}), nil
	}

	wfID, err := s.registerWithHooks(ctx, defID, invokerID)
	if err != nil {
		return nil, err
	}

	return document.New(&WorkflowRegisteredView{
		ID:         defID,
		WorkflowID: wfID,
		Message:    "workflow registered",
	}), nil
}

// workflowPipelineIDs lists the pipeline IDs a compiled workflow exposes.
func workflowPipelineIDs(wf *pipeline.Workflow) []string {
	ids := make([]string, 0, len(wf.Pipelines))
	for pid := range wf.Pipelines {
		ids = append(ids, pid)
	}
	sort.Strings(ids)
	return ids
}

// pipelineOwner returns the definition ID that claimed any of the given
// pipeline IDs (best-effort, for error messages).
func (s *WorkflowsService) pipelineOwner(pipelineIDs []string) string {
	s.reg.mu.RLock()
	defer s.reg.mu.RUnlock()
	for _, pid := range pipelineIDs {
		if owner, ok := s.reg.pipelines[pid]; ok {
			return owner
		}
	}
	return ""
}

// Deregister removes a workflow from the runtime.
//
// @hestia.register(
//
//	name="system:workflows:definition:delete",
//	intent="delete",
//	rule="root",
//	description="Deregister a workflow definition",
//	resource_id="id",
//
// )
func (s *WorkflowsService) Deregister(ctx context.Context, msg abstract.Message, input *WorkflowDefinitionDeleteInput) (*WorkflowMessageOutput, error) {
	if input.ID == "" {
		return nil, common.NewSystemError("WORKFLOW_ID_REQUIRED", "id is required")
	}

	existing, err := s.defs.GetDefinition(ctx, input.ID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, common.NewSystemError("WORKFLOW_NOT_FOUND", fmt.Sprintf("workflow definition %q not found", input.ID))
	}

	// Hermes registers workflows under the compiled workflow ID, not the
	// definition ID — resolve through the registry or the deregister is a
	// silent no-op and the workflow stays live after its definition is gone.
	if wfID := s.reg.forget(input.ID); wfID != "" {
		s.runtime.Deregister(wfID)
	}

	// The principal is revoked (terminal): the identity outlives the
	// definition for audit, but can never run again.
	if s.principals != nil {
		if principal, err := s.principals.GetPrincipalByDefinition(ctx, input.ID); err == nil && principal != nil {
			_, _ = s.principals.UpdatePrincipalStatus(ctx, principal.ID, string(identity.StatusRevoked), "definition deleted")
		}
	}

	if err := s.defs.DeleteDefinition(ctx, input.ID); err != nil {
		return nil, err
	}

	return document.New(&WorkflowMessageOutput{Message: "workflow deregistered"}), nil
}

// Update patches a workflow definition's fields (name, description, nodes, edges).
//
// @hestia.register(
//
//	name="system:workflows:definition:update",
//	intent="update",
//	rule="root",
//	description="Update a workflow definition",
//	resource_id="id",
//
// )
func (s *WorkflowsService) Update(ctx context.Context, msg abstract.Message, input *WorkflowDefinitionUpdateInput) (*WorkflowMessageOutput, error) {
	if input.ID == "" {
		return nil, common.NewSystemError("WORKFLOW_ID_REQUIRED", "id is required")
	}

	existing, err := s.defs.GetDefinition(ctx, input.ID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, common.NewSystemError("WORKFLOW_NOT_FOUND", fmt.Sprintf("workflow definition %q not found", input.ID))
	}

	fields := map[string]any{}
	if input.Name != "" {
		fields["name"] = input.Name
	}
	if input.Description != "" {
		fields["description"] = input.Description
	}
	if input.Nodes != nil {
		fields["nodes"] = input.Nodes
	}
	if input.Edges != nil {
		fields["edges"] = input.Edges
	}

	// A manifest change requires re-approval (spec Phase 2 gate): bump the
	// manifest version, pend the principal + definition, and tear the live
	// workflow down — runs stop until an operator approves the new version.
	manifestChanged := false
	if input.Manifest != nil {
		manifestChanged = true
		invokerID := msgActorID(msg)
		operator := s.isOperatorContext(msg)
		outcome, err := s.validateManifestFor(ctx, input.ID, "", input.Manifest, invokerID, operator)
		if err != nil {
			return nil, err
		}
		for _, token := range outcome.Manifest.Tokens() {
			if err := identity.SanitizeToken(token); err != nil {
				return nil, common.NewSystemError("WORKFLOW_MANIFEST_INVALID", err.Error())
			}
		}
		tenantID := ""
		manifestHash := outcome.Manifest.Hash()
		if _, _, _, err := s.ensureIdentity(ctx, input.ID, "", "", tenantID, outcome, manifestHash); err != nil {
			return nil, err
		}
		// ensureIdentity created a NEW principal; re-point the definition at
		// the new manifest and pend the ORIGINAL principal below.
	}

	if len(fields) > 0 {
		if err := s.defs.UpdateDefinition(ctx, input.ID, fields); err != nil {
			return nil, err
		}
	}

	if manifestChanged {
		if principal, err := s.principals.GetPrincipalByDefinition(ctx, input.ID); err == nil && principal != nil {
			if _, err := s.principals.UpdatePrincipalStatus(ctx, principal.ID, string(identity.StatusPendingApproval), "manifest edited — re-approval required"); err != nil {
				return nil, err
			}
		}
		if err := s.defs.UpdateDefinition(ctx, input.ID, map[string]any{"status": string(identity.StatusPendingApproval)}); err != nil {
			return nil, err
		}
		if wfID := s.reg.forget(input.ID); wfID != "" {
			s.runtime.Deregister(wfID)
		}
		return document.New(&WorkflowMessageOutput{Message: "workflow updated; pending re-approval"}), nil
	}

	// If nodes/edges changed, re-register with the runtime
	if input.Nodes != nil || input.Edges != nil {
		nodes, err := toCompilerNodes(input.Nodes)
		if err != nil {
			return nil, common.NewSystemError("WORKFLOW_INVALID_NODES", fmt.Sprintf("invalid nodes: %v", err))
		}
		edges, err := toCompilerEdges(input.Edges)
		if err != nil {
			return nil, common.NewSystemError("WORKFLOW_INVALID_EDGES", fmt.Sprintf("invalid edges: %v", err))
		}

		wf, err := compiler.Compile(nodes, edges, nil)
		if err != nil {
			return nil, common.NewSystemError("WORKFLOW_COMPILE_FAILED", fmt.Sprintf("compile failed: %v", err))
		}

		// Claim the new pipeline IDs before touching the runtime; on
		// conflict nothing changes (the old version stays live).
		if !s.reg.pipelineIDsFree(input.ID, workflowPipelineIDs(wf)) {
			owner := s.pipelineOwner(workflowPipelineIDs(wf))
			return nil, common.NewSystemError("WORKFLOW_PIPELINE_ID_CONFLICT", fmt.Sprintf("trigger node id already used by definition %q", owner))
		}

		// Deregister the OLD compiled workflow, not the definition ID — the
		// compiled ID changes on every recompile, so the old version must be
		// resolved through the registry or it stays live alongside the new.
		if oldWfID := s.reg.forget(input.ID); oldWfID != "" {
			s.runtime.Deregister(oldWfID)
		}
		if err := s.runtime.Register(wf, hermesruntime.RegisterOptions{
			Mode: hermesruntime.Mode{Type: "serialized"},
		}); err != nil {
			return nil, common.NewSystemError("WORKFLOW_REGISTER_FAILED", fmt.Sprintf("register failed: %v", err))
		}
		s.reg.track(input.ID, wf.ID, workflowPipelineIDs(wf))
	}

	return document.New(&WorkflowMessageOutput{Message: "workflow updated"}), nil
}

// ListDefinitions lists all stored workflow definitions.
//
// @hestia.register(
//
//	name="system:workflows:definition:list",
//	intent="read",
//	rule="root",
//	description="List all workflow definitions",
//
// )
func (s *WorkflowsService) ListDefinitions(ctx context.Context, msg abstract.Message, input *WorkflowDefinitionListInput) ([]*document.Document, error) {
	docs, err := s.defs.ListDefinitions(ctx)
	if err != nil {
		return nil, err
	}
	return docs, nil
}

// GetDefinition returns a single workflow definition.
//
// @hestia.register(
//
//	name="system:workflows:definition:get",
//	intent="read",
//	rule="root",
//	description="Get a workflow definition by ID",
//	resource_id="id",
//
// )
func (s *WorkflowsService) GetDefinition(ctx context.Context, msg abstract.Message, input *WorkflowDefinitionGetInput) (*WorkflowDefinitionView, error) {
	if input.ID == "" {
		return nil, common.NewSystemError("WORKFLOW_ID_REQUIRED", "id is required")
	}

	doc, err := s.defs.GetDefinition(ctx, input.ID)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, common.NewSystemError("WORKFLOW_NOT_FOUND", fmt.Sprintf("workflow definition %q not found", input.ID))
	}

	var view WorkflowDefinitionView
	if err := doc.BindTo(&view); err != nil {
		return nil, err
	}
	view.ID = doc.ID()
	return document.New(&view), nil
}

// Run compiles and executes a workflow graph ad-hoc.
//
// @hestia.register(
//
//	name="system:workflows:runtime:run",
//	intent="create",
//	rule="root",
//	description="Compile and run a workflow graph",
//
// )
func (s *WorkflowsService) Run(ctx context.Context, msg abstract.Message, input *WorkflowRunInput) (*WorkflowRunStartedView, error) {
	nodes, err := toCompilerNodes(input.Nodes)
	if err != nil {
		return nil, common.NewSystemError("WORKFLOW_INVALID_NODES", fmt.Sprintf("invalid nodes: %v", err))
	}
	edges, err := toCompilerEdges(input.Edges)
	if err != nil {
		return nil, common.NewSystemError("WORKFLOW_INVALID_EDGES", fmt.Sprintf("invalid edges: %v", err))
	}

	result, err := s.runtime.Run(ctx, nodes, edges)
	if err != nil {
		return nil, common.NewSystemError("WORKFLOW_RUN_FAILED", fmt.Sprintf("run failed: %v", err))
	}

	return document.New(&WorkflowRunStartedView{
		RunID: result.RunID,
	}), nil
}

// EmitEvent dispatches a trigger event to the workflow runtime bus.
//
// @hestia.register(
//
//	name="system:workflows:runtime:events",
//	intent="create",
//	rule="root",
//	description="Emit a trigger event to the workflow runtime",
//
// )
func (s *WorkflowsService) EmitEvent(ctx context.Context, msg abstract.Message, input *WorkflowEventInput) (*WorkflowEventEmittedView, error) {
	if input.Type == "" {
		return nil, common.NewSystemError("WORKFLOW_EVENT_TYPE_REQUIRED", "event type is required")
	}

	// Per-workflow burst gate (consequence matrix row 2): reject NEW starts
	// when the bucket is empty. In-flight runs are not paused — only Hermes'
	// Options.MaxActiveRuns governs the global side.
	if err := s.gateEmit(ctx, input.Type); err != nil {
		return nil, common.NewSystemError("WORKFLOW_RATE_LIMITED", err.Error())
	}

	s.runtime.Bus().Emit(ctx, input.Type, events.PipelineEvent{
		Payload: input.Payload,
	})

	return document.New(&WorkflowEventEmittedView{OK: true}), nil
}

// Abort stops a running pipeline.
//
// @hestia.register(
//
//	name="system:workflows:runtime:abort",
//	intent="delete",
//	rule="root",
//	description="Abort a running workflow",
//	resource_id="run_id",
//
// )
func (s *WorkflowsService) Abort(ctx context.Context, msg abstract.Message, input *WorkflowAbortInput) (*WorkflowAbortedView, error) {
	if input.RunID == "" {
		return nil, common.NewSystemError("WORKFLOW_RUN_ID_REQUIRED", "run_id is required")
	}

	s.runtime.AbortRun(input.RunID)

	return document.New(&WorkflowAbortedView{OK: true}), nil
}

// ListRuns lists all execution runs.
//
// @hestia.register(
//
//	name="system:workflows:run:list",
//	intent="read",
//	rule="root",
//	description="List all workflow runs",
//
// )
func (s *WorkflowsService) ListRuns(ctx context.Context, msg abstract.Message, input *WorkflowRunListInput) ([]*document.Document, error) {
	metas, err := s.runtime.ListRuns(ctx)
	if err != nil {
		return nil, err
	}

	docs := make([]*document.Document, 0, len(metas))
	for _, m := range metas {
		view := map[string]any{
			"run_id":      m.RunID,
			"pipeline_id": m.PipelineID,
			"start_time":  m.StartTime,
			"end_time":    m.EndTime,
			"event_count": m.EventCount,
			"status":      string(m.Status),
			"metadata":    m.Metadata,
		}
		docs = append(docs, document.NewRecordView(view))
	}
	return docs, nil
}

// GetRun returns metadata for a single run.
//
// @hestia.register(
//
//	name="system:workflows:run:get",
//	intent="read",
//	rule="root",
//	description="Get workflow run metadata",
//	resource_id="run_id",
//
// )
func (s *WorkflowsService) GetRun(ctx context.Context, msg abstract.Message, input *WorkflowRunGetInput) (*WorkflowRunMetadataView, error) {
	if input.RunID == "" {
		return nil, common.NewSystemError("WORKFLOW_RUN_ID_REQUIRED", "run_id is required")
	}

	meta, err := s.runtime.GetRunMeta(ctx, input.RunID)
	if err != nil {
		return nil, common.NewSystemError("WORKFLOW_RUN_NOT_FOUND", fmt.Sprintf("run %q not found", input.RunID))
	}

	return document.New(&WorkflowRunMetadataView{
		RunID:      meta.RunID,
		PipelineID: meta.PipelineID,
		StartTime:  meta.StartTime,
		EndTime:    meta.EndTime,
		EventCount: meta.EventCount,
		Status:     string(meta.Status),
		Metadata:   meta.Metadata,
	}), nil
}

// GetOutcome returns the settlement status of a run.
//
// @hestia.register(
//
//	name="system:workflows:run:outcome",
//	intent="read",
//	rule="root",
//	description="Get workflow run outcome",
//	resource_id="run_id",
//
// )
func (s *WorkflowsService) GetOutcome(ctx context.Context, msg abstract.Message, input *WorkflowRunOutcomeInput) (*WorkflowRunOutcomeView, error) {
	if input.RunID == "" {
		return nil, common.NewSystemError("WORKFLOW_RUN_ID_REQUIRED", "run_id is required")
	}

	outcome, ok := s.runtime.GetRunOutcome(input.RunID)
	if !ok {
		return nil, common.NewSystemError("WORKFLOW_RUN_NOT_FOUND", fmt.Sprintf("run %q not found or not completed", input.RunID))
	}

	var errStr string
	if outcome.Error != nil {
		errStr = outcome.Error.Error()
	}

	return document.New(&WorkflowRunOutcomeView{
		OK:         outcome.OK,
		RunID:      outcome.RunID,
		Status:     outcome.Status,
		FinalState: outcome.FinalState,
		Error:      errStr,
	}), nil
}

// GetRunEvents returns timeline events for a run.
//
// @hestia.register(
//
//	name="system:workflows:run:events",
//	intent="read",
//	rule="root",
//	description="Get timeline events for a workflow run",
//	resource_id="run_id",
//
// )
func (s *WorkflowsService) GetRunEvents(ctx context.Context, msg abstract.Message, input *WorkflowRunEventsInput) (*WorkflowRunEventsView, error) {
	if input.RunID == "" {
		return nil, common.NewSystemError("WORKFLOW_RUN_ID_REQUIRED", "run_id is required")
	}

	timelineEvents, err := s.runtime.GetEvents(ctx, input.RunID, 0, 10000)
	if err != nil {
		return nil, common.NewSystemError("WORKFLOW_RUN_EVENTS_FAILED", fmt.Sprintf("failed to get events: %v", err))
	}

	eventsOut := make([]map[string]any, 0, len(timelineEvents))
	for _, e := range timelineEvents {
		eventsOut = append(eventsOut, map[string]any{
			"run_id":    e.RunID,
			"seq":       e.Seq,
			"timestamp": e.Timestamp,
			"source":    string(e.Source),
			"type":      e.Type,
			"payload":   e.Payload,
			"delta":     e.Delta,
		})
	}

	return document.New(&WorkflowRunEventsView{Events: eventsOut}), nil
}

// GetRunStore returns the live state of a run.
//
// @hestia.register(
//
//	name="system:workflows:run:store",
//	intent="read",
//	rule="root",
//	description="Get the live state of a workflow run",
//	resource_id="run_id",
//
// )
func (s *WorkflowsService) GetRunStore(ctx context.Context, msg abstract.Message, input *WorkflowRunStoreInput) (*WorkflowRunStoreView, error) {
	if input.RunID == "" {
		return nil, common.NewSystemError("WORKFLOW_RUN_ID_REQUIRED", "run_id is required")
	}

	store := s.runtime.Store(input.RunID)
	if store == nil {
		return nil, common.NewSystemError("WORKFLOW_RUN_NOT_FOUND", fmt.Sprintf("run %q not found", input.RunID))
	}

	state := make(map[string]any)
	// Read all keys from the store
	_ = store.Update(ctx, func(m map[string]any) error {
		for k, v := range m {
			state[k] = v
		}
		return nil
	})

	return document.New(&WorkflowRunStoreView{State: state}), nil
}

// ---------------------------------------------------------------------------
// SSE streaming
// ---------------------------------------------------------------------------

// Stream streams timeline events for a run in real-time via SSE.
//
// It first replays all existing events, then subscribes to the runtime event
// bus and forwards new events as they arrive. The stream closes automatically
// on terminal events (pipeline:success, pipeline:failure, pipeline:pause) or
// when the client disconnects.
//
// @hestia.register(
//
//	name="system:workflows:run:stream",
//	intent="stream",
//	rule="root",
//	description="Stream workflow run events in real-time via SSE",
//	resource_id="run_id",
//
// )
func (s *WorkflowsService) Stream(ctx context.Context, msg abstract.Message, input *WorkflowRunStreamInput) (*abstract.Result, error) {
	if input.RunID == "" {
		return nil, common.NewSystemError("WORKFLOW_RUN_ID_REQUIRED", "run_id is required")
	}

	// Verify the run exists
	meta, err := s.runtime.GetRunMeta(ctx, input.RunID)
	if err != nil {
		return nil, common.NewSystemError("WORKFLOW_RUN_NOT_FOUND", fmt.Sprintf("run %q not found", input.RunID))
	}

	sink := streamsink.New[*document.Document](64)

	go func() {
		defer sink.Close()

		// Subscribe before replaying so events emitted between the replay
		// snapshot and the live subscription are not lost. They are buffered
		// here and de-duplicated against the replay by timestamp below.
		live := make(chan events.PipelineEvent, 256)
		cbCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		unsub := s.runtime.Bus().Subscribe("*", func(_ context.Context, evt events.PipelineEvent) error {
			if evt.RunID != input.RunID {
				return nil
			}
			select {
			case live <- evt:
			case <-cbCtx.Done():
			}
			return nil
		})
		defer unsub()

		seen := make(map[int64]bool)

		// Phase 1: Replay existing events
		existingEvents, err := s.runtime.GetEvents(ctx, input.RunID, 0, 0)
		if err == nil {
			for _, e := range existingEvents {
				seen[e.Timestamp] = true
				doc := document.NewRecordView(timelineEventToMap(e), ctx)
				if !sink.Send(ctx, doc) {
					return
				}
			}
		}

		// If run is already terminal, no need to stream live events.
		if meta.Status != "recording" {
			return
		}

		// Phase 2: Drain live bus events. Events buffered during replay are
		// de-duplicated against the replay snapshot by timestamp.
		for {
			select {
			case evt := <-live:
				if seen[evt.Timestamp] {
					continue
				}
				seen[evt.Timestamp] = true
				if !sink.Send(ctx, document.NewRecordView(pipelineEventToMap(evt), ctx)) {
					return
				}
				if isTerminal(evt.Type) {
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}()

	return &abstract.Result{DocumentChannel: sink.Channel()}, nil
}

// timelineEventToMap converts a timeline.TimelineEvent to a JSON-serializable map.
func timelineEventToMap(e timeline.TimelineEvent) map[string]any {
	m := map[string]any{
		"runId":     e.RunID,
		"seq":       e.Seq,
		"timestamp": e.Timestamp,
		"source":    string(e.Source),
		"type":      e.Type,
		"path":      e.Path,
	}
	if e.Payload != nil {
		m["payload"] = e.Payload
	}
	if e.Delta != nil {
		m["delta"] = e.Delta
	}
	return m
}

// pipelineEventToMap converts a live hermes bus event to a JSON-serializable map.
func pipelineEventToMap(evt events.PipelineEvent) map[string]any {
	m := map[string]any{
		"runId":      evt.RunID,
		"type":       evt.Type,
		"timestamp":  evt.Timestamp,
		"pipelineId": evt.PipelineID,
		"path":       evt.Path,
	}
	if evt.Payload != nil {
		m["payload"] = evt.Payload
	}
	if evt.Duration > 0 {
		m["duration"] = evt.Duration
	}
	return m
}

// isTerminal reports whether a pipeline event ends the run.
func isTerminal(eventType string) bool {
	return eventType == "pipeline:success" || eventType == "pipeline:failure" || eventType == "pipeline:pause"
}

// ---------------------------------------------------------------------------
// Node registry
// ---------------------------------------------------------------------------

// ListRegisteredNodeKinds returns all registered workflow node type definitions.
//
// @hestia.register(
//
//	name="system:workflows:registry:list",
//	intent="read",
//	rule="root",
//	description="List all registered workflow node kind definitions",
//
// )
func (s *WorkflowsService) ListRegisteredNodeKinds(_ context.Context, _ abstract.Message, _ *WorkflowRegistryListInput) (*NodeRegistryListView, error) {
	reg := nodekit.Registry()
	out := make([]NodeDefinitionView, 0, len(reg))
	for _, def := range reg {
		out = append(out, nodeDefToView(def))
	}
	return document.New(&NodeRegistryListView{Nodes: out}), nil
}

// GetRegisteredNodeKind returns a single node definition by kind.
//
// @hestia.register(
//
//	name="system:workflows:registry:get",
//	intent="read",
//	rule="root",
//	description="Get a single workflow node kind definition",
//	resource_id="kind",
//
// )
func (s *WorkflowsService) GetRegisteredNodeKind(_ context.Context, _ abstract.Message, input *WorkflowRegistryGetInput) (*NodeRegistryGetView, error) {
	if input.Kind == "" {
		return nil, common.NewSystemError("WORKFLOW_NODE_KIND_REQUIRED", "kind is required")
	}
	def, ok := nodekit.Get(input.Kind)
	if !ok {
		return nil, common.NewSystemError("WORKFLOW_NODE_KIND_NOT_FOUND", "node kind "+input.Kind+" is not registered")
	}
	return document.New(&NodeRegistryGetView{NodeDefinitionView: nodeDefToView(def)}), nil
}

// NodeHandlesJS returns the raw JS object literal mapping each node kind to its
// handle computation function, matching the contract: new Function("return (" + code + ")")().
// The client evals this once and caches the resulting map.
//
// @hestia.register(
//
//	name="system:workflows:registry:handles",
//	intent="read",
//	rule="root",
//	description="Get the raw JS handle computation functions for all node kinds",
//
// )
func (s *WorkflowsService) NodeHandlesJS(_ context.Context, _ abstract.Message, _ *WorkflowRegistryHandlesInput) (*WorkflowRegistryHandlesView, error) {
	reg := nodekit.Registry()
	kinds := make([]string, 0, len(reg))
	for k := range reg {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)

	entries := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		def := reg[kind]
		if def.HandlesJS == "" {
			continue
		}
		entries = append(entries, fmt.Sprintf("%s: %s", strconv.Quote(kind), def.HandlesJS))
	}

	code := "{\n" + strings.Join(entries, ",\n") + "\n}"
	return document.New(&WorkflowRegistryHandlesView{Code: code}), nil
}

// ---------------------------------------------------------------------------
// Runtime convenience methods
// ---------------------------------------------------------------------------

// RuntimeHas checks whether a workflow is registered in the runtime.
//
// @hestia.register(
//
//	name="system:workflows:runtime:has",
//	intent="read",
//	rule="root",
//	description="Check if a workflow is registered in the runtime",
//	resource_id="id",
//
// )
func (s *WorkflowsService) RuntimeHas(_ context.Context, _ abstract.Message, input *WorkflowRuntimeHasInput) (*WorkflowRuntimeHasView, error) {
	if input.ID == "" {
		return nil, common.NewSystemError("WORKFLOW_ID_REQUIRED", "id is required")
	}
	// Accept either a definition ID (translated through the registry) or a
	// raw Hermes workflow ID. Hermes mints a fresh workflow ID on every
	// compile, so the definition ID is the only stable handle callers have.
	wfID := s.reg.workflowID(input.ID)
	if wfID == "" {
		wfID = input.ID
	}
	return document.New(&WorkflowRuntimeHasView{Has: s.runtime.HasWorkflow(wfID)}), nil
}

// RuntimeListWorkflows returns IDs of all registered (active) workflows.
//
// @hestia.register(
//
//	name="system:workflows:runtime:list",
//	intent="read",
//	rule="root",
//	description="List IDs of all registered (active) workflows",
//
// )
func (s *WorkflowsService) RuntimeListWorkflows(_ context.Context, _ abstract.Message, _ *WorkflowRuntimeListInput) (*WorkflowRuntimeListView, error) {
	// Report stable definition IDs (the registry's reverse mapping) instead
	// of Hermes' per-compile workflow UUIDs, which change on every restart.
	wfIDs := s.runtime.ListWorkflows()
	out := make([]string, 0, len(wfIDs))
	for _, wfID := range wfIDs {
		if defID := s.reg.definitionID(wfID); defID != "" {
			out = append(out, defID)
		} else {
			out = append(out, wfID)
		}
	}
	sort.Strings(out)
	return document.New(&WorkflowRuntimeListView{WorkflowIDs: out}), nil
}

// RuntimeInvoke directly invokes a registered workflow's trigger.
//
// @hestia.register(
//
//	name="system:workflows:runtime:invoke",
//	intent="create",
//	rule="root",
//	description="Invoke a registered workflow's trigger directly",
//
// )
func (s *WorkflowsService) RuntimeInvoke(_ context.Context, _ abstract.Message, input *WorkflowRuntimeInvokeInput) (*WorkflowRuntimeInvokeView, error) {
	if input.WorkflowID == "" {
		return nil, common.NewSystemError("WORKFLOW_ID_REQUIRED", "workflow_id is required")
	}
	if input.TriggerID == "" {
		return nil, common.NewSystemError("WORKFLOW_TRIGGER_ID_REQUIRED", "trigger_id is required")
	}
	result := s.runtime.Invoke(input.WorkflowID, input.TriggerID, events.PipelineEvent{
		Payload: input.Payload,
	})
	v := &WorkflowRuntimeInvokeView{
		RunID:  result.RunID,
		Status: result.Status,
		OK:     result.OK,
	}
	if result.Error != nil {
		v.Error = result.Error.Error()
	}
	return document.New(v), nil
}

// RuntimeResume resumes a paused run with the given event payload.
//
// @hestia.register(
//
//	name="system:workflows:runtime:resume",
//	intent="create",
//	rule="root",
//	description="Resume a paused workflow run",
//
// )
func (s *WorkflowsService) RuntimeResume(ctx context.Context, _ abstract.Message, input *WorkflowRuntimeResumeInput) (*WorkflowRuntimeResumeView, error) {
	if input.RunID == "" {
		return nil, common.NewSystemError("WORKFLOW_RUN_ID_REQUIRED", "run_id is required")
	}
	// Re-validate the frozen principal against current policy BEFORE the
	// resume: fail closed on revoked capabilities or manifest drift (spec
	// Phase 3 gate). Suspended principals refuse here too.
	if s.resolver != nil {
		if _, err := s.resolver.RevalidateForResume(ctx, input.RunID); err != nil {
			return nil, common.NewSystemError("WORKFLOW_RESUME_DENIED", err.Error())
		}
	}
	result := s.runtime.Resume(input.RunID, input.Payload)
	v := &WorkflowRuntimeResumeView{
		RunID:  result.RunID,
		Status: result.Status,
		OK:     result.OK,
	}
	if result.Error != nil {
		v.Error = result.Error.Error()
	}
	return document.New(v), nil
}

// nodeDefToView converts a nodekit.NodeDefinition into a wire-safe view.
func nodeDefToView(def nodekit.NodeDefinition) NodeDefinitionView {
	v := NodeDefinitionView{
		Kind:        def.Kind,
		Label:       def.Label,
		Description: def.Description,
		Icon:        def.Icon,
		Scope:       def.Scope,
		Type:        def.Type,
		BodyHandle:  def.BodyHandle,
	}
	if len(def.ConfigSchema) > 0 {
		var m map[string]any
		if json.Unmarshal(def.ConfigSchema, &m) == nil {
			v.ConfigSchema = m
		}
	}
	if len(def.Requirements) > 0 {
		reqs := make([]map[string]any, len(def.Requirements))
		for i, r := range def.Requirements {
			b, _ := json.Marshal(r)
			var m map[string]any
			json.Unmarshal(b, &m)
			reqs[i] = m
		}
		v.Requirements = reqs
	}
	return v
}

// toCompilerNodes converts raw JSON maps to compiler.Node structs.
func toCompilerNodes(raw []map[string]any) ([]compiler.Node, error) {
	nodes := make([]compiler.Node, 0, len(raw))
	for i, r := range raw {
		n := compiler.Node{
			ID:       getString(r, "id"),
			Type:     compiler.NodeType(getString(r, "type")),
			ParentID: getString(r, "parentId"),
		}
		// kind lives under data in the client-side graph format
		if n.Kind = getString(r, "kind"); n.Kind == "" {
			if data, ok := r["data"].(map[string]any); ok {
				n.Kind = getString(data, "kind")
			}
		}
		if n.ID == "" {
			return nil, fmt.Errorf("node %d missing id", i)
		}
		if pos, ok := r["position"].(map[string]any); ok {
			n.Position.X = getFloat(pos, "x")
			n.Position.Y = getFloat(pos, "y")
		}
		if cfg, ok := r["config"].(map[string]any); ok {
			n.Config = cfg
		} else if data, ok := r["data"].(map[string]any); ok {
			if cfg, ok := data["config"].(map[string]any); ok {
				n.Config = cfg
			}
		}
		nodes = append(nodes, n)
	}
	return nodes, nil
}

// toCompilerEdges converts raw JSON maps to compiler.Edge structs.
func toCompilerEdges(raw []map[string]any) ([]compiler.Edge, error) {
	edges := make([]compiler.Edge, 0, len(raw))
	for i, r := range raw {
		e := compiler.Edge{
			ID:           getString(r, "id"),
			Source:       getString(r, "source"),
			Target:       getString(r, "target"),
			SourceHandle: getString(r, "sourceHandle"),
			Role:         compiler.EdgeRole(getString(r, "role")),
		}
		if e.Source == "" || e.Target == "" {
			return nil, fmt.Errorf("edge %d missing source or target", i)
		}
		if e.Role == "" {
			e.Role = compiler.EdgeFlow
		}
		edges = append(edges, e)
	}
	return edges, nil
}

// toMapSlice normalises a stored workflow field (nodes/edges) into a slice of
// maps. Stored definitions come back from Anansi as `[]any` (or any other
// concrete slice type depending on the codec), and older records may hold an
// empty object. A JSON round-trip keeps this tolerant of both.
func toMapSlice(raw any) ([]map[string]any, error) {
	if raw == nil {
		return nil, nil
	}
	if v, ok := raw.([]map[string]any); ok {
		return v, nil
	}
	if v, ok := raw.(map[string]any); ok && len(v) == 0 {
		return nil, nil
	}

	b, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("marshal: %w", err)
	}
	var out []map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("expected an array of objects: %w", err)
	}
	return out, nil
}

func getString(m map[string]any, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func getFloat(m map[string]any, key string) float64 {
	if v, ok := m[key]; ok {
		switch n := v.(type) {
		case float64:
			return n
		case int:
			return float64(n)
		}
	}
	return 0
}

// RebuildRegistrations re-registers every persisted definition with the
// Hermes runtime. It runs at holder Start (SystemModule.Start) and is what
// binds Hermes' Recover-staged pauses to their owning workflows — binding is
// first-match by pipeline ID, so definitions register in a deterministic
// order (sorted by definition ID) and pipeline-ID collisions are refused.
//
// A definition that fails to compile or register is logged and counted as
// failed (visible via runtime:health) but does not abort the rebuild: one
// broken definition must not take every other workflow down. The holder
// separately fails Start when staged pauses remain unbound.
func (s *WorkflowsService) RebuildRegistrations(ctx context.Context) error {
	docs, err := s.defs.ListDefinitions(ctx)
	if err != nil {
		return fmt.Errorf("list workflow definitions: %w", err)
	}

	sort.Slice(docs, func(i, j int) bool {
		return docs[i].ID() < docs[j].ID()
	})

	var failed []string
	registered := make([]string, 0, len(docs))
	for _, doc := range docs {
		defID := doc.ID()
		// Already registered in this process (e.g. the operator registered
		// it via the message handler before Start): re-registering would
		// compile a NEW workflow (fresh Hermes ID) and double the live
		// workflows. Skip — the registry's mapping is authoritative.
		if s.reg.workflowID(defID) != "" {
			registered = append(registered, defID)
			continue
		}
		if _, err := s.rebuildOne(ctx, defID, doc); err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", defID, err))
			continue
		}
		registered = append(registered, defID)
	}

	// Publish rebuild stats to the holder (nil in the ForTest construction
	// path, where the holder does not exist).
	if s.holder != nil {
		s.holder.RecordRebuild(registered, failed)
	}

	if len(failed) > 0 {
		return fmt.Errorf("workflow startup rebuild: %d of %d definition(s) failed: %s",
			len(failed), len(docs), strings.Join(failed, "; "))
	}
	return nil
}

// rebuildOne compiles and registers a single persisted definition.
func (s *WorkflowsService) rebuildOne(ctx context.Context, defID string, doc *document.Document) (*pipeline.Workflow, error) {
	rawNodes, err := doc.Get("nodes")
	if err != nil {
		return nil, fmt.Errorf("read nodes: %w", err)
	}
	rawEdges, err := doc.Get("edges")
	if err != nil {
		return nil, fmt.Errorf("read edges: %w", err)
	}
	nodes, err := toMapSlice(rawNodes)
	if err != nil {
		return nil, fmt.Errorf("normalize nodes: %w", err)
	}
	edges, err := toMapSlice(rawEdges)
	if err != nil {
		return nil, fmt.Errorf("normalize edges: %w", err)
	}

	compilerNodes, err := toCompilerNodes(nodes)
	if err != nil {
		return nil, fmt.Errorf("parse nodes: %w", err)
	}
	compilerEdges, err := toCompilerEdges(edges)
	if err != nil {
		return nil, fmt.Errorf("parse edges: %w", err)
	}

	wf, err := compiler.Compile(compilerNodes, compilerEdges, nil)
	if err != nil {
		return nil, fmt.Errorf("compile: %w", err)
	}

	// First-match pause binding makes a shared pipeline ID a correctness
	// hazard, not just a nuisance: the wrong definition could claim a
	// paused run. Refuse duplicates instead.
	if !s.reg.pipelineIDsFree(defID, workflowPipelineIDs(wf)) {
		return nil, fmt.Errorf("pipeline id conflict with definition %q", s.pipelineOwner(workflowPipelineIDs(wf)))
	}

	// Skip inert definitions: pending_approval / rejected / suspended /
	// revoked principals must not arm (fail closed). Their paused runs stay
	// staged and unbindable, which the holder's PendingPauses check reports.
	if s.principals != nil {
		principal, err := s.principals.GetPrincipalByDefinition(ctx, defID)
		if err == nil && principal != nil && identity.PrincipalStatus(principal.Status) != identity.StatusActive {
			return nil, fmt.Errorf("principal is %s — workflow not armed", principal.Status)
		}
	}

	hooks := s.runtimeHooks(defID, "")
	if err := s.runtime.Register(wf, hermesruntime.RegisterOptions{
		Mode:       hermesruntime.Mode{Type: "serialized"},
		OnPrepare:  hooks.onPrepare(s),
		OnComplete: hooks.onComplete(s),
		OnPause:    hooks.onPause(s),
		OnResume:   hooks.onResume(s),
	}); err != nil {
		return nil, fmt.Errorf("register: %w", err)
	}
	if !s.reg.track(defID, wf.ID, workflowPipelineIDs(wf)) {
		s.runtime.Deregister(wf.ID)
		return nil, fmt.Errorf("pipeline id conflict with definition %q", s.pipelineOwner(workflowPipelineIDs(wf)))
	}
	return wf, nil
}

// RuntimeHealth exposes the Hermes runtime snapshot plus the Hestia-side
// startup rebuild stats.
//
// @hestia.register(
//
//	name="system:workflows:runtime:health",
//	intent="read",
//	rule="root",
//	description="Workflow runtime health: run bookkeeping, retention posture, and startup rebuild stats",
//
// )
func (s *WorkflowsService) RuntimeHealth(ctx context.Context, _ abstract.Message, _ *WorkflowRuntimeHealthInput) (*WorkflowRuntimeHealthView, error) {
	if s.holder == nil {
		// Test construction path without a holder: report Hermes-only health.
		h := s.runtime.Health(ctx) // type inferred; not nameable from outside hermes
		v := &WorkflowRuntimeHealthView{
			ActiveRuns:           h.ActiveRuns,
			PausedRuns:           h.PausedRuns,
			PendingPauses:        h.PendingPauses,
			CachedRunMetas:       h.CachedRunMetas,
			CachedOutcomes:       h.CachedOutcomes,
			LiveStores:           h.LiveStores,
			UptimeMs:             durationToMs(h.Uptime),
			JanitorRunning:       h.JanitorRunning,
			StoreGraceMs:         durationToMs(h.StoreGrace),
			RunHistoryTTLms:      durationToMs(h.RunHistoryTTL),
			MaxLogAgeMs:          durationToMs(h.MaxLogAge),
			DefinitionPolicy:     h.DefinitionPolicy,
			FoldSnapshotsEnabled: h.FoldSnapshotsEnabled,
			LogBackend:           h.LogBackend,
		}
		return document.New(v), nil
	}
	h, stats := s.holder.Health(ctx)
	v := &WorkflowRuntimeHealthView{
		ActiveRuns:            h.ActiveRuns,
		PausedRuns:            h.PausedRuns,
		PendingPauses:         h.PendingPauses,
		CachedRunMetas:        h.CachedRunMetas,
		CachedOutcomes:        h.CachedOutcomes,
		LiveStores:            h.LiveStores,
		UptimeMs:              durationToMs(h.Uptime),
		JanitorRunning:        h.JanitorRunning,
		StoreGraceMs:          durationToMs(h.StoreGrace),
		RunHistoryTTLms:       durationToMs(h.RunHistoryTTL),
		MaxLogAgeMs:           durationToMs(h.MaxLogAge),
		DefinitionPolicy:      h.DefinitionPolicy,
		FoldSnapshotsEnabled:  h.FoldSnapshotsEnabled,
		LogBackend:            h.LogBackend,
		RegisteredDefinitions: stats.RegisteredIDs,
		FailedDefinitions:     stats.FailedIDs,
		RebuildError:          stats.RebuildError,
		RebuiltAtMs:           stats.StartedAt.UnixMilli(),
	}
	// Phase 6 posture: pool saturation, capability-token count, durable
	// suspensions.
	if pools := s.holder.Pools(); pools != nil {
		for _, pool := range pools.Saturation() {
			if pool.Saturated {
				v.TierPoolsSaturated = append(v.TierPoolsSaturated, string(pool.Tier))
			}
		}
	}
	if s.registry != nil {
		v.CapabilityTokens = len(s.registry.SortedTokens())
	}
	if s.principals != nil {
		q := query.NewQueryBuilder().Where("status").Eq(string(identity.StatusSuspended)).Build()
		if rows, err := s.principals.Read(ctx, &q); err == nil {
			v.SuspendedPrincipals = len(rows)
		}
	}
	return document.New(v), nil
}

// RuntimeStorage reports the durable action log footprint.
//
// @hestia.register(
//
//	name="system:workflows:runtime:storage",
//	intent="read",
//	rule="root",
//	description="Durable workflow action log storage usage (runs, entries, bytes)",
//
// )
func (s *WorkflowsService) RuntimeStorage(ctx context.Context, _ abstract.Message, _ *WorkflowRuntimeStorageInput) (*WorkflowRuntimeStorageView, error) {
	usage, err := s.runtime.StorageUsage(ctx)
	if err != nil {
		return nil, common.NewSystemError("WORKFLOW_STORAGE_USAGE_FAILED", fmt.Sprintf("storage usage failed: %v", err))
	}
	return document.New(&WorkflowRuntimeStorageView{
		Runs:    usage.Runs,
		Entries: usage.Entries,
		Bytes:   usage.Bytes,
	}), nil
}

// durationToMs renders a duration as milliseconds (0 stays 0).
func durationToMs(d time.Duration) int64 {
	if d <= 0 {
		return 0
	}
	return int64(d / time.Millisecond)
}
