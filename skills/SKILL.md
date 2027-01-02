---
name: hestia
description: Build applications on hestia, the embedded Go application framework (auth, authorization, schema-driven persistence, blobs, notifications, scheduling, audit — one binary, no external services). Use this whenever the user is working on a Go project that imports `github.com/asaidimu/hestia/core`, calls `hestia.Setup`, wires `SetupConfig.Modules`, writes a module/feature with `abstract.MessageRegistration`, names messages `module:feature:scope:action`, binds DTOs via `BindToTag`/projections, or asks to add persistence, auth, an API endpoint, or a collection to such an app. Also use it when the agent is inside the hestia repo itself and wants to add/extend a built-in feature, understand message routing, bootstrap, or the dispatcher chain. If the task is about the underlying go-anansi persistence layer (schema.json, codegen, migrations, ModelCollection) reach for the `anansi` skill instead — but reach for THIS skill first to understand where the feature fits. If the task is *inside* go-anansi's own source, that's a contributing task — neither skill applies. The skill is organized as ordered stages (init → module → model → service → autogen → test → fix); orient to the current stage before acting.
---

# Building applications on hestia

hestia is an **embedded application framework for Go**. It turns a message-routing
kernel into a full API server: auth, authorization, schema-driven persistence,
blobs, notifications, schedules, audit — all in one binary. You declare your app
as a set of **modules** and **features**; the framework derives HTTP routes,
permission scopes, and SDK methods mechanically from message names.

**The mental model: your app is a set of named messages. Everything else —
routes, permissions, SDK methods, HTTP plumbing — is derived.** A message name
is a colon-delimited quadruple `module:feature:scope:action`; the intent verb
(create/read/update/delete/query/stream/check) selects the HTTP method.

> **hestia is under heavy, daily development.** APIs break between releases.
> Prefer patterns copied from working code in the repo over the README, which is
> a snapshot. The canonical references are `core/system/users` (feature shape)
> and the bundled templates in `skills/references/`.

---

## 0. Orient first — every task, before writing code

State, in one short block:

1. **Stage** — Init | Module | Model | Service | Autogen | Test | Fix (below).
2. **Evidence** — what the user asked for, and what files already exist.
3. **Wire contract** — for each operation you will touch: *input type / output
   type / result kind*. (Skip only for pure Stage-1/5/7 housekeeping that
   changes no operation.) If you cannot write the contract, you are not ready
   to code it — resolve that first (usually: go to the Model stage).
4. **Next single action** — exactly one.

Then follow **only** that stage's section. Ignore the others for this turn.

Stage routing:

| User signal | Enter at |
|---|---|
| "new app", empty dir, `hestia init` | Stage 1 — Init |
| "add module X", new domain area | Stage 2 — Module |
| "add feature Y", "CRUD for Z", new entity | Stage 3 — Model (schema first, always) |
| New endpoints on an existing schema'd entity | Stage 4 — Service |
| After any schema or handler change | Stage 5 — Autogen/Sync |
| "test this", after handlers land | Stage 6 — Test |
| Bug, schema change, policy tweak | Stage 7 — Fix/Evolve |

**Illegal jumps.** Never write handlers before the model + DTOs exist (Stage
3 → 4). Never test before autogen (Stage 5 → 6) — you would be testing stale
registrations. If unsure, prefer the earliest incomplete stage.

---

## Stage 1 — Init

**Goal:** a compiling binary with the built-in system surface, plus the
project config the CLI codegen needs.

**Checklist**
1. `hestia init <module-path>` (or hand-write `main.go` calling `hestia.Setup`
   — see `examples/basic/`). For a reusable-module library (no application):
   `hestia init <module-path> --library` — `pkg/` layout, no commands, every
   module a published unit with README + doc.go; consumers wire modules via
   `SetupConfig.Modules`.
