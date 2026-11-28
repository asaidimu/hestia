# Resource-level security (Epic A)

Status: **planned** — not started. This epic is the prerequisite for
[`workflow-runtime-hardening.md`](workflow-runtime-hardening.md) (Epic B):
almost every remaining runtime security/limit gap is a symptom of the missing
resource layer.

## Goal

Authorize **what an actor may do to a specific resource** — not just which
message it may call — and make the answer enforceable for multi-row operations,
not merely a yes/no.

Concretely, every authorized operation returns three things:

1. **allow / deny**,
2. a **predicate** to AND into the query (or fields to stamp on create), so
   "list/read many" is safe without a per-row check,
3. **quota claims** to reserve *before* the operation runs.

That trio is what closes cross-tenant reads, cross-tenant and mass writes, the
`_settings_` capability-escalation loop, and unlimited blob I/O — all at one
seam instead of per service.

## Why now — what the code actually does today

Verified 2026-11-15 on `secure-workflow-runtime-phase1`:

| Fact | Evidence |
|---|---|
| The IAM evaluator already supports resource-aware rules (CEL over `identity`, `resource`, `environment`) | go-iam `iam/access.go:29-37`, `iam/types.go:157-163` |
| `SecureDispatcher` already passes a `resource` to `Can` | `core/runtime/secure-dispatcher.go:129-137` |
| Only one message implements `ResourceContextExtractor`, and it returns just the collection name | `core/abstract/dispatcher.go:116`, `core/system/collections/query.go:71` |
| `resource_id` is plumbed annotation → ctx → `msg.ResourceID()` but consumed **only by the access log** | `core/interface/http/register.go:148-150,310-312`; `core/runtime/context/context.go:37,80`; `core/runtime/access-log-dispatcher.go:189` |
| Policies are per-operation: `tenant:operation → rule key`; rules are only `root` / `authenticated` / `public` | `core/system/policies/permissions.go:27-56`; 115 root, 15 authenticated, 10 public bindings |
| No service filters on `tenant_id`; collections and blob namespaces are global | `core/system/collections/*.go`, `core/system/blobs/*.go` (grep: no tenant use outside tests) |
| Workflows bypass the message layer entirely and reimplement authority (capability tokens + snapshots) | `core/system/workflows/{registry,session,interceptor,budget}` |
| Consequence already live: `hestia.collection` can read/update/delete across tenants with no row cap; `hestia.blob` owns a whole namespace; a token over `_settings_` can mint `workflow.token.*` and `Registry.Resolve` lazily reloads it | `workflows/interceptor/interceptor.go:169-375,558-740`; `workflows/registry/registry.go:126-143`; `core/system/provider.go:196-216` |

Note: `system:collections:*` is currently `root`-only, so the human-facing gap
is latent. It is **live for the workflow runtime** and for any future
non-root grant, which is precisely why this lands before Epic B.

## Model

### Resource references

```go
// core/runtime/authz
type Kind string // "collection", "document", "namespace", "blob",
                // "workflow_definition", "run", "setting", "user", "tenant"

type Ref struct {
    Kind   Kind
    ID     string
    Parent string // e.g. collection name for a document
    Tenant string
    Owner  string
    Scope  Scope // ScopeGlobal | ScopeTenant | ScopeOwner | ScopeSystemOnly
}
```

Each schema (or service, for non-collection resources) declares its scope:

- `tenant` — rows carry `tenant_id`; the authorizer injects `tenant_id = actor.tenant`.
- `owner` — rows carry `owner_id` (and `tenant_id`); predicate is owner (plus tenant).
- `global` — shared reference data; readable by authenticated actors, writable by root.
- `system_only` — never grantable to a non-operator subject (`_settings_`,
  `_workflow_*`, `_pipeline_*`, `_iam_*`, `_api_key_*`, `_audit_*`, `_access_log_`).

Classification replaces every hardcoded denylist and makes the
`_settings_ → workflow.token.* → Reload` escalation impossible by construction.

### Grants

One collection, `_resource_grants_`:

