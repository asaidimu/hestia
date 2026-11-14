# Workflow security model

Every registered Hestia workflow is a **tenant-scoped principal** with a
declared capability manifest, durable execution, per-run budgets, tier
isolation, and an auditable trail. This guide covers the security model,
manifest authoring, approvals, and quotas. The authoritative design lives in
[`todo/active/secure-workflow-runtime.md`](../../todo/active/secure-workflow-runtime.md).

## The pieces

| Piece | Where | What it owns |
|---|---|---|
| Runtime holder | `core/system/workflows/runtime` | Hermes lifecycle; Recover runs inside construction; deterministic startup rebuild; fail-closed pause binding; tier pools |
| Identity | `core/system/workflows/identity` | Tiers (T0–T3), manifests, principal status lifecycle, IAM projection |
| Token registry | `core/system/workflows/registry` | opaque token → platform resource mapping, hot-reloadable from settings |
| Session | `core/system/workflows/session` | frozen per-run principal snapshots (`_workflow_run_snapshots_`) |
| Interceptor | `core/system/workflows/interceptor` | authorize → op allowlist → tenant gate → budget → execute → audit for every node call |
| Budget | `core/system/workflows/budget` | durable per-run budgets, burst gates, circuit breaker |
| Nodes | `core/system/workflows/nodes` | `hestia.collection` (full CRUD), `hestia.blob` (full blob I/O), `hestia.dispatch` — the only paths into platform capabilities |

## Capability manifests

A manifest is a list of **opaque tokens**. Tokens are never raw collection or
message names — the validator rejects anything that looks like one (leading
underscore, containing `:`), and only tokens present in the registry resolve.

Operations are scoped per token: `op` is one operation or `"*"` for all
operations of the kind. Collection ops: `read`, `count`, `first`, `create`,
`update`, `delete` (full read/write I/O). Blob ops: `put`, `get`, `head`,
`list`, `delete` (full blob I/O against one namespace).

Operators define tokens in the settings store, keyed
`workflow.token.<name>`, as JSON overrides:

```json
{
  "kind": "collection",
  "collection": "_notification_",
  "op": "read",
  "min_tier": "T2"
}
```

```json
{
  "kind": "message",
  "message": "system:notifications:send",
  "min_tier": "T1"
}
```

```json
{
  "kind": "blob",
  "collection": "workflow-reports",
  "op": "*",
  "min_tier": "T2"
}
```

A blob token grants operations against the ONE namespace in `collection` —
a token for namespace A can never read or write namespace B (tested).
`blob` resources use the `collection` field as the namespace ID.

The registry hot-reloads these without a restart. Unknown or disabled tokens
never resolve — a manifest referencing them is rejected at registration.

### Tiers

The tier is **derived**, never authored: it is the highest `min_tier` among
the manifest's resolvable tokens (empty manifest → T0).

| Tier | Meaning | Auto-approval | Pool capacity |
|---|---|---|---|
| T0 | orchestration, no platform capabilities | yes (≤ T1) | 16 concurrent runs |
| T1 | scoped data reads | yes (≤ T1) | 12 |
| T2 | privileged collection/message access | operator approval required | 6 |
| T3 | system-level access | **root only** can even register | 2 (dedicated) |

## Approvals

`definition:create` validates the manifest (token existence, tenant scope,
derived tier, T3 operator rule) and then:

- **T0/T1** — auto-approved: the principal goes `active`, an approval grant
  (`scope: "auto"`) is recorded, and the workflow registers immediately.
- **T2/T3** — the definition and principal go `pending_approval` and the
  workflow **never reaches Hermes** until an operator calls
  `system:workflows:definition:approve`. The approval records a grant
  snapshot: approver identity, manifest hash, and version.

Editing a manifest bumps the manifest **version**, pends the principal, and
tears the live workflow down — the new version must be re-approved. The
grant hash makes every approval verifiable: a run recorded under manifest
hash A can be refused at resume time when the current approval is hash B
(`DefinitionPolicy`).

## Runtime enforcement

At trigger time the service resolves the principal:

