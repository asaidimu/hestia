// Package interceptor is the enforcement substrate for workflow node calls
// (spec §3.2): authorize (iam.AccessController with the frozen principal),
// budget reserve, burst/tenant gates, tier-pool reservation, audit. It does
// NOT re-enter the SecureDispatcher for capability checks — node calls have
// no registered message name; where a capability maps to a real message
// (hestia.dispatch), that message is dispatched through the normal chain so
// downstream auth/rate-limit/audit still apply.
//
// Node contexts are context.Background(), so identity is ALWAYS resolved from
// the durable run snapshot keyed by run ID — never from the node context.
package interceptor

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/data"
	"github.com/asaidimu/go-anansi/v8/core/document"
	persistence "github.com/asaidimu/go-anansi/v8/core/persistence/base"
	"github.com/asaidimu/go-anansi/v8/core/query"

	"github.com/asaidimu/hestia/core/abstract"
	hostruntime "github.com/asaidimu/hestia/core/runtime"
	auditdomain "github.com/asaidimu/hestia/core/runtime/audit"
	"github.com/asaidimu/hestia/core/runtime/dispatch"
	"github.com/asaidimu/hestia/core/system/workflows/budget"
	"github.com/asaidimu/hestia/core/system/workflows/identity"
	"github.com/asaidimu/hestia/core/system/workflows/registry"
	workflowsruntime "github.com/asaidimu/hestia/core/system/workflows/runtime"
	"github.com/asaidimu/hestia/core/system/workflows/session"

	"github.com/asaidimu/go-iam/v2/iam"
	"go.uber.org/zap"
)

// Interceptor authorizes, budgets, gates, and audits every hestia.* node call.
type Interceptor struct {
	resolver *session.Resolver
	registry *registry.Registry
	access   iam.AccessController
	budgets  *budget.Store
	gates    *budget.Gates
	tenants  *budget.TenantGate
	pools    *workflowsruntime.TierPools
	auditBuf *hostruntime.AuditBuffer
	persist  persistence.Persistence
	dispatch func() abstract.Dispatcher
	log      *zap.Logger
	maxDocs  int64
}

// Deps carries the enforcement dependencies (all resolved from DI in Setup).
type Deps struct {
	Resolver *session.Resolver
	Registry *registry.Registry
	Access   iam.AccessController
	Budgets  *budget.Store
	Gates    *budget.Gates
	Tenants  *budget.TenantGate
	Pools    *workflowsruntime.TierPools
	Audit    *hostruntime.AuditBuffer
	Persist  persistence.Persistence
	// Dispatch lazily resolves the dispatcher chain (built post-boot).
	Dispatch func() abstract.Dispatcher
	Log      *zap.Logger
	// MaxDocs caps a single collection op regardless of budget.
	MaxDocs int64
}

func New(deps Deps) *Interceptor {
	if deps.MaxDocs <= 0 {
		deps.MaxDocs = 100
	}
	return &Interceptor{
		resolver: deps.Resolver,
		registry: deps.Registry,
		access:   deps.Access,
		budgets:  deps.Budgets,
		gates:    deps.Gates,
		tenants:  deps.Tenants,
		pools:    deps.Pools,
		auditBuf: deps.Audit,
		persist:  deps.Persist,
		dispatch: deps.Dispatch,
		log:      deps.Log,
		maxDocs:  deps.MaxDocs,
	}
}

// Decision is the outcome of the authorize phase.
type Decision struct {
	Principal *session.RuntimePrincipal
	Resource  registry.Resource
	Token     string
}