| Field | Notes |
|---|---|
| `subject_kind` / `subject_id` | `user`, `tenant`, `api_key`, `service`, `workflow` |
| `resource_kind` / `resource_id` | plus `prefix: bool` for subtree grants (blob keys, document prefixes) |
| `verbs` | `read`, `create`, `update`, `delete`, `list`, `dispatch`, `put`, `get`, … |
| `conditions` | v1: structured equality (`{"field": "...", "value": "..."}`); CEL later |
| `expires_at`, `status` (`active`/`revoked`), `granted_by` | lifecycle |
| `version`, `hash` | invalidation + audit; a scope change is a new version |

Grants are projected two ways so existing machinery keeps working:

- into `iam.Identity.Permissions` as `resource:<kind>:<id>:<verb>` (CEL rules can use them),
- as the structured `resource`/`environment` payload for `Can`.

### Quotas as resources

`_resource_quotas_` + `_resource_quota_counters_`, keyed by
`(subject|resource, dimension)`: `calls`, `docs`, `bytes`, `dispatches`,
`requests`, `blob_count`, with `limit`, `window_ms` (0 = lifetime/per-run) and
an optional `profile` name.

This generalizes what `workflows/budget` already does with run IDs. Tier
profiles (`T0..T3`) become named quota profiles; `budget.TenantGate`'s
hardcoded 6000/min becomes a row.

### Authorizer

```go
// core/runtime/authz
func (a *Authorizer) Decide(ctx context.Context, actor Actor, ref Ref, verb Verb) (Decision, error)

type Decision struct {
    Allowed   bool
    Predicate Predicate   // AND-ed into queries; stamped on create
    Quotas    []QuotaClaim
    Reason    string
    Grant     *Grant      // for audit
}
```

Rules of the road:

- Unknown kind / missing descriptor / unknown subject ⇒ **deny** (fail closed).
- `IsSystemIdentity` bypass stays, is explicit, and emits an audit entry.
- CEL decides; the predicate enforces. The predicate must originate in Hestia —
  a policy rule cannot rewrite a query.
- Deny responses must not distinguish "not found" from "not yours" (no
  existence oracle).

## Phases

### A0 — Settle the five decisions

- [ ] Confirm the enforcement seam: **persistence/blob decorator + declared
      descriptors** (recommended) rather than per-service checks or extending
      the message layer.
  - **Context:** today only messages carry a resource, and the workflow runtime
    never uses messages — it calls persistence directly. A decorator is the only
    seam that covers message handlers, workflows, cron and internal callers
    without special-casing. Message-level policy stays the coarse gate.
- [ ] Confirm storage home: `core/system/access` for grants/quotas (recommended;
      `core/system/policies` stays message-level).
- [ ] Confirm subject model: user / tenant / api_key / service / `workflow:<def>`.
      Decide whether internal callers get a real subject or only the audited
      system bypass.
- [ ] Confirm predicate language: structured `{field, op, value}` v1
      (recommended — mirrors the shape `interceptor.buildFilter` already
      restricts callers to), CEL later.
- [ ] Confirm default mode for existing installs: `shadow`.

### A1 — Descriptor + kind registry

- [ ] Add `core/runtime/authz`: `Ref`, `Scope`, `Kind`, `Descriptor` interface,
      kind registry, `Actor` extraction from ctx (`iam.Identity` +
      `runtimecontext.TenantID` + `user_id`).
- [ ] Add schema/service scope declarations. Preferred: a new annotation field
      on `@hestia.register`-adjacent schema metadata (`resource_scope`,
      `tenant_field`, `owner_field`), emitted by codegen; fall back to a
      service-registered descriptor map for non-collection kinds (blobs,
      workflows, settings).
- [ ] Return a full `Ref` from `collections.QueryCommand.ResourceContext()`
      (collection + tenant + eventual per-document refs), and implement
      `ResourceContext()` on the next tranche of messages (collections,
      blobs, settings, users) — no behaviour change yet; CEL `resource` stops
      being nil.
  - **Files:** `core/abstract/dispatcher.go`, `core/system/collections/query.go`,
    `core/system/blobs/*`, `core/runtime/authz/*.go`, `cmd/hestia` codegen.
  - **Gate:** unit tests for descriptor resolution; a message-level `Can` call
    receives a non-nil `resource` for collection/blob/settings operations;
    `go test ./core/runtime/... ./core/system/collections/...` green.

### A2 — Grants + quotas persistence

- [ ] Schemas + codegen + migrations for `_resource_grants_`,
      `_resource_quotas_`, `_resource_quota_counters_` under
      `core/system/access/model/` (anansi codegen + `migrate generate`, per
      `core/system/users` reference).
