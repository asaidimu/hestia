package workflows_test

// Full collection and blob I/O gates for the secure workflow runtime: the
// interceptor executes real CRUD against real stores, scoped by capability
// tokens, op allowlists, and the bytes budget.

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	base "github.com/asaidimu/go-anansi/v8/core/persistence/base"
	"github.com/asaidimu/hestia/core/internal/testutil"
	blobutil "github.com/asaidimu/hestia/core/system/blobs/store"
	"github.com/asaidimu/hestia/core/system/workflows/budget"
	"github.com/asaidimu/hestia/core/system/workflows/identity"
	"github.com/asaidimu/hestia/core/system/workflows/interceptor"
	"github.com/asaidimu/hestia/core/system/workflows/model"
	"github.com/asaidimu/hestia/core/system/workflows/registry"
	"github.com/asaidimu/hestia/core/system/workflows/session"

	"github.com/asaidimu/hermes/pkg/events"
	hermesruntime "github.com/asaidimu/hermes/pkg/runtime"
	"go.uber.org/zap"
)

// asMap coerces an interceptor result payload to its map shape.
func asMap(v any, t *testing.T) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("expected map result, got %T: %v", v, v)
	}
	return m
}

// ioStack wires a minimal enforcement stack over a fresh persistence and a
// REAL blob store (temp dir): registry, budgets, resolver — no access
// controller (capability set alone), no audit buffer.
type ioStack struct {
	icpt     *interceptor.Interceptor
	registry *registry.Registry
	budgets  *budget.Store
	resolver *session.Resolver
	persist  base.Persistence
	blobs    blobutil.BlobStore
}

func newIOStack(t *testing.T) *ioStack {
	t.Helper()
	persist := testutil.NewPersistence(t)
	resetWorkflowModels()

	defs, err := model.InitSystemWorkflowDefinitionsModel(persist, nil)
	if err != nil {
		t.Fatalf("defs model: %v", err)
	}
	manifests, err := model.InitSystemWorkflowManifestssModel(persist, nil)
	if err != nil {
		t.Fatalf("manifests model: %v", err)
	}
	principals, err := model.InitSystemWorkflowPrincipalssModel(persist, nil)
	if err != nil {
		t.Fatalf("principals model: %v", err)
	}
	snapshots, err := model.InitSystemWorkflowRunSnapshotssModel(persist, nil)
	if err != nil {
		t.Fatalf("snapshots model: %v", err)
	}
	budgetsModel, err := model.InitSystemWorkflowBudgetssModel(persist, nil)
	if err != nil {
		t.Fatalf("budgets model: %v", err)
	}

	reg := registry.New()
	budgets := budget.NewStore(budgetsModel, zap.NewNop())
	resolver := session.NewResolver(defs, manifests, principals, snapshots,
		func(ctx context.Context, defID string) ([]string, string, error) { return nil, "", nil },
		nil, zap.NewNop())

	blobs, err := blobutil.NewService(t.TempDir(), zap.NewNop())
	if err != nil {
		t.Fatalf("blob service: %v", err)
	}

	icpt := interceptor.New(interceptor.Deps{
		Resolver: resolver,
		Registry: reg,
		Budgets:  budgets,
		Persist:  persist,
		Blobs:    blobs,
		Log:      zap.NewNop(),
	})
	return &ioStack{icpt: icpt, registry: reg, budgets: budgets, resolver: resolver, persist: persist, blobs: blobs}
}

// armRun creates a run snapshot with the given capabilities (as if the
// workflow was approved for them) and starts its budget.
func (s *ioStack) armRun(t *testing.T, ctx context.Context, runID string, tokens ...string) {
	t.Helper()
	p := &session.RuntimePrincipal{
		RunID:        runID,
		DefinitionID: "def-fullio",
		Mode:         session.ModeClient,
		Tier:         identity.TierT0,
		Capabilities: tokens,
		ActorID:      "workflow:def-fullio",
	}
	handle := &hermesruntime.RunHandle{RunID: runID, Event: events.PipelineEvent{Payload: map[string]any{}}}
	if _, err := s.resolver.Bind(ctx, p, handle); err != nil {
		t.Fatalf("bind snapshot: %v", err)
	}
	if err := s.budgets.StartRun(ctx, runID, "def-fullio", identity.TierT0); err != nil {
		t.Fatalf("start budget: %v", err)
	}
}