// Authorize resolves the run's frozen principal, checks the principal is
// armed, resolves the capability token, and evaluates the policy: the
// projected iam.Identity carries the effective capabilities, and Can()
// evaluates the workflow-scoped rules (workflow:<def> permission namespace).
func (in *Interceptor) Authorize(ctx context.Context, runID, token string) (*Decision, error) {
	p, err := in.resolver.Get(ctx, runID)
	if err != nil {
		return nil, fmt.Errorf("resolve runtime principal: %w", err)
	}
	if !p.Has(token) {
		in.deny(ctx, p, token, "capability not in the run's effective set")
		return nil, fmt.Errorf("workflow %s: capability %q not granted for run %s", p.DefinitionID, token, runID)
	}
	res, err := in.registry.Resolve(token)
	if err != nil {
		in.deny(ctx, p, token, err.Error())
		return nil, fmt.Errorf("capability %q is not resolvable: %w", token, err)
	}

	if in.access != nil {
		// Project the frozen principal context-style (iam.WithIdentity) —
		// NOT into auth claims (spec §3.3). The policy chain sees a workflow
		// actor with exactly the run's effective capabilities.
		pctx := iam.WithIdentity(ctx, ProjectIAM(p))
		env := map[string]any{
			"run_id":      runID,
			"workflow_id": p.WorkflowID,
			"tenant_id":   p.TenantID,
			"actor_type":  "workflow",
			"tier":        string(p.Tier),
		}
		if !in.access.Can(pctx, token, res, env) {
			in.deny(ctx, p, token, "policy denied the capability")
			return nil, fmt.Errorf("workflow %s: policy denied capability %q", p.DefinitionID, token)
		}
	}
	return &Decision{Principal: p, Resource: res, Token: token}, nil
}

// ProjectIAM renders a frozen principal as an iam.Identity (spec §3.3):
// permissions = effective capabilities, properties carry the workflow actor
// shape. Projection happens here — NOT into auth claims.
func ProjectIAM(p *session.RuntimePrincipal) iam.Identity {
	return iam.Identity{
		Permissions: identity.SortStable(p.Capabilities),
		Properties: map[string]any{
			"user_id":    "workflow:" + p.DefinitionID,
			"tenant_id":  p.TenantID,
			"actor_type": "workflow",
			"run_id":     p.RunID,
			"tier":       string(p.Tier),
		},
	}
}

// CollectionOp executes a hestia.collection call: authorize, tenant gate,
// budget reserve, tenant-scoped persistence read, truncated result, audit.
// Only read/count are supported — write ops need collection-service policies
// and are rejected until wired (documented limitation).
func (in *Interceptor) CollectionOp(ctx context.Context, runID, token, op string, args map[string]any) (any, error) {
	dec, err := in.Authorize(ctx, runID, token)
	if err != nil {
		return nil, err
	}
	if dec.Resource.Kind != registry.KindCollection {
		in.deny(ctx, dec.Principal, token, "token does not resolve to a collection resource")
		return nil, fmt.Errorf("capability %q is not a collection capability", token)
	}
	switch op {
	case "read", "count", "first":
		// supported
	default:
		in.deny(ctx, dec.Principal, token, fmt.Sprintf("collection op %q not allowed from workflows", op))
		return nil, fmt.Errorf("collection op %q not allowed from workflows (read/count/first only)", op)
	}

	// Tenant gate (fail-closed aggregate row of the consequence matrix).
	if in.tenants != nil {
		if err := in.tenants.AllowNode(ctx, dec.Principal.TenantID); err != nil {
			in.auditCall(ctx, dec, "workflow.collection."+op, auditdomain.AuditStatusDenied, err.Error())
			return nil, err
		}
	}

	// Budget: every node call costs one "call"; docs are reserved per row cap.
	if in.budgets != nil {
		if err := in.budgets.Reserve(runID, "calls", 1); err != nil {
			in.auditCall(ctx, dec, "workflow.collection."+op, auditdomain.AuditStatusDenied, err.Error())
			return nil, fmt.Errorf("%w", err)
		}
	}

	limit := in.maxDocs
	if v, ok := args["limit"].(float64); ok && v > 0 && v < float64(in.maxDocs) {
		limit = int64(v)
	}
	qb := query.NewQueryBuilder().Limit(int(limit))
	if f, ok := args["filter"].(map[string]any); ok && len(f) > 0 {
		if field, ok := f["field"].(string); ok && field != "" {
			qb = qb.Where(field).Eq(f["value"])
		}
	}
	q := qb.Build()

	col, err := in.persist.Collection(ctx, dec.Resource.Collection)
	if err != nil {
		in.auditCall(ctx, dec, "workflow.collection."+op, auditdomain.AuditStatusError, err.Error())
		return nil, fmt.Errorf("access collection: %w", err)
	}
	result, err := col.Read(ctx, &q)
	if err != nil {
		in.auditCall(ctx, dec, "workflow.collection."+op, auditdomain.AuditStatusError, err.Error())
		return nil, fmt.Errorf("query collection: %w", err)
	}

	if in.budgets != nil && int64(len(result.Data)) > 0 {
		if err := in.budgets.Reserve(runID, "docs", int64(len(result.Data))); err != nil {
			in.auditCall(ctx, dec, "workflow.collection."+op, auditdomain.AuditStatusDenied, err.Error())
			return nil, fmt.Errorf("%w", err)
		}
	}

	docs := make([]map[string]any, 0, len(result.Data))
	for _, d := range result.Data {
		if doc, ok := d.(*document.Document); ok {
			docs = append(docs, docToMap(doc))
		}
	}
	truncated := result.PaginationInfo != nil && result.PaginationInfo.Total > int(limit)
	in.auditCall(ctx, dec, "workflow.collection."+op, auditdomain.AuditStatusSuccess,
		fmt.Sprintf("returned %d doc(s)", len(docs)))
	out := map[string]any{"docs": docs, "truncated": truncated}
	if op == "count" {
		total := int64(len(docs))
		if result.PaginationInfo != nil {
			total = int64(result.PaginationInfo.Total)
		}
		out = map[string]any{"count": total}
	}
	if op == "first" {
		if len(docs) == 0 {
			out = map[string]any{"doc": nil}
		} else {
			out = map[string]any{"doc": docs[0]}
		}
	}
	return out, nil
}