2. Confirm `hestia.json` exists at the project root with `module`, `core_dir`
   (default `core`), `modules_dir` (default `modules`), `autogen`
   (default `internal/autogen`). **Without it, every `hestia generate` /
   `hestia sync` / `hestia generate service` command fails or mis-locates
   code.** Add `"sdk": { "out": "sdk.gen.ts" }` if a TS client is in play.
3. Set dev credentials in `SetupConfig` (`AdminEmail`/`AdminPassword`/
   `ForceBootstrapped: true`) so the app is usable on first boot.
4. Boot it.

**Commands:** `go run .` (or the `cmd/test-server` pattern).

**Done when** (all mechanical):
- `go build ./...` exits 0.
- The server boots and an authenticated `POST /api/system/auth/session/create`
  with the dev credentials returns a session.
- `hestia generate modules` runs without error (proves the config + layout).

**Common mistakes:** missing `hestia.json` (codegen silently has no project);
relying on env vars for the admin seed (pass it via `SetupConfig`); wrong
`module` path in `hestia.json` (regenerations write unresolvable imports).

**Handoff:** → Stage 2 for the first custom module, or Stage 3 for the first
feature on an existing module.

---

## Stage 2 — Module

**Goal:** a module skeleton wired into boot.

**Checklist**
1. `hestia add module <name>` or copy `references/module-template.md`.
2. Implement `Name()`, `Migrate(ctx, p)`, `Setup(ctx, rt)`, `Capabilities(rt)`
   (embed `module.BaseModule` for the no-ops).
3. Wire it into `SetupConfig.Modules` (via the autogen registry —
   `hestia generate modules`).
4. **If your service touches another module's collection** (e.g. resolves
   another module's generated model singleton), apply that module's migrations
   inside your own `Migrate` first — `othermigrations.Apply(ctx, p)` is
   idempotent. The generated module registry is **sorted alphabetically and
   knows nothing about `Dependencies()`**, and modules register one-at-a-time
   in registry order — so alphabetical order (e.g. `academics` before `person`)
   otherwise constructs your service before the collection it needs exists.

**Commands:** `hestia generate modules`.

**Done when:**
- `go build ./...` exits 0 and the module appears in `internal/autogen/modules.go`.
- The app boots end-to-end (a module whose DI construction fails crashes boot).

**Common mistakes:** moving module directories without fixing import paths
(the #1 reason generated code stops compiling — regenerate and check the
imports point at real packages); hand-editing `autogen/modules.go`.

**Handoff:** → Stage 3.

---

## Stage 3 — Model (schema first, always)

**Goal:** typed persistence for the entity: schema, generated model, domain
methods, DTOs.

**Checklist**
1. Create/edit `model/<name>.schema.json` (`hestia add model <module>
   <service> <name>` to scaffold). Field key = the field name; codegen
   normalizes UUIDs. Never re-key existing field IDs.
2. Declare `metadata.projections` — Input (with `input:` tags) and
   secret-free Output.
3. Run codegen: `hestia sync --dry-run` → `hestia sync` (migrations →
   codegen → service wiring → module registry, in order). Watch
   `git diff --stat` for unrelated regeneration.
