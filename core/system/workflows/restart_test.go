package workflows_test

import (
	"context"
	"testing"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/persistence/base"

	"github.com/asaidimu/hestia/core/internal/testutil"
	"github.com/asaidimu/hestia/core/system/workflows"
	"github.com/asaidimu/hestia/core/system/workflows/model"
	workflowsruntime "github.com/asaidimu/hestia/core/system/workflows/runtime"

	"go.uber.org/zap"
)

// Phase 1 gates (secure workflow runtime spec): durable runtime ownership,
// deterministic startup rebuild, pipeline-ID uniqueness, fail-closed pause
// binding, and restart durability of paused runs.

func newTestHolder(t *testing.T, persist base.Persistence) *workflowsruntime.Runtime {
	t.Helper()
	holder, err := workflowsruntime.New(context.Background(), workflowsruntime.Config{}, workflowsruntime.Deps{
		Persist: persist,
		Logger:  zap.NewNop(),
	})
	if err != nil {
		t.Fatalf("workflowsruntime.New: %v", err)
	}
	return holder
}

// resetWorkflowModels drops every workflow model singleton so they can be
// re-initialized over a fresh persistence (the generated models are process
// singletons; without the reset they would stay bound to a closed DB).
func resetWorkflowModels() {
	model.DangerouslyResetSystemWorkflowDefinitionsModel()
	model.DangerouslyResetSystemWorkflowPrincipalssModel()
	model.DangerouslyResetSystemWorkflowManifestssModel()
	model.DangerouslyResetSystemWorkflowGrantssModel()
	model.DangerouslyResetSystemWorkflowRunSnapshotssModel()
	model.DangerouslyResetSystemWorkflowQuotaCounterssModel()
	model.DangerouslyResetSystemWorkflowBudgetssModel()
}

// newTestModelOver re-initializes the definitions model over an existing
// persistence (a "process restart" of the model singleton).
func newTestModelOver(t *testing.T, persist base.Persistence) *model.SystemWorkflowDefinitions {
	t.Helper()
	resetWorkflowModels()
	m, err := model.InitSystemWorkflowDefinitionsModel(persist, nil)
	if err != nil {
		t.Fatalf("InitSystemWorkflowDefinitionsModel: %v", err)
	}
	return m
}

// waitHealth polls until the runtime health predicate holds.
func waitHealth(t *testing.T, holder *workflowsruntime.Runtime, want func(pausedRuns, pendingPauses int) bool, what string) {
	t.Helper()
	// 10s: arming a run now performs durable snapshot + budget writes, so
	// the bind wait needs more headroom under suite load than the bare
	// Phase 1 flow did.
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		h, _ := holder.Health(context.Background())
		if want(h.PausedRuns, h.PendingPauses) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	h, _ := holder.Health(context.Background())
	t.Fatalf("timed out waiting for %s: pausedRuns=%d pendingPauses=%d", what, h.PausedRuns, h.PendingPauses)
}

