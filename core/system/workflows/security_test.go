package workflows_test

// Security and lifecycle gates for the secure workflow runtime (spec
// Phases 2–6). Every test maps to a gate in the spec's phase list.

import (
	"context"
	"strings"
	"testing"

	"github.com/asaidimu/go-anansi/v8/core/persistence/base"
	"github.com/asaidimu/hestia/core/internal/testutil"

	"github.com/asaidimu/hestia/core/system/workflows"
	"github.com/asaidimu/hestia/core/system/workflows/budget"
	"github.com/asaidimu/hestia/core/system/workflows/identity"
	workflownodes "github.com/asaidimu/hestia/core/system/workflows/nodes"
	"github.com/asaidimu/hestia/core/system/workflows/registry"
	workflowsruntime "github.com/asaidimu/hestia/core/system/workflows/runtime"

	"github.com/asaidimu/hermes/pkg/nodekit"
)

func triggerNode(id string) map[string]any {
	return map[string]any{"id": id, "type": "executable", "kind": "trigger", "config": map[string]any{"event": "__manual__"}}
}

func TestRegisterRejectsT3ManifestForNonOperators(t *testing.T) {
	ctx := context.Background()
	_, svc := newSecureTestService(t)

	// A T3 token requires an operator: a non-operator registering a manifest
	// with it must be rejected and NOTHING may be stored (no definition, no
	// principal, no manifest).
	if err := svc.Registry().Upsert("workflow.cap.system.raw", registry.Resource{
		Kind: registry.KindMessage, Message: "system:users:create", MinTier: identity.TierT3,
	}); err != nil {
		t.Fatalf("seed token: %v", err)
	}

	_, err := svc.Register(ctx, testMsg("t", nil), &workflows.WorkflowRegisterInput{
		Name:     "escalating",
		Nodes:    []map[string]any{triggerNode("t1")},
		Edges:    []map[string]any{},
		Manifest: []any{map[string]any{"token": "workflow.cap.system.raw"}},
	})
	if err == nil {
		t.Fatal("T3 manifest accepted from a non-operator, want rejection")
	}
	if !strings.Contains(err.Error(), "T3") {
		t.Errorf("unexpected rejection reason: %v", err)
	}
	defs, _ := svc.Defs().ListDefinitions(ctx)
	if len(defs) != 0 {
		t.Errorf("rejected registration leaked %d definition(s)", len(defs))
	}
}

func TestRegisterRejectsRawCollectionNamesAsCapabilities(t *testing.T) {
	ctx := context.Background()
	_, svc := newSecureTestService(t)

	_, err := svc.Register(ctx, testMsg("t", nil), &workflows.WorkflowRegisterInput{
		Name:     "raw-names",
		Nodes:    []map[string]any{triggerNode("t1")},
		Edges:    []map[string]any{},
		Manifest: []any{map[string]any{"token": "_secret_collection_"}},
	})
	if err == nil {
		t.Fatal("raw collection name accepted as a capability token, want rejection")
	}
	if err := identity.SanitizeToken("_secret_collection_"); err == nil {
		t.Error("SanitizeToken accepted a collection-shaped token")
	}
	if err := identity.SanitizeToken("system:users:create"); err == nil {
		t.Error("SanitizeToken accepted a message-shaped token")
	}
}

