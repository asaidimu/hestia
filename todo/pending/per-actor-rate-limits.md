# Per-actor rate limits and throttles (investigation)

**Status:** investigation only — no code changes yet. Created 2026-12-14 from a
request to investigate per-actor (API key and/or user) throttling/rate limits.

The goal is to answer, with evidence, whether Hestia can limit *individual
actors* (an API key, a user, a tenant) rather than a global bucket per
operation, and what it would take to make that real.

## What exists today

### Rate limiting is per-operation with a pluggable dimension

`RateLimitPolicy` is stored on `_operation_policy_` and carries an `Identity`
string (`rate_identity`), parsed by `parseRateLimit` in
`core/system/policies/service.go`.

`core/runtime/rate-limit.go`:

| `identity` | bucket dimension | final key |
|---|---|---|
| `user` | `GetUserID(ctx)` (`user_id` on the IAM identity) | `rate:user:<op>:<user_id>` |
| `ip` | `msg.SourceIP()` | `rate:ip:<op>:<ip>` |
| `apikey` | `extractAPIKeyID(ctx)` → `GetTokenID(ctx)` (`token_id`) | `rate:apikey:<op>:<token_id>` |
| `tenant` | `msg.TenantID()` | `rate:tenant:<op>:<tenant_id>` |
| `global` / unknown / empty dimension | none | `rate:global:<op>` |

Identity/claims are attached by the HTTP middleware before dispatch
(`core/interface/http/middleware.go:220` → `runtimecontext.ContextWithClaims`,
which calls `iam.WithIdentity`), so `user` and `tenant` dimensions work at
rate-limit time. Dispatcher order is `secure → ratelimit → throttle → tenant →
blob → audit` (`core/system/module.go:600-616`).

`rateLimitLookup` reads `LivePolicies.Get(":" + op)` (`core/system/module.go:579`),
so policies are keyed per operation only — there is no per-key or per-user
policy storage today.

### Finding 1 — `identity: apikey` is effectively broken

`SystemAPIKeys.ValidateKey` returns
`Claims{UserID, Operations, TokenType: "api_key"}` and **does not set
`TokenID`** (`core/system/apikeys/model/system_api_key_utils.go:197-201`). On
an API-key-only request nothing else fills `token_id`, so
`extractAPIKeyID` returns `""` and `buildRateLimitKey` falls back to
`rate:global:<op>`. All API keys therefore share a single bucket, and one
noisy key throttles every other key (and, with the same operation policy,
anonymous traffic too).

On the session-elevation path the middleware overwrites `token_id` with the
* session id* (`core/interface/http/middleware.go:105-110`), so elevating with
a key buckets by session, not by key. There is no `api_key_id` claim/property
anywhere.

### Finding 2 — `identity` values are never validated

`parseRateLimit` accepts any string (`core/system/policies/service.go`) and
`buildRateLimitKey` silently maps unknown values to the `default` branch
(global). A typo such as `"api_key"` therefore turns a per-key limit into a
global one with no error. Client types also type it as a bare `string`
(`client/packages/core/system/policies/types.ts:1-7`).

### Finding 3 — throttles have no actor dimension at all

`ThrottleDispatcher.Send` builds `key := "throttle:" + op`
(`core/runtime/throttle.go:87-113`). `ThrottlePolicy` has only
`limit`/`window`/`action` (`core/runtime/policytypes.go:41-45`), matching the
schema fields `throttle_limit`, `throttle_window`, `throttle_action_*`
(`core/system/policies/model/operation_policy.schema.json`). Every caller
shares one window per operation.

Also note the semantics: a throttle never rejects. Over the limit it fires
`Action.Message` fire-and-forget via `dispatchAction` and then passes the
request through. "Per-actor throttling" only becomes meaningful once the key
includes the actor; whether it should also return 429 is a separate decision.

### Finding 4 — API keys already declare per-key quotas, and nothing uses them

`api_key.schema.json` defines `limits: { rph?: integer, rpm?: integer }`
(`core/system/apikeys/model/api_key.schema.model.go:32-35`). `CreateKey`
persists `req.Limits` (`core/system/apikeys/model/system_api_key_utils.go:70`),
but:

- no runtime code reads `Limits` (grep: only schema/model/create),
- there is no validation on create/update (negative or absurd values pass),
- the client `APIKey` type (`client/packages/core/system/apikeys/types.ts`)
  does not expose `limits`, so callers cannot see or set it through the SDK.

The same schema also defines an unused `ip: { whitelist: [] }` config — stored
but never enforced. Worth deciding in the same pass whether these fields are
intended features or should be removed.

### Finding 5 — local mode has no limits at all

The `ratelimit` and `throttle` chain links are only added in remote mode
(`core/system/module.go:566-606`). Desktop/local runs therefore skip both
entirely. Probably intended, but it should be documented if per-actor limits
are advertised.

## Open questions (need decisions before implementation)

1. **Actor scope and precedence.** Per API key ID, per owning user, per
   tenant, or layered? If layered, which wins: operation policy vs per-key
   `limits.rph/rpm`? They are different axes (operation-wide actor ceiling vs
   key-wide across all operations).