```
client credentials (cron/internal): effective = manifest ∩ approved grant
on-behalf-of:                       effective = manifest ∩ grant ∩ invoker grants
dispatch chains:                    inherit the caller's effective caps as an upper bound
```

`OnPrepare` — the first point where Hermes' minted run ID is known — freezes
the principal into `_workflow_run_snapshots_` keyed by run ID, **moves the
ephemeral trigger token out of the event payload/run state into the snapshot
row**, and arms the run: tier-pool slot acquired, durable budget row created.
Every node call resolves identity **by run ID from the snapshot** — node
contexts are `context.Background()`, so nothing else can inject identity.

Node calls go through the interceptor:

1. **Authorize** — the capability must be in the run's effective set, resolve
   in the registry, and pass an explicit `AccessController.Can` check with
   the projected `iam.Identity` (context-style, never auth claims).
2. **Gate** — per-tenant aggregate gate (fail closed), per-workflow burst
   gate at arm time, per-run budget reservation (`calls`/`docs`/`dispatches`).
3. **Execute** — full collection I/O through persistence: `create` is
   schema-validated against the collection schema BEFORE the write, `update`
   and `delete` require an explicit filter (bulk overwrites from workflows
   are structurally impossible), reads are truncated; `hestia.blob` moves
   real bytes (base64 in node args) against one namespace with a per-call
   size cap; dispatches go through the **normal dispatcher chain** so
   downstream auth/rate-limit/audit still apply.
4. **Audit** — every call writes an audit row: `actor_type: workflow`,
   `actor_id: workflow:<definition>`, `on_behalf_of`, and
   `{run_id, capability, outcome}` metadata.

`Resume` re-validates the snapshot against current policy and **fails closed**
when the principal is suspended, the manifest hash drifted, or any capability
was revoked.

## Budgets and the circuit breaker

Budgets are durable (`_workflow_budgets_`) with tier defaults (e.g. T0:
200 node calls, 1000 docs, 20 dispatches, 10 MiB of blob bytes, 5 min wall
clock; T3: 50000 calls, 500000 docs, 5000 dispatches, 2 GiB, 2 h). Reserve
happens before execution; a zero remaining count fails the node with
`RateLimited{scope:"run"}` — the V12-corrected consequence matrix:

| Signal | Consequence |
|---|---|
| per-run budget exhausted | node fails `RateLimited{scope:"run"}` |
| per-workflow burst exceeded | new run starts rejected |
| sustained abuse (violations ≥ threshold) | circuit breaker **suspends the principal** (durable — survives restart) and notifies the owner |
| per-tenant aggregate exhausted | fail-closed node gate |
| global | Hermes `Options.MaxActiveRuns` |

Suspension is a principal-status write, so it survives restart; `resume`
requires an operator and resets the violation counter.

## Operator runbook: quarantine and recover

1. **Detect** — `system:workflows:runtime:health` exposes
   `suspended_principals`, `tier_pools_saturated`, `pending_pauses`, and the
   startup rebuild's `failed_definitions`/`rebuild_error`.
2. **Contain** — `system:workflows:principal:suspend` (durable, immediate:
   the live workflow is torn down and paused runs refuse to resume).
3. **Inspect** — `system:workflows:run:snapshot` (frozen principal),
   `system:workflows:run:actionlog` (durable per-run log), and the audit
   store (`actor_type: workflow` rows).
4. **Recover** — fix the manifest or token mapping, then
   `system:workflows:definition:approve` for the corrected version, and
   `system:workflows:principal:resume` to re-arm. Startup fails closed with
   a non-zero count of `PendingPauses` when a staged pause cannot be bound —
   resolve the definition problem, then reboot.

## Messages

| Message | Intent |
|---|---|
| `system:workflows:definition:approve` / `:reject` | approval decisions (root) |
| `system:workflows:principal:suspend` / `:resume` / `:revoke` | principal lifecycle |
| `system:workflows:runtime:health` / `:storage` | posture + durable-log footprint |
| `system:workflows:run:budget` / `:snapshot` / `:actionlog` | per-run diagnostics |

The TypeScript client mirrors all of them on the workflows store
(`client/packages/core/system/workflows/`).