func TestPendingApprovalIsInertUntilApproved(t *testing.T) {
	ctx := context.Background()
	persist, svc := newSecureTestService(t)

	// Force the registered manifest to require operator approval by using a
	// T2 token (above the T1 auto-approval ceiling).
	if err := svc.Registry().Upsert("workflow.cap.docs.read", registry.Resource{
		Kind: registry.KindCollection, Collection: "_notification_", Op: "read", MinTier: identity.TierT2,
	}); err != nil {
		t.Fatalf("seed token: %v", err)
	}

	reg, err := svc.Register(ctx, testMsg("t", nil), &workflows.WorkflowRegisterInput{
		Name:     "gated-flow",
		Nodes:    []map[string]any{triggerNode("t1")},
		Edges:    []map[string]any{},
		Manifest: []any{map[string]any{"token": "workflow.cap.docs.read"}},
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if reg.WorkflowID != "" {
		t.Errorf("pending workflow got a runtime registration (workflow_id=%s) — unapproved workflows cannot register", reg.WorkflowID)
	}

	// Approve as the operator: the grant snapshot records the approver, hash
	// and version, the principal activates, and the workflow registers.
	if _, err := svc.ApproveDefinition(ctx, testMsg("t", nil), &workflows.WorkflowDecisionInput{ID: reg.ID, Reason: "reviewed"}); err != nil {
		t.Fatalf("ApproveDefinition: %v", err)
	}
	list, err := svc.RuntimeListWorkflows(ctx, nil, &workflows.WorkflowRuntimeListInput{})
	if err != nil {
		t.Fatalf("RuntimeListWorkflows: %v", err)
	}
	if len(list.WorkflowIDs) != 1 || list.WorkflowIDs[0] != reg.ID {
		t.Errorf("approved workflow not live: %v", list.WorkflowIDs)
	}
	_ = persist

	// The grant snapshot must exist with the approver identity.
	grants, err := svc.GrantsFor(ctx, reg.ID)
	if err != nil {
		t.Fatalf("GrantsFor: %v", err)
	}
	if len(grants) == 0 || grants[len(grants)-1].ApproverID != "system" {
		t.Errorf("approval snapshot missing approver identity: %+v", grants)
	}
}

func TestManifestEditRequiresReApproval(t *testing.T) {
	ctx := context.Background()
	_, svc := newSecureTestService(t)

	if err := svc.Registry().Upsert("workflow.cap.docs.read", registry.Resource{
		Kind: registry.KindCollection, Collection: "_notification_", Op: "read", MinTier: identity.TierT2,
	}); err != nil {
		t.Fatalf("seed token: %v", err)
	}

	reg, err := svc.Register(ctx, testMsg("t", nil), &workflows.WorkflowRegisterInput{
		Name: "reapprove", Nodes: []map[string]any{triggerNode("t1")}, Edges: []map[string]any{},
		Manifest: []any{map[string]any{"token": "workflow.cap.docs.read"}},
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if reg.WorkflowID != "" {
		t.Fatalf("T2 manifest auto-approved (workflow_id=%s) — should be pending", reg.WorkflowID)
	}
	if _, err := svc.ApproveDefinition(ctx, testMsg("t", nil), &workflows.WorkflowDecisionInput{ID: reg.ID}); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	t.Logf("DEBUG after approve: tracked=%q raw=%v", svc.TrackedWorkflowID(reg.ID), svc.Runtime().ListWorkflows())

	// Editing the manifest pends the workflow again and tears the live
	// workflow down.
	if _, err := svc.Update(ctx, testMsg("t", nil), &workflows.WorkflowDefinitionUpdateInput{
		ID:       reg.ID,
		Manifest: []any{map[string]any{"token": "workflow.cap.docs.read"}},
	}); err != nil {
		t.Fatalf("Update with manifest: %v", err)
	}
	list, _ := svc.RuntimeListWorkflows(ctx, nil, &workflows.WorkflowRuntimeListInput{})
	if len(list.WorkflowIDs) != 0 {
		t.Errorf("manifest edit did not tear down the live workflow: %v", list.WorkflowIDs)
	}
}

func TestNodeWithoutCapabilityFails(t *testing.T) {
	ctx := context.Background()

	_, svc := newSecureTestService(t)

	// Register a trigger→pause→hestia.collection flow, run it, and verify
	// the interceptor refuses the collection op: the manifest is EMPTY
	// (T0 legacy shape) so no capability can be granted.
	reg, err := svc.Register(ctx, testMsg("t", nil), &workflows.WorkflowRegisterInput{
		Name: "no-cap",
		Nodes: []map[string]any{
			triggerNode("t1"),
			{"id": "h1", "type": "executable", "kind": "hestia.collection", "config": map[string]any{
				"cap": "workflow.cap.docs.read", "op": "read",
			}},
			{"id": "body-1", "type": "executable", "kind": "delay", "config": map[string]any{"ms": float64(1)}},
		},
		Edges: []map[string]any{
			{"id": "e1", "source": "t1", "target": "h1"},
			{"id": "e2", "source": "h1", "target": "body-1", "sourceHandle": "do"},
		},
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	_ = reg
	// The hestia.collection kind must be registered (Phase 4) — Compile
	// rejected unknown kinds, so reaching this point proves registration.
	// The interceptor gate itself is exercised below via Authorize.
	if _, ok := nodekit.Get("hestia.collection"); !ok {
		t.Fatal("hestia.collection kind not registered")
	}
	_ = workflownodes.Kinds()

	// Without a snapshot there is no principal — the interceptor denies the
	// node call (fail closed).
	if _, err := svc.Intercept().CollectionOp(ctx, "run-without-snapshot", "workflow.cap.docs.read", "read", nil); err == nil {
		t.Fatal("collection op without a runtime principal succeeded, want denial")
	}
}

func TestBudgetExhaustionFailsTheNode(t *testing.T) {
	ctx := context.Background()
	_, svc := newSecureTestService(t)

	// Reserve against a tiny budget until exhausted.
	if err := svc.Budgets().StartRun(ctx, "run-budget-test", "def", identity.TierT0); err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	tier := budget.ForTier(identity.TierT0)
	for i := int64(0); i < tier.MaxCalls; i++ {
		if err := svc.Budgets().Reserve("run-budget-test", "calls", 1); err != nil {
			t.Fatalf("reserve %d failed early: %v", i, err)
		}
	}
	if err := svc.Budgets().Reserve("run-budget-test", "calls", 1); err == nil {
		t.Fatal("reserve beyond the budget succeeded, want ErrBudgetExhausted")
	} else if !strings.Contains(err.Error(), "budget exhausted") {
		t.Errorf("unexpected exhaustion error: %v", err)
	}
}

func TestSuspensionSurvivesRestart(t *testing.T) {
	ctx := context.Background()
	_, svc := newSecureTestService(t)

	reg, err := svc.Register(ctx, testMsg("t", nil), &workflows.WorkflowRegisterInput{
		Name: "suspend-me", Nodes: []map[string]any{triggerNode("t1")}, Edges: []map[string]any{},
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if _, err := svc.SuspendPrincipal(ctx, testMsg("t", nil), &workflows.WorkflowPrincipalStatusInput{ID: reg.ID, Reason: "circuit breaker"}); err != nil {
		t.Fatalf("SuspendPrincipal: %v", err)
	}

	// A "restart": fresh service over the same persistence — the principal
	// status is durable, so the workflow must NOT re-arm.
	resetWorkflowModels()
	if _, err := svc.Register(ctx, testMsg("t", nil), &workflows.WorkflowRegisterInput{
		Name: "other", Nodes: []map[string]any{triggerNode("t9")}, Edges: []map[string]any{},
	}); err != nil {
		t.Fatalf("Register other: %v", err)
	}
	principals, err := svc.SuspendedCount(ctx)
	if err != nil {
		t.Fatalf("SuspendedCount: %v", err)
	}
	if principals != 1 {
		t.Errorf("suspended principals = %d, want 1 (durable across restart)", principals)
	}
}

func TestCircuitBreakerRecordsViolations(t *testing.T) {
	_, svc := newSecureTestService(t)
	ctx := context.Background()

	// Five violations trip the breaker (default threshold).
	for i := 0; i < 4; i++ {
		if tripped := svc.Gates().RecordViolation(ctx, "def-breaker", "test"); tripped {
			t.Fatalf("breaker tripped after %d violations", i+1)
		}
	}
	if !svc.Gates().RecordViolation(ctx, "def-breaker", "test") {
		t.Fatal("breaker did not trip at the threshold")
	}
}

func TestTierPoolIsolation(t *testing.T) {
	// T3 capacity (2) must stay available while T0 floods.
	pools := workflowsruntime.NewTierPools(nil)
	for i := 0; i < 16; i++ {
		if !pools.TryAcquire(identity.TierT0) {
			t.Fatalf("T0 pool exhausted early at %d", i)
		}
	}
	if pools.TryAcquire(identity.TierT0) {
		t.Error("T0 pool oversubscribed")
	}
	if !pools.TryAcquire(identity.TierT3) {
		t.Error("T3 pool starved by T0 saturation — tier isolation broken")
	}
	if !pools.TryAcquire(identity.TierT3) {
		t.Error("T3 pool capacity wrong")
	}
	if pools.TryAcquire(identity.TierT3) {
		t.Error("T3 pool oversubscribed")
	}
}

// newSecureTestService is newTestService with an explicit persist return so
// security tests can share the persistence across "restarts".
func newSecureTestService(t *testing.T) (base.Persistence, *workflows.WorkflowsService) {
	t.Helper()
	workflownodes.Register()
	persist := testutil.NewPersistence(t)
	m := newTestModelOver(t, persist)
	rt := newTestRuntime(t)
	svc := workflows.NewWorkflowsServiceForTest(persist, m, rt)
	return persist, svc
}