2. **API key identity plumbing.** Reuse `token_id` as "the API key ID when
   authenticated by key", or add a distinct `api_key_id` claim/property?
   Reusing `token_id` is smaller but overloads a field that currently means
   session id on session/elevation paths. Recommendation: add `api_key_id`
   and keep `token_id` for sessions.
3. **Where per-key limits are enforced.** The dispatcher lookup is
   operation-keyed only. Enforcing `limits.rph/rpm` needs either a second
   lookup keyed by the authenticated key id (hits persistence per request) or
   carrying the limits on the identity/claims produced by
   `ValidateKey`/`claimsToIdentity`. Recommendation: carry them on the
   identity (already loaded once during auth) and enforce in
   `RateLimitDispatcher`.
4. **Throttle dimension.** Add `identity`/`dimension` to `ThrottlePolicy` +
   schema + generated model + migration + client types, or document throttle
   as global-only and rely on rate limits for per-actor ceilings?
5. **Throttle behavior.** Keep the current pass-through + action, or add a
   blocking mode (429) so an over-limit actor is actually slowed?
6. **Anonymous fallback.** With `identity: user`, anonymous requests all share
   `rate:global:<op>` today. Should an empty dimension fall back to source IP
   instead, so unauthenticated traffic cannot exhaust one global bucket?

## Risks if left as-is

- `identity: apikey` provides no isolation and creates a cross-tenant DoS
  lever: one key's traffic exhausts the shared bucket for every other key.
- Throttle actions (alerts, notifications, webhook-ish messages) fire for
  everyone when one actor bursts.
- Operators can set `limits.rph/rpm` and reasonably believe they are enforced;
  they are silently ignored.

## Proposed tasks

- [ ] **Confirm the `apikey` gap with a regression test.** Build claims exactly
  as `ValidateKey` does and assert `buildRateLimitKey("apikey", msg)` does not
  return `rate:global:<op>`.
  - **Files:** `core/runtime/rate-limit_test.go`.
- [ ] **Carry a stable API key id on the identity.** Set `api_key_id` (or
  `TokenID`) in `ValidateKey`, extend `abstract.Claims`, mirror it through
  `ContextWithClaims`, `claimsToIdentity`, `extractClaims`,
  `middleware.authenticated`, and `APIKeyClaimsView`; update
  `buildRateLimitKey` to use it for `apikey`. Keep the elevated path keyed by
  key id, not session id.
  - **Files:** `core/system/apikeys/model/system_api_key_utils.go`,
    `core/abstract/claims.go`, `core/runtime/context/identity.go`,
    `core/runtime/rate-limit.go`, `core/interface/http/identity_provider.go`,
    `core/interface/http/middleware.go`, `core/system/auth/service.go`,
    `core/system/apikeys/model/data_transfer_objects.go`.
- [ ] **Validate `rate_identity`.** Accept only the five documented values on
  create/update; return `common.SystemError` (e.g. `INVALID_RATE_IDENTITY`)
  instead of silently falling back to global. Type the client field as a union
  and document it.
  - **Files:** `core/system/policies/service.go`,
    `client/packages/core/system/policies/types.ts`, `docs/api/policies.md`.
- [ ] **Decide and implement throttle dimension** (or explicitly document
  global-only). If implemented: schema + generated model + migration + client
  type + key construction + tests.
  - **Files:** `core/runtime/throttle.go`, `core/runtime/policytypes.go`,
    `core/system/policies/model/operation_policy.schema.json`,
    `core/system/policies/{service.go,model.go,docprocessor.go}`,
    `client/packages/core/system/policies/types.ts`.
- [ ] **Wire `limits.rph/rpm`.** Validate on create/update (positive, sane
  relationship), carry on the authenticated identity, enforce per key in the
  rate-limit dispatcher, and surface `limits` in the client `APIKey` type.
  - **Files:** `core/system/apikeys/*`, `core/runtime/rate-limit.go`,
    `client/packages/core/system/apikeys/types.ts`.
- [ ] **Decide anonymous fallback** (global vs source IP) and cover it with a
  test.
- [ ] **Document the behavior.** Update `docs/api/policies.md` and any
  rate-limit/throttle guide page; add a note that local/desktop mode installs
  no rate-limit or throttle links.

## Verification when implemented

- `go build ./...`
- `go vet ./core/... ./utils/...`
- `go test ./core/runtime/... ./core/system/policies/... ./core/system/apikeys/... ./core/system/auth/...`
- `client/packages/core`: `tsc --noEmit`, `vitest run system/policies system/apikeys`
- New coverage: per-key isolation (two keys → two buckets), disable/clear
  still works, unknown identity rejected, `limits.rph/rpm` enforced, anonymous
  fallback, throttle key includes the actor (if implemented).

## Relevant devnotes

- `#policy-20261211-001` / `-002` (resolved): `rateLimit: null`,
  `enabled:false`, and `throttle: null` now write explicit disabled configs.
  Any new dimension field must keep that clear/disable behavior working.
- `#arch-20260821-004` (resolved): rate and throttle dispatchers share one
  `RateStore`; keep them sharing it when keys change.