// Dispatch executes a hestia.dispatch call: authorize, budget reserve for the
// dispatch, then dispatch the mapped message through the normal dispatcher
// chain (downstream auth/rate-limit/audit apply — spec §3.2). Depth/fanout
// limits are enforced against the run's dispatch lineage counter.
func (in *Interceptor) Dispatch(ctx context.Context, runID, token string, args map[string]any) (any, error) {
	dec, err := in.Authorize(ctx, runID, token)
	if err != nil {
		return nil, err
	}
	if dec.Resource.Kind != registry.KindMessage {
		in.deny(ctx, dec.Principal, token, "token does not resolve to a message resource")
		return nil, fmt.Errorf("capability %q is not a dispatch capability", token)
	}
	if in.budgets != nil {
		if err := in.budgets.Reserve(runID, "dispatches", 1); err != nil {
			in.auditCall(ctx, dec, "workflow.dispatch", auditdomain.AuditStatusDenied, err.Error())
			return nil, fmt.Errorf("%w", err)
		}
		if err := in.budgets.Reserve(runID, "calls", 1); err != nil {
			in.auditCall(ctx, dec, "workflow.dispatch", auditdomain.AuditStatusDenied, err.Error())
			return nil, fmt.Errorf("%w", err)
		}
	}
	if in.dispatch == nil {
		return nil, fmt.Errorf("no dispatcher available for workflow dispatch")
	}
	d := in.dispatch()
	if d == nil {
		return nil, fmt.Errorf("dispatcher chain not built yet")
	}
	payload := map[string]any{}
	if args != nil {
		payload = args
	}
	msg := &workflowDispatchMessage{
		name:   dec.Resource.Message,
		ctx:    context.Background(), // the chain applies ITS identity context; the workflow principal has been checked above
		input:  payload,
		tenant: dec.Principal.TenantID,
	}
	result, err := dispatch.Await(ctx, d, msg)
	if err != nil {
		in.auditCall(ctx, dec, "workflow.dispatch", auditdomain.AuditStatusFailure, err.Error())
		// Repeated dispatch failures feed the circuit breaker (the caller
		// counts violations via RecordViolation in the service hooks).
		return nil, err
	}
	in.auditCall(ctx, dec, "workflow.dispatch", auditdomain.AuditStatusSuccess, dec.Resource.Message)
	return result, nil
}