- [ ] `GrantStore` (read-through cache, explicit invalidation on write,
      expiry-aware) and `QuotaStore` (pre-reserve / commit / release,
      hydrated on demand).
- [ ] Project grants into `iam.Identity.Permissions` on identity build
      (`core/runtime/context/identity.go` / claims projection).
- [ ] Messages: `system:access:grant:create|revoke|list`,
      `system:access:quota:set|list` — annotated, regenerated, root-only,
      audited with the target resource and matched grant hash.
- [ ] Revocation/expiry semantics: a revoked or expired grant is a *visible*
      denial (reason code), never a silent drop.
  - **Gate:** tests for grant resolution/expiry/revocation/prefix matching,
    hash+version invalidation, quota reserve-before/commit/refill, and cache
    invalidation on revoke. `go test -race` on the new packages.

### A3 — Authorizer

- [ ] Implement `Decide` (allow/deny + predicate + quota claims + reason),
      composing: system bypass → grant match (subject, kind, id/prefix, verbs,
      conditions) → scope predicate → quota claims → CEL rule (optional
      `Can`) → decision.
- [ ] Emit one audit entry per decision (allow and deny) with subject,
      resource, verb, matched grant, predicate digest, and quota claims.
- [ ] Error surface: `common.SystemError` codes (`AUTHZ_DENIED`,
      `AUTHZ_UNKNOWN_RESOURCE`, `AUTHZ_UNKNOWN_SUBJECT`,
      `AUTHZ_QUOTA_EXHAUSTED`) so denials are machine-readable.
  - **Gate:** table tests covering allow, deny, tenant predicate, owner
    predicate, global/system_only, prefix grant, expiry, quota exhaustion.
    Property test: for any actor/ref/verb, `Decide` never returns
    `Allowed` without either a matching grant or the system bypass.

### A4 — Persistence + blob decorators (shadow mode)

- [ ] `authz.Persistence` wrapping `base.Persistence`: `Collection(ctx, name)`
      returns a guarded collection that
  - ANDs the predicate into `Query`/`Filter` (never replaces a caller filter),
  - stamps `tenant_id`/`owner_id` on create and rejects conflicting values,
  - adds the predicate to `CollectionUpdate`/`Delete`, enforces a **row cap**
    (pre-`Count`, refuse above the remaining quota) and reserves quota
    **before** mutating,
  - schema-validates update patches the way create already is,
  - keeps `unsafe=false` unconditionally.
- [ ] `authz.BlobStore` wrapping `blobutil.BlobStore`: namespace authorization,
      per-subject key prefix (`wf/<subject>/`) for workflow subjects, reserved
      namespace classification, content-type allowlist (or forced
      `Content-Disposition: attachment`), size/quota pre-reserve.
- [ ] Mode switch: `AUTHZ_MODE=legacy|shadow|strict` (env + per-collection
      override in settings). Shadow logs would-be denials/predicates as audit
      events and never blocks.
  - **Files:** `core/runtime/authz/`, `core/system/provider.go` (wrap once at
    construction), `core/runtime/config.go`.
  - **Gate:** shadow-mode parity suite: every currently root-only flow still
    succeeds and logs no would-be denial; the workflow test suite is unchanged
    except for new shadow audit rows; `go test -race ./core/...` green.

### A5 — Flip to strict, one collection at a time

- [ ] Order: `notifications` → `schedules` → `users` → `workflows` (definition/
      principal/snapshot/grants) → global reference collections.
- [ ] Decide and implement the backfill policy for **existing rows with empty
      `tenant_id`** (today they would be invisible under a tenant predicate):
      classify as `global`/`legacy` until backfilled, or backfill from the
      owning user/session; document the choice per collection.