4. Domain methods in `model/<feature>_utils.go` — `CreateX`/`UpdateX`
   (never shadow the collection's `Create`/`Update`). Creates via
   `document.New`, updates via `UpdateFrom`.
5. Input/output DTOs in `model/data_transfer_objects.go`, following the
   contract rules in Stage 4 (write the DTOs *now*, not after the handlers —
   they are the contract).

**Done when:**
- `hestia sync` runs clean; a **second** run is a no-op (`git diff --exit-code`).
- `go build ./...` exits 0; `<name>.model.go` exists and was never hand-edited.
- Every operation planned for Stage 4 has a named input type and output view
  in `data_transfer_objects.go` (fill the wire-contract table from §0).

**Common mistakes:** hand-editing `*.model.go`; skipping projections and
binding ad-hoc structs; making every payload field `map[string]any` "for
flexibility" — that deletes the client SDK types and server-side validation
in one move.

**Handoff:** → Stage 4.

---

## Stage 4 — Service (handlers + the wire contract)

**Goal:** message handlers whose signatures *are* the wire contract. The
codegen reads the signature; whatever it cannot infer, the SDK renders as
`unknown`.

**Checklist**
1. Handlers are methods on the service struct in `handler.go`, each annotated:
   ```go
   // @hestia.register(
   //   name="module:feature:scope:action",
   //   intent="read",
   //   rule="root",
   //   resource_id="id",
   //   description="Get a widget",
   // )
   ```
2. `service.go` defines `New<Feature>Service(rt)` resolving persistence and
   models from the container. `feature.go`/`services.go` wiring is generated
   by `hestia generate service` — never hand-write `registrations.go`.
3. Bind inputs with typed projections (`msg.Input()` arrives pre-bound via
   the `Handle*` adapters — never re-bind by hand).

### The contract rules (these are rules, not examples)

1. **Every message declares its wire output.** A handler either returns a
   typed value — `(*model.XView, error)` — so codegen emits
   `dispatch.HandleDocument[TIn, *XView]` + `Output: SchemaFromType[XView]()`,
   or, when it must build `*abstract.Result` itself, declares `output="Type"`
   in the annotation. A document/documents/page result with no `Output:`
   yields `Promise<unknown>` in the SDK.
2. **Views are structs** embedding `document.DocumentModel` tagged
   `json:"-" anansi:"-"`, constructed with `document.New(&XView{...})`,
   mirroring `core/system/users`' `UserPublic`. Exclude `_metadata_` and
   other storage internals.
3. **List kinds keep raw handlers + an output envelope.** `result="page"` /
   `result="documents"` + `output="model.XListOutput"`, where the list
   output type is a struct with one field — `Documents []XView` tagged
   `anansi:"documents"` — which the SDK unwraps to the element type. (Same
   pattern as `apikeys`/`collections`/`audit` in core.)
4. **Inputs are typed projections; `map[string]any` payloads are an explicit
   exception** reserved for QDSL passthrough (copy the `UserQueryInput`
   comment contract). A map create/update input becomes
   `Record<string, unknown>` in the SDK and disables projection validation.
5. **Input section fields carry NO `required=true`** — required sections
   currently fail HTTP validation upstream (devnote `#http-20270101-001` in
   `core/interface/http/doc.go`: hestia's own `users:user:create` is affected).
   Enforce requiredness in the handler with `validationError`.
6. **Enum types used in reflected Input/Output schemas must carry
   `values=a|b|c`** on first use — generated `*.model.go` enum tags don't
   have them and reflection panics (devnote `#sdk-20270101-001` in
   `core/runtime/dispatch/input.go`). Use view-local types with explicit
   `values=` rather than referencing generated enum types directly.
7. **Message names are exactly four segments.** A fifth segment exiles the
   operation to the SDK's stringly `sdk.operations["<full-name>"]` fallback
   instead of the nested service tree.
8. **Result helpers, never hand-built Results:**
   `dispatch.NewDocumentResult/NewDocumentsResult/NewPageResult/...`; build
   custom output DTOs by embedding the public projection (see
   `APIKeyCreatedOutput` in `references/feature-template.md` §2).

### Deviation → consequence (predict the SDK without reading the generator)

| Go-side deviation | Generated TS |
|---|---|
| No `Output:` on a document/documents/page op | `Promise<unknown>` |
| `map[string]any` payload field | `Record<string, unknown>` |
| `required=true` on an input section field | every HTTP request fails validation (upstream bug) |
| 5-segment message name | `sdk.operations["…"]` fallback, not the nested tree |
| `blob`/`stream`/`raw` result kind | no wrapper; `api.dispatch` only |
| Output reflects internal `document.Document` | dropped → `unknown` |

**Done when:**
- Every handler compiles with a typed signature or an `output=` annotation.
- `hestia generate services` runs clean and emits
  `HandleDocument/HandleDocuments/Handle` + `Output:` lines matching the
  annotations.

**Common mistakes:** returning `(*abstract.Result, error)` "for flexibility"
(it is the one signature choice that silently deletes the whole module's
output typing); sharing one generic `PayloadInput{map[string]any}` across
entities; inventing routes (they are derived — nothing to register by hand).

**Handoff:** → Stage 5 (always — annotations are inert until regenerated).

---

## Stage 5 — Autogen / Sync

**Goal:** generated artifacts in sync with the source of truth, and the
contract gates green.

**Commands (in order)**
```bash
hestia sync                      # migrations → codegen → service wiring → registry
hestia generate modules          # registry (skip if sync ran it)
hestia generate sdk              # typed TS SDK (needs the module registry)
```

**Done when** (all mechanical — treat any miss as a failure, not a warning):
- `go build ./... && go vet ./...` exit 0.
- `hestia generate services` re-run produces no diff.
- `hestia generate sdk` prints **zero `warning:` lines** (stderr is part of
  the contract — read it).
- `grep -nE "Promise<unknown>|unknown\[\]" sdk.gen.ts` → empty.
- `Record<string, unknown>` appears only on genuinely free-form map fields
  (`details`, `metadata`, `personality`).
- `grep -n "^    operations: {" sdk.gen.ts` → no fallback map (unless a
  non-standard name was a deliberate decision).
- SDK compiles: `tsc --noEmit` with strict flags against a typed usage file.

**Common mistakes:** reading only stdout and missing the warnings on stderr;
regenerating before annotations are complete; forgetting that `hestia sync`
never generates SDK artifacts (it must not boot the app) — `generate sdk` is
its own step.

**Handoff:** → Stage 6.

---

## Stage 6 — Test

**Goal:** green unit tests *and* at least one live HTTP check.

**Checklist**
1. Unit tests: `DangerouslyReset<Model>()` + `Init<Model>(testutil.NewPersistence(t))`;
   build inputs with `testutil.InputDoc(t, <InputSchema>(), \`{"arguments": ...}\`)`;
   attach claims via `runtimecontext.ContextWithClaims(ctx, &abstract.Claims{...})`.
2. Dispatch-level tests exercise handlers directly. **They bypass the HTTP
   input path** — a handler can pass dispatch and still fail over HTTP
   (devnote `#http-20270101-001` proved exactly that). So:
3. One live HTTP check per new operation: boot the app (or `cmd/test-server`),
   `POST /api/system/auth/session/create` (`admin@test.local` /
   `password123`), then hit the new route with a conforming body and assert
   both the happy path and one failure path (bad id / invalid payload).

**Done when:** `go test ./...` green on the touched packages, plus the live
happy/failure checks pass over HTTP.

**Common mistakes:** testing only through `Send()`/dispatch; hitting the
route with an unauthenticated session and reading the auth error as success.

**Handoff:** → Stage 7 loop for fixes, or Stage 3 for the next feature.

---

## Stage 7 — Fix / Evolve

**Goal:** smallest correct change, re-synced and re-verified.

**Checklist**
1. Identify the **owning stage** of the bug: schema/data → Stage 3;
   contract/handler → Stage 4; generated drift → Stage 5; test-only → Stage 6.
2. Change the source of truth only (schema, handler, annotation). **Never
   edit generated files to fix something** — the next `hestia sync` reverts
   you.
3. Re-run Stage 5 gates in full, then Stage 6 for the touched operations.
4. If boot fails at DI construction ("collection not found", "init X model"),
   that is Stage 2's migration-ordering rule, not a handler bug.

**Common mistakes:** patching `registrations.go`/`*.model.go` output;
"fixing" a validation error by deleting required business rules instead of
enforcing them in the handler.

---

## Configuration & extension points (reference)

`Setup` reads env vars then `SetupConfig` overrides. Key knobs:

| Concern | SetupConfig | Notes |
|---|---|---|
| Signing key (required) | `SessionSecret` | `SESSION_SECRET` |
| Port / prefix | `Port`, `APIPrefix` | |
| State | `DataDir`, `DBPath`, `BlobsDir` | SQLite embedded by default |
| Dev admin | `AdminEmail`, `AdminPassword`, `ForceBootstrapped` | pass via SetupConfig |
| Extensions | `Modules` | the primary lever — Stage 2 |
| Escape hatches | `Migrate`, `PersistenceFactory`, `DispatcherChainFunc`, `BuildInterfaces`, `OnBootstrapped`/`OnReset`, `Mailer`/`AppURL` | `Interfaces` appends extras |

HTTP auth order: session cookie (idle/absolute TTL, sliding refresh) →
`X-Api-Key` (validated via the internal apikey message) → anonymous, and the
policy engine decides. `Internal: true` hides a message from HTTP but keeps it
dispatchable. Policy bindings are declared in `policies.go` (`Binding{Name,
RuleKey, Description}`) and seeded; unbound messages default to `root`.

Request flow: `bootstrap → secure → ratelimit → throttle → tenant → blob →
recovery → audit → LocalDispatcher`. Never insert a chain link before
`secure`. Any identity holding a `system:*` permission skips the secure link —
treat it as root.

---

## Invariants — rules that never change

1. **Never hand-edit generated files.** `*.model.go`, `registrations.go`,
   `policies.go`, module `migrations/registry.go`, `autogen/modules.go` —
   `hestia sync` overwrites them.
2. **Never re-key schema field UUIDs.** Add with `"id": "<field-name>"`,
   delete by removal; renumbering corrupts migration history.
3. **Never shadow `Create`/`Update`/`Read` on a generated collection.**
4. **Never use map-based creates/updates.** `document.New` / `UpdateFrom`
   only; map updates bypass projection validation (and delete SDK types).
5. **Never insert a dispatcher chain link before `secure`.**
6. **Never grant `system:*` casually.** It bypasses `SecureDispatcher`.
7. **Never expose collection secret fields.** Output views exclude them;
   one-shot secrets via a custom output DTO only.
8. **Never build your own route table.** Routes are derived from message
   names.
9. **One app per process** (`boot.ProjectName` + model singletons are global).
10. **Claims beat caller-supplied ids.** `ClaimsFromContext` wins over a
    bound `user_id` except for admin/system callers.
11. **Every message declares its wire output** (typed return or `output=`)
    — no `Output:` on a document/documents/page op means SDK `unknown`.
12. **Inputs are typed projections; maps only for QDSL passthrough.**
13. **No `required=true` on input section fields** (upstream validation bug
    `#http-20270101-001`); enforce requiredness in handlers.
14. **Message names are exactly four segments.**
15. **Reflected enum fields carry `values=`** (upstream `#sdk-20270101-001`).
16. **A module touching another module's collection applies that module's
    migrations in its own `Migrate`** — the autogen registry is
    alphabetical and dependency-blind.

---

## References

- `references/feature-template.md` — copyable feature skeleton (schema, DTOs,
  domain methods, handler, registrations, policies, tests).
- `references/module-template.md` — copyable module skeleton + wiring.
- `references/platform-guide.md` — verified answers to the 101 platform
  due-diligence questions.

Repo pointers (verify specifics, don't rediscover patterns):
`core/hestia.go` (public API) · `core/abstract/` (envelope types) ·
`core/runtime/dispatch/` (`SchemaFromTypeWithTag`, adapters, result
constructors) · `core/system/users/` + `core/system/apikeys/` (canonical
features) · `examples/basic/`.

**Do not dig through hestia's runtime internals to rediscover patterns** —
the stages, templates, and reference features encode them. When a pattern
seems hard, that is usually a signal you are working against the grain:
re-check which stage you are in.