func TestCollectionFullReadWriteDelete(t *testing.T) {
	ctx := context.Background()
	s := newIOStack(t)

	// The token grants ALL ops on a real collection (the quota counters
	// collection exists in every test database).
	if err := s.registry.Upsert("workflow.cap.counters.all", registry.Resource{
		Kind: registry.KindCollection, Collection: "_workflow_quota_counters_", Op: registry.OpAll,
	}); err != nil {
		t.Fatalf("seed token: %v", err)
	}
	s.armRun(t, ctx, "run-io-1", "workflow.cap.counters.all")

	// CREATE
	out, err := s.icpt.CollectionOp(ctx, "run-io-1", "workflow.cap.counters.all", "create", map[string]any{
		"doc": map[string]any{"scope": "io", "key": "k1"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	created, _ := asMap(out, t)["doc"].(map[string]any)
	if created == nil || created["key"] != "k1" {
		t.Fatalf("created doc missing/shape wrong: %v", out)
	}

	// READ
	out, err = s.icpt.CollectionOp(ctx, "run-io-1", "workflow.cap.counters.all", "read", map[string]any{
		"filter": map[string]any{"field": "key", "value": "k1"},
	})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if docs, _ := asMap(out, t)["docs"].([]map[string]any); len(docs) != 1 {
		t.Fatalf("read returned %v", out)
	}

	// UPDATE
	out, err = s.icpt.CollectionOp(ctx, "run-io-1", "workflow.cap.counters.all", "update", map[string]any{
		"filter": map[string]any{"field": "key", "value": "k1"},
		"set":    map[string]any{"violations": int64(3)},
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if n, _ := asMap(out, t)["updated"].(int64); n != 1 {
		t.Fatalf("update affected %v", out)
	}

	// DELETE
	out, err = s.icpt.CollectionOp(ctx, "run-io-1", "workflow.cap.counters.all", "delete", map[string]any{
		"filter": map[string]any{"field": "key", "value": "k1"},
	})
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if n, _ := asMap(out, t)["deleted"].(int); n != 1 {
		t.Fatalf("delete affected %v", out)
	}

	// Bulk writes are refused: no filter = no write.
	if _, err := s.icpt.CollectionOp(ctx, "run-io-1", "workflow.cap.counters.all", "delete", map[string]any{}); err == nil {
		t.Fatal("delete without filter succeeded — bulk writes must be rejected")
	}
}

func TestCollectionOpAllowlistEnforced(t *testing.T) {
	ctx := context.Background()
	s := newIOStack(t)

	// A READ-ONLY token: reads pass, writes are refused by the allowlist.
	if err := s.registry.Upsert("workflow.cap.counters.read", registry.Resource{
		Kind: registry.KindCollection, Collection: "_workflow_quota_counters_", Op: "read",
	}); err != nil {
		t.Fatalf("seed token: %v", err)
	}
	s.armRun(t, ctx, "run-io-2", "workflow.cap.counters.read")

	if _, err := s.icpt.CollectionOp(ctx, "run-io-2", "workflow.cap.counters.read", "read", nil); err != nil {
		t.Fatalf("read with read-only token: %v", err)
	}
	_, err := s.icpt.CollectionOp(ctx, "run-io-2", "workflow.cap.counters.read", "create", map[string]any{
		"doc": map[string]any{"scope": "io", "key": "k2"},
	})
	if err == nil {
		t.Fatal("create with a read-only token succeeded — op allowlist broken")
	}
	if !strings.Contains(err.Error(), "does not grant") {
		t.Errorf("unexpected denial: %v", err)
	}
}

func TestBlobFullReadWriteListDelete(t *testing.T) {
	ctx := context.Background()
	s := newIOStack(t)

	// The namespaces the tokens grant must exist in the store.
	for _, ns := range []string{"workflow-reports", "other-namespace"} {
		if err := s.blobs.CreateNamespace(ctx, ns, ns); err != nil {
			t.Fatalf("create namespace %s: %v", ns, err)
		}
	}

	if err := s.registry.Upsert("workflow.cap.reports.blob", registry.Resource{
		Kind: registry.KindBlob, Collection: "workflow-reports", Op: registry.OpAll,
	}); err != nil {
		t.Fatalf("seed token: %v", err)
	}
	if err := s.registry.Upsert("workflow.cap.other.blob", registry.Resource{
		Kind: registry.KindBlob, Collection: "other-namespace", Op: registry.OpAll,
	}); err != nil {
		t.Fatalf("seed token: %v", err)
	}
	s.armRun(t, ctx, "run-io-3", "workflow.cap.reports.blob", "workflow.cap.other.blob")

	payload := []byte("quarterly report \xf0\x9f\x93\x84 binary-ish \x00\x01")
	b64 := base64.StdEncoding.EncodeToString(payload)

	// PUT
	out, err := s.icpt.BlobOp(ctx, "run-io-3", "workflow.cap.reports.blob", "put", map[string]any{
		"key": "reports/2026/q4.bin", "content_b64": b64, "content_type": "application/x-report",
	})
	if err != nil {
		t.Fatalf("blob put: %v", err)
	}
	if size, _ := asMap(out, t)["size"].(int64); size != int64(len(payload)) {
		t.Fatalf("put size = %v, want %d", asMap(out, t)["size"], len(payload))
	}

	// GET round-trips the exact bytes.
	out, err = s.icpt.BlobOp(ctx, "run-io-3", "workflow.cap.reports.blob", "get", map[string]any{
		"key": "reports/2026/q4.bin",
	})
	if err != nil {
		t.Fatalf("blob get: %v", err)
	}
	got, _ := base64.StdEncoding.DecodeString(asMap(out, t)["content_b64"].(string))
	if string(got) != string(payload) {
		t.Fatalf("blob round-trip mismatch: %d vs %d bytes", len(got), len(payload))
	}

	// LIST sees the blob under its prefix.
	out, err = s.icpt.BlobOp(ctx, "run-io-3", "workflow.cap.reports.blob", "list", map[string]any{
		"prefix": "reports/2026/",
	})
	if err != nil {
		t.Fatalf("blob list: %v", err)
	}
	if blobs, _ := asMap(out, t)["blobs"].([]map[string]any); len(blobs) != 1 {
		t.Fatalf("blob list returned %v", out)
	}

	// Namespace isolation: the token for another namespace sees nothing.
	out, err = s.icpt.BlobOp(ctx, "run-io-3", "workflow.cap.other.blob", "list", map[string]any{
		"prefix": "reports/",
	})
	if err != nil {
		t.Fatalf("other-namespace list: %v", err)
	}
	if blobs, _ := asMap(out, t)["blobs"].([]map[string]any); len(blobs) != 0 {
		t.Fatalf("namespace isolation broken: %v", out)
	}

	// DELETE
	if _, err := s.icpt.BlobOp(ctx, "run-io-3", "workflow.cap.reports.blob", "delete", map[string]any{
		"key": "reports/2026/q4.bin",
	}); err != nil {
		t.Fatalf("blob delete: %v", err)
	}
	// And it is gone.
	if _, err := s.icpt.BlobOp(ctx, "run-io-3", "workflow.cap.reports.blob", "get", map[string]any{
		"key": "reports/2026/q4.bin",
	}); err == nil {
		t.Fatal("get after delete succeeded")
	}
}

func TestBlobBytesBudgetExhausted(t *testing.T) {
	ctx := context.Background()
	s := newIOStack(t)

	if err := s.registry.Upsert("workflow.cap.heavy.blob", registry.Resource{
		Kind: registry.KindBlob, Collection: "heavy", Op: registry.OpAll,
	}); err != nil {
		t.Fatalf("seed token: %v", err)
	}
	s.armRun(t, ctx, "run-io-4", "workflow.cap.heavy.blob")

	// Drain the run's bytes budget (T0 default: 10 MiB).
	tier := budget.ForTier(identity.TierT0)
	if err := s.budgets.Reserve("run-io-4", "bytes", tier.MaxBytes); err != nil {
		t.Fatalf("seed reservation: %v", err)
	}

	_, err := s.icpt.BlobOp(ctx, "run-io-4", "workflow.cap.heavy.blob", "put", map[string]any{
		"key": "big.bin", "content": "hello",
	})
	if err == nil {
		t.Fatal("blob put with an exhausted bytes budget succeeded")
	}
	if !strings.Contains(err.Error(), "budget exhausted") {
		t.Errorf("unexpected error: %v", err)
	}

	// The bytes view surfaces the usage on the budget message path too.
	calls, docs, dispatches, bytesUsed, exhausted := s.budgets.Usage("run-io-4")
	if bytesUsed != tier.MaxBytes || !exhausted {
		t.Fatalf("usage = calls=%d docs=%d dispatches=%d bytes=%d exhausted=%v", calls, docs, dispatches, bytesUsed, exhausted)
	}
}

func TestBlobWithoutCapabilityFailsClosed(t *testing.T) {
	ctx := context.Background()
	s := newIOStack(t)

	// No token seeded: an unknown capability never resolves.
	s.armRun(t, ctx, "run-io-5")
	_, err := s.icpt.BlobOp(ctx, "run-io-5", "workflow.cap.ghost.blob", "get", map[string]any{"key": "x"})
	if err == nil {
		t.Fatal("blob op with an unknown capability succeeded")
	}
	// And with no snapshot at all.
	_, err = s.icpt.BlobOp(ctx, "run-never-armed", "workflow.cap.ghost.blob", "get", map[string]any{"key": "x"})
	if err == nil {
		t.Fatal("blob op without a runtime principal succeeded")
	}
}