// pauseARun boots a holder + service over persist, registers a
// trigger→pause workflow, emits the manual event, and waits for the run to
// pause. Returns the holder (caller must Shut it down), the run ID, and the
// definition ID.
func pauseARun(t *testing.T, persist base.Persistence) (*workflowsruntime.Runtime, string, string) {
	t.Helper()
	ctx := context.Background()

	defs := newTestModelOver(t, persist)
	holder := newTestHolder(t, persist)
	svc := workflows.NewWorkflowsServiceForTestWithHolder(persist, defs, holder)

	reg, err := svc.Register(ctx, testMsg("t", nil), &workflows.WorkflowRegisterInput{
		Name: "pause-flow",
		Nodes: []map[string]any{
			{"id": "t1", "type": "executable", "kind": "trigger", "config": map[string]any{"event": "__manual__"}},
			{"id": "p1", "type": "executable", "kind": "pause", "config": map[string]any{"waitForEvent": "go"}},
			{"id": "body-1", "type": "executable", "kind": "delay", "config": map[string]any{"ms": float64(1)}},
			{"id": "after-1", "type": "executable", "kind": "delay", "config": map[string]any{"ms": float64(1)}},
		},
		Edges: []map[string]any{
			{"id": "e1", "source": "t1", "target": "p1"},
			{"id": "e2", "source": "p1", "target": "body-1", "sourceHandle": "do"},
			{"id": "e3", "source": "p1", "target": "after-1", "sourceHandle": "onResume"},
		},
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	if _, err := svc.EmitEvent(ctx, testMsg("t", nil), &workflows.WorkflowEventInput{Type: "__manual__"}); err != nil {
		t.Fatalf("EmitEvent: %v", err)
	}
	waitHealth(t, holder, func(paused, pending int) bool { return paused == 1 && pending == 0 }, "run to pause")

	runs, err := holder.Hermes().ListRuns(ctx)
	if err != nil {
		t.Fatalf("ListRuns: %v", err)
	}
	if len(runs) == 0 {
		t.Fatal("no runs recorded")
	}
	return holder, runs[len(runs)-1].RunID, reg.ID
}

func TestHolderStartRebuildsDefinitionsDeterministically(t *testing.T) {
	ctx := context.Background()
	persist := testutil.NewPersistence(t)

	defs := newTestModelOver(t, persist)
	holder := newTestHolder(t, persist)
	defer func() {
		if err := holder.Shutdown(ctx); err != nil {
			t.Fatalf("shutdown: %v", err)
		}
	}()
	svc := workflows.NewWorkflowsServiceForTestWithHolder(persist, defs, holder)
	holder.SetRegistrar(svc)

	// Create definitions deliberately out of lexical order. Distinct trigger
	// node ids — sharing one is a pipeline-ID conflict (refused by design).
	var ids []string
	fixtures := []struct {
		name      string
		triggerID string
	}{{"beta-flow", "t2"}, {"alpha-flow", "t1"}}
	for _, f := range fixtures {
		reg, err := svc.Register(ctx, testMsg("t", nil), &workflows.WorkflowRegisterInput{
			Name: f.name,
			Nodes: []map[string]any{
				{"id": f.triggerID, "type": "executable", "kind": "trigger", "config": map[string]any{"event": "__manual__"}},
			},
			Edges: []map[string]any{},
		})
		if err != nil {
			t.Fatalf("Register %s: %v", f.name, err)
		}
		ids = append(ids, reg.ID)
	}

	if err := holder.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !holder.Started() {
		t.Error("holder not marked started")
	}

	// Registration order is sorted by definition ID — binding paused runs is
	// first-match by pipeline ID, so the order must be deterministic.
	stats := holder.RebuildStats()
	if len(stats.RegisteredIDs) != 2 {
		t.Fatalf("registered %d definitions, want 2", len(stats.RegisteredIDs))
	}
	first, second := stats.RegisteredIDs[0], stats.RegisteredIDs[1]
	if first > second {
		t.Errorf("registration not deterministic: %q registered before %q", first, second)
	}
	if len(stats.FailedIDs) != 0 || stats.RebuildError != "" {
		t.Errorf("unexpected rebuild failures: %v / %q", stats.FailedIDs, stats.RebuildError)
	}

	// The service maps Hermes' per-compile workflow IDs back to stable
	// definition IDs.
	list, err := svc.RuntimeListWorkflows(ctx, nil, &workflows.WorkflowRuntimeListInput{})
	if err != nil {
		t.Fatalf("RuntimeListWorkflows: %v", err)
	}
	if len(list.WorkflowIDs) != 2 {
		t.Fatalf("listed %d workflows, want 2", len(list.WorkflowIDs))
	}
	for _, id := range ids {
		found := false
		for _, listed := range list.WorkflowIDs {
			if listed == id {
				found = true
			}
		}
		if !found {
			t.Errorf("definition %q not in runtime list %v", id, list.WorkflowIDs)
		}
	}
	has, err := svc.RuntimeHas(ctx, nil, &workflows.WorkflowRuntimeHasInput{ID: ids[0]})
	if err != nil {
		t.Fatalf("RuntimeHas: %v", err)
	}
	if !has.Has {
		t.Errorf("RuntimeHas(%q) = false, want true", ids[0])
	}

	// Restart within the same persistence: a fresh holder + service must
	// rebuild the same registrations (and Hermes' Recover must find nothing
	// pending, since no run ever paused).
	if err := holder.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	defs2 := newTestModelOver(t, persist)
	holder2 := newTestHolder(t, persist)
	svc2 := workflows.NewWorkflowsServiceForTestWithHolder(persist, defs2, holder2)
	holder2.SetRegistrar(svc2)
	if err := holder2.Start(ctx); err != nil {
		t.Fatalf("restart Start: %v", err)
	}
	stats2 := holder2.RebuildStats()
	if len(stats2.RegisteredIDs) != 2 || len(stats2.FailedIDs) != 0 {
		t.Fatalf("restart rebuild: registered=%v failed=%v", stats2.RegisteredIDs, stats2.FailedIDs)
	}
	if _, s := holder2.Health(ctx); s.PendingPauses != 0 {
		t.Errorf("pending pauses after restart = %d, want 0", s.PendingPauses)
	}
	if err := holder2.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown 2: %v", err)
	}
}

func TestServiceRegisterRejectsPipelineIDConflicts(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestService(t)

	nodes := func(id string) []map[string]any {
		return []map[string]any{
			{"id": id, "type": "executable", "kind": "trigger", "config": map[string]any{"event": "__manual__"}},
		}
	}

	first, err := svc.Register(ctx, testMsg("t", nil), &workflows.WorkflowRegisterInput{Name: "one", Nodes: nodes("t1"), Edges: []map[string]any{}})
	if err != nil {
		t.Fatalf("first Register: %v", err)
	}

	// Same trigger node id → same Hermes pipeline id → first-match pause
	// binding could claim the other definition's paused runs. Must be refused.
	second, err := svc.Register(ctx, testMsg("t", nil), &workflows.WorkflowRegisterInput{Name: "two", Nodes: nodes("t1"), Edges: []map[string]any{}})
	if err == nil {
		t.Fatal("second Register with the same trigger id succeeded, want pipeline-id conflict")
	}
	if second != nil && second.ID != "" {
		t.Errorf("conflicting definition should not be created")
	}
	if _, err := svc.Deregister(ctx, testMsg("t", nil), &workflows.WorkflowDefinitionDeleteInput{ID: first.ID}); err != nil {
		t.Fatalf("cleanup Deregister: %v", err)
	}
}

func TestDeregisterAndUpdateRemoveCompiledWorkflow(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestService(t)

	// Regression: Hermes registers workflows under the compiled workflow ID
	// (a fresh UUID per compile). Deregister/Update used to pass the
	// definition ID, silently leaking stale workflow versions in the runtime.
	reg, err := svc.Register(ctx, testMsg("t", nil), &workflows.WorkflowRegisterInput{
		Name:  "flow",
		Nodes: []map[string]any{{"id": "t1", "type": "executable", "kind": "trigger", "config": map[string]any{"event": "__manual__"}}},
		Edges: []map[string]any{},
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	oldWfID := reg.WorkflowID

	has, err := svc.RuntimeHas(ctx, nil, &workflows.WorkflowRuntimeHasInput{ID: reg.ID})
	if err != nil {
		t.Fatalf("RuntimeHas by definition id: %v", err)
	}
	if !has.Has {
		t.Fatal("RuntimeHas(definition id) = false, want true")
	}

	// Update with changed nodes: the old compiled workflow must be torn down
	// and exactly one workflow remains registered.
	if _, err := svc.Update(ctx, testMsg("t", nil), &workflows.WorkflowDefinitionUpdateInput{
		ID: reg.ID,
		Nodes: []map[string]any{
			{"id": "t9", "type": "executable", "kind": "trigger", "config": map[string]any{"event": "__manual__"}},
		},
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	list, err := svc.RuntimeListWorkflows(ctx, nil, &workflows.WorkflowRuntimeListInput{})
	if err != nil {
		t.Fatalf("RuntimeListWorkflows: %v", err)
	}
	if len(list.WorkflowIDs) != 1 {
		t.Fatalf("after update, %d workflows registered, want 1: %v", len(list.WorkflowIDs), list.WorkflowIDs)
	}
	if hasOld, _ := svc.RuntimeHas(ctx, nil, &workflows.WorkflowRuntimeHasInput{ID: oldWfID}); hasOld.Has {
		t.Error("stale compiled workflow still registered after Update")
	}

	// Deleting the definition must also tear down the live workflow.
	if _, err := svc.Deregister(ctx, testMsg("t", nil), &workflows.WorkflowDefinitionDeleteInput{ID: reg.ID}); err != nil {
		t.Fatalf("Deregister: %v", err)
	}
	if hasAfter, _ := svc.RuntimeHas(ctx, nil, &workflows.WorkflowRuntimeHasInput{ID: reg.ID}); hasAfter.Has {
		t.Error("workflow still registered after its definition was deleted")
	}
}

func TestPausedRunSurvivesRestartAndBinds(t *testing.T) {
	ctx := context.Background()
	persist := testutil.NewPersistence(t)

	holder, runID, _ := pauseARun(t, persist)
	if err := holder.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	// "Restart": fresh holder + service over the same persistence. The
	// action log's pause stages as a pending pause in Recover and binds when
	// the definition rebuild registers the owning workflow.
	defs := newTestModelOver(t, persist)
	holder2 := newTestHolder(t, persist)
	svc2 := workflows.NewWorkflowsServiceForTestWithHolder(persist, defs, holder2)
	holder2.SetRegistrar(svc2)
	if err := holder2.Start(ctx); err != nil {
		t.Fatalf("restart Start: %v", err)
	}
	waitHealth(t, holder2, func(paused, pending int) bool { return paused == 1 && pending == 0 }, "pause to bind")

	resume, err := svc2.RuntimeResume(ctx, nil, &workflows.WorkflowRuntimeResumeInput{RunID: runID})
	if err != nil {
		t.Fatalf("RuntimeResume: %v", err)
	}
	if !resume.OK || resume.Status == "failed" {
		t.Fatalf("resume failed: status=%q err=%q", resume.Status, resume.Error)
	}
	waitHealth(t, holder2, func(paused, pending int) bool { return paused == 0 && pending == 0 }, "run to finish")
	if err := holder2.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

func TestHolderStartFailsClosedWhenPauseCannotBind(t *testing.T) {
	ctx := context.Background()
	persist := testutil.NewPersistence(t)

	holder, _, defID := pauseARun(t, persist)
	if err := holder.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	// The owning definition is gone at restart (operator deleted it while
	// the run was paused, or the definition is corrupt). The staged pause
	// can never bind, so Start must fail closed instead of booting with
	// silently-stuck paused runs.
	defs := newTestModelOver(t, persist)
	if err := defs.DeleteDefinition(ctx, defID); err != nil {
		t.Fatalf("DeleteDefinition: %v", err)
	}
	holder2 := newTestHolder(t, persist)
	svc2 := workflows.NewWorkflowsServiceForTestWithHolder(persist, defs, holder2)
	holder2.SetRegistrar(svc2)
	err := holder2.Start(ctx)
	if err == nil {
		t.Fatal("Start succeeded with an unbindable staged pause, want fail-closed error")
	}
	stats := holder2.RebuildStats()
	if stats.PendingPauses != 1 {
		t.Errorf("stats.PendingPauses = %d, want 1", stats.PendingPauses)
	}
	if err := holder2.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}