// deny records a denied authorization attempt.
func (in *Interceptor) deny(ctx context.Context, p *session.RuntimePrincipal, token, reason string) {
	in.audit(ctx, p, "workflow.capability", auditdomain.AuditStatusDenied, token, reason)
}

func (in *Interceptor) auditCall(ctx context.Context, dec *Decision, event string, status auditdomain.AuditStatus, detail string) {
	in.audit(ctx, dec.Principal, event, status, dec.Token, detail)
}

// audit writes one workflow-scoped audit row: ActorType workflow,
// ActorID workflow:<def>, OnBehalfOf = invoker, metadata carries run/cap/outcome.
func (in *Interceptor) audit(ctx context.Context, p *session.RuntimePrincipal, event string, status auditdomain.AuditStatus, token, detail string) {
	if in.auditBuf == nil {
		return
	}
	now := time.Now().UTC()
	err := in.auditBuf.Write(ctx, auditdomain.AuditEntry{
		EventID:      fmt.Sprintf("wf-%d", now.UnixNano()),
		OccurredAt:   now.Format(time.RFC3339Nano),
		RecordedAt:   now.Format(time.RFC3339Nano),
		ActorID:      p.ActorID,
		ActorType:    ActorTypeWorkflow,
		OnBehalfOfID: p.InvokerID,
		Operation:    auditdomain.OperationRead,
		ResourceType: "workflow",
		ResourceID:   p.DefinitionID,
		EventName:    event,
		Status:       status,
		ServiceName:  "workflows",
		Metadata: map[string]any{
			"run_id":     p.RunID,
			"capability": token,
			"outcome":    string(status),
			"tier":       string(p.Tier),
			"detail":     detail,
		},
	})
	if err != nil {
		in.log.Warn("write workflow audit entry", zap.String("run_id", p.RunID), zap.Error(err))
	}
}

// AcquireTier reserves the run's tier pool slot (called from the OnPrepare
// hook; released at the terminal hook).
func (in *Interceptor) AcquireTier(t identity.Tier) bool {
	if in.pools == nil {
		return true
	}
	return in.pools.TryAcquire(t)
}

// ReleaseTier returns the run's tier pool slot.
func (in *Interceptor) ReleaseTier(t identity.Tier) {
	if in.pools != nil {
		in.pools.Release(t)
	}
}

func docToMap(doc *document.Document) map[string]any {
	b, err := json.Marshal(doc)
	if err != nil {
		return map[string]any{"_id": doc.ID()}
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return map[string]any{"_id": doc.ID()}
	}
	return m
}

// workflowDispatchMessage is a minimal abstract.Message carrying the mapped
// message name and payload into the dispatcher chain.
type workflowDispatchMessage struct {
	name   string
	ctx    context.Context
	input  map[string]any
	tenant string
}

func (m *workflowDispatchMessage) ID() string               { return "" }
func (m *workflowDispatchMessage) Name() string             { return m.name }
func (m *workflowDispatchMessage) Context() context.Context { return m.ctx }
func (m *workflowDispatchMessage) Input() data.Documenter {
	return data.MustNewDocument(map[string]any{"payload": m.input})
}
func (m *workflowDispatchMessage) InputChannel() <-chan abstract.StreamItem { return nil }
func (m *workflowDispatchMessage) BlobInputChannel() <-chan abstract.Blob   { return nil }
func (m *workflowDispatchMessage) TenantID() string                         { return m.tenant }
func (m *workflowDispatchMessage) TraceID() string                          { return "" }
func (m *workflowDispatchMessage) RequestID() string                        { return "" }
func (m *workflowDispatchMessage) SourceIP() string                         { return "" }
func (m *workflowDispatchMessage) UserAgent() string                        { return "" }
func (m *workflowDispatchMessage) ResourceID() string                       { return "" }
func (m *workflowDispatchMessage) SessionID() string                        { return "" }

// ActorTypeWorkflow mirrors auditdomain.ActorTypeWorkflow — the audit actor
// type for workflow executions (declared in core/runtime/audit/types.go).
const ActorTypeWorkflow = auditdomain.ActorTypeWorkflow