- [ ] Remove per-service ad-hoc checks that the decorator now covers (workflow
      interceptor's tenant/row checks, any service-level tenant guards) in the
      same change that flips that collection — no dual enforcement.
- [ ] Cross-tenant negative test matrix per collection: read/update/delete by a
      foreign tenant must deny (and must not leak existence); root/system
      unaffected.
  - **Gate:** strict mode on the flipped set with zero regressions in
    `go test -race ./core/...`; new tests fail if the predicate is dropped.

### A6 — Quota unification

- [ ] Reimplement `workflows/budget.Store` over `QuotaStore`
      (subject `run:<id>`, profile `tier`); delete `budget.TierDefaults` as a
      special case and make tiers quota profiles.
- [ ] Delete `budget.TenantGate`'s hardcoded 6000/min; express it as a quota row.
- [ ] On run resume (including after restart), hydrate quota counters from the
      durable rows instead of failing closed on a cold cache.
  - **Gate:** budget/resume/restart tests green, including
    `core/system/workflows/restart_test.go`; a resumed run can spend against its
    restored quota.

### A7 — Documentation + parity guarantees

- [ ] `docs/guide/security-model.md`: actor kinds, scopes, grant lifecycle,
      quota profiles, the three-part decision, shadow→strict rollout, and how to
      add a new resource kind.
- [ ] Reference implementation note in `docs/guide/collections.md` and
      `docs/guide/blobs.md` pointing at the decorator (scope declaration is part
      of the schema contract).
  - **Gate:** every new message/collection added after this epic either declares
    a scope or fails codegen/lint.

## Test plan

- **Unit:** descriptor resolution, grant matching (id/prefix/verbs/conditions/
  expiry), quota reserve/commit/refill/hydrate, predicate composition.
- **Integration:** cross-tenant matrix per strict collection; create stamping;
  update/delete row cap; blob key prefix and reserved namespace; settings write
  denied for non-operator subjects (the escalation chain from the review).
- **Shadow parity:** replay the existing test suite in shadow mode and assert
  zero would-be denials for today's sanctioned flows.
- **Race:** `go test -race ./core/...`.
- **Performance:** tenant predicate must be index-backed; measure
  `system:collections:document:query` before/after on a seeded collection.

## Risks

| Risk | Mitigation |
|---|---|
| Predicate composed as OR instead of AND (over-permissive) | Predicate is a conjunct list owned by the decorator; caller filters are merged under it; property test asserts caller filter cannot widen the result set |
| Existing rows have no `tenant_id` (mass invisibility) | Per-collection backfill/classification decision in A5 before flipping strict |
| Stale allow in caches after revocation | Explicit invalidation on grant write + short TTL + deny-on-error |
| System bypass abused by new code paths | Single helper, audited, reviewed; grep gate in tests (`IsSystemIdentity` call sites) |
| Dual enforcement divergence during migration | The flip commit deletes the per-service check; no long-lived overlap |
| Decorator becomes a performance bottleneck | Decide once per (subject, ref, verb) with a request-scoped cache; benchmarks in A4 |
| Blob subject prefix breaks existing workflow docs | Workflow blob I/O is brand new (unreleased on this branch); no migration needed |

## File map (expected touch points)

| Path | Change |
|---|---|
| `core/runtime/authz/` | Ref/Kind/Descriptor, Authorizer, Decision, predicate, quota client, decorators |
| `core/runtime/context/context.go` | Actor accessors (tenant/owner/subject), identity projection hooks |
| `core/runtime/secure-dispatcher.go` | Pass the full `Ref`; keep message-level rule gate |
| `core/abstract/dispatcher.go` | `ResourceContextExtractor` returns a `Ref` (backwards-compatible shim) |
| `core/system/collections/query.go` | Full `Ref` for query commands |
| `core/system/access/` | New system feature: schemas, models, handlers, policies, seeding |
| `core/system/provider.go` | Wrap persistence/blobs once; wire stores into DI |
| `core/runtime/config.go` | `AUTHZ_MODE`, cache TTLs, per-collection overrides |
| `core/system/policies/` | Keep message-level rules; project resource permissions |
| `cmd/hestia` (codegen) | `resource_scope`/`tenant_field`/`owner_field` annotations |
| `docs/guide/security-model.md` | New guide |

## Definition of done

- Every collection and blob namespace has a declared scope, enforced at the
  persistence boundary; unknown scope is a build/lint failure.
- A non-operator actor cannot read, mutate or enumerate another tenant's row,
  regardless of caller-supplied filter, and cannot touch a `system_only`
  resource.
- Revocation, expiry and quota exhaustion are visible denials with stable codes
  and audit rows.
- Quotas are one mechanism, used by workflows, tenants, collections and blobs.
- The workflow runtime no longer needs its own authority implementation — Epic B
  consumes `authz.Decide`.
