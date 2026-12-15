# Per-actor rate limits and throttles

**Status:** done (2026-12-15). The original investigation gaps are fixed and
covered by tests. For an ERP these were treated as critical: per-key quotas are
advertised and now enforced, and `identity: apikey` buckets per key id (not one
shared global bucket).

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
| `apikey` | `GetAPIKeyID(ctx)` (`api_key_id`) | `rate:apikey:<op>:<api_key_id>` |
| `tenant` | `msg.TenantID()` | `rate:tenant:<op>:<tenant_id>` |
| `global` / explicit global | none | `rate:global:<op>` |

If the chosen dimension is unresolvable (e.g. anonymous `user`, non-key
`apikey`) the key falls back to the source IP (`rate:ip:<op>:<ip>`), then to
`rate:global:<op>` only when the IP is empty. An explicit `identity: "global"`
never falls back to IP.

Identity/claims are attached by the HTTP middleware before dispatch
(`core/interface/http/middleware.go` → `runtimecontext.ContextWithClaims`,
which calls `iam.WithIdentity`), so `user` and `tenant` dimensions work at
rate-limit time. Dispatcher order is `secure → ratelimit → throttle → tenant →
blob → audit` (`core/system/module.go`).

`rateLimitLookup` reads `LivePolicies.Get(":" + op)`, so policies are keyed per
operation only — per-key quotas are a separate, independent ceiling carried on
the identity.

### Finding 1 — `identity: apikey` is effectively broken (fixed)

`SystemAPIKeys.ValidateKey` now sets `APIKeyID` (the key record id) and carries
per-key quotas (`APIKeyRPM`/`APIKeyRPH`) on the claims. The id is distinct from
`TokenID` (session id). `buildRateLimitKey("apikey", ...)` uses `api_key_id`, so
keys isolate into separate buckets. (Regression tests: `TestBuildKeyAPIKey`,
`TestBuildKeyAPIKeyDoesNotUseTokenID`, `TestRateLimitTwoAPIKeysAreIsolated`.)

### Finding 2 — `identity` values are never validated (fixed)

`parseRateLimit`/`parseThrottle` accept only `user|ip|apikey|tenant|global`;
empty normalizes to `global`; anything else returns `INVALID_RATE_IDENTITY` /
`INVALID_THROTTLE_IDENTITY`. Client types use a `RateIdentity` union.

### Finding 3 — throttles have no actor dimension at all (fixed)

`ThrottlePolicy` carries `identity`; the key is
`throttle:<identity>:<op>:<dimension>` (same fallback as rate limits). Throttles
remain reactive pass-through (fire action, do not reject). The seeded
`session:create` throttle is `ip` scoped; legacy rows with an empty throttle
identity are backfilled to `ip` on seed.

### Finding 4 — API keys already declare per-key quotas, and nothing uses them (fixed)

`limits.rpm`/`rph` are validated on create/update (`ValidateLimits`, non-negative)
and enforced by `RateLimitDispatcher` as fixed windows (60s/3600s) via
`Increment`, independently of the operation policy. Quotas travel on the
identity (`api_key_rpm`/`api_key_rph`) loaded at auth time (no per-request DB
read). Client `APIKey`/create/update types expose `limits` (and `ip`).

`ip.whitelist` remains **stored but not enforced** (documented) — not changed in
this batch.

### Finding 5 — local mode has no limits at all (documented)

`ratelimit` and `throttle` chain links are only added in remote/server mode
(`core/system/module.go`). Desktop/local runs skip both entirely. Documented in
`docs/guide/policies.md`.

## Decisions (2026-12-14)

1. **Actor scope is layered.** Operation policy and per-key quotas are
   independent ceilings; both are enforced and either can deny. A key's
   `rpm`/`rph` apply across all operations, while a policy's rate limit applies
   to one operation across all actors.
2. **API key identity is a distinct `api_key_id` claim/property**, not an
   overload of `token_id`. `token_id` keeps meaning session id. The per-key
   `rph`/`rpm` values travel on the identity as `api_key_rph`/`api_key_rpm`
   (loaded once during authentication, so no per-request DB read).
3. **`identity` is validated.** The allowed set is `user`, `ip`, `apikey`,
   `tenant`, `global`; empty defaults to `global`; anything else is rejected
   with a `SystemError` on create/update.
4. **Anonymous/unresolvable dimensions fall back to source IP**, then to
   `global` only if the IP is empty. This stops unauthenticated traffic from
   exhausting one global bucket for an operation.
5. **Throttle gains an `identity` dimension** with the same values/fallback.
   It stays a reactive pass-through (fires the configured action, does not
   reject) — that is existing documented behavior; per-key rejection is the
   rate limiter's job. The seeded `session:create` throttle becomes `ip`
   scoped, and existing rows with an empty throttle identity are backfilled
   without overwriting operator changes.
6. **Per-key quotas use fixed windows** (`rpm` = 60s, `rph` = 3600s) recorded
   with the store's `Increment`, so both can be checked without consuming a
   token from the wrong bucket. Absent/zero means unlimited. Like all current
   limits, they are per node (in-process store).

## Tasks

- [*] **Confirm the `apikey` gap with a regression test.** Build claims exactly
  as `ValidateKey` does and assert `buildRateLimitKey("apikey", msg)` does not
  return `rate:global:<op>`.
  - **Files:** `core/runtime/rate-limit_test.go`.
- [*] **Carry a stable API key id on the identity.** Set `api_key_id` in
  `ValidateKey`, extend `abstract.Claims`, mirror it through
  `ContextWithClaims`, `claimsToIdentity`, `extractClaims`,
  `middleware.authenticated`, and `APIKeyClaimsView`; update
  `buildRateLimitKey` to use it for `apikey`. Keep the elevated path keyed by
  key id, not session id.
  - **Files:** `core/system/apikeys/model/system_api_key_utils.go`,
    `core/abstract/claims.go`, `core/runtime/context/identity.go`,
    `core/runtime/rate-limit.go`, `core/interface/http/identity_provider.go`,
    `core/interface/http/middleware.go`, `core/system/auth/{service.go,model/outputs.go}`.
- [*] **Validate `rate_identity`.** Accept only the five documented values on
  create/update; return `common.SystemError` (`INVALID_RATE_IDENTITY` /
  `INVALID_THROTTLE_IDENTITY`) instead of silently falling back to global. Type
  the client field as a union and document it.
  - **Files:** `core/system/policies/service.go`,
    `core/system/policies/service_internal_test.go`,
    `client/packages/core/system/policies/types.ts`, `docs/guide/policies.md`.
- [*] **Throttle dimension.** Schema + generated model + migration + client type
  + key construction + tests; reactive pass-through preserved.
  - **Files:** `core/runtime/throttle.go`, `core/runtime/policytypes.go`,
    `core/system/policies/model/operation_policy.schema.json` (v1.1.0 +
    `throttle_identity`), migration `01a272ff-b5e4-...`, generated model/outputs,
    `core/system/policies/{model.go,docprocessor.go,views.go,seed.go,service.go}`,
    `core/system/gen_features.go`, `client/packages/core/system/policies/types.ts`,
    `core/runtime/throttle_test.go`, `core/system/policies/policies_test.go`.
- [*] **Wire `limits.rph/rpm`.** Validate on create/update (non-negative), carry
  on the authenticated identity, enforce per key in the rate-limit dispatcher,
  and surface `limits`/`ip` in the client `APIKey` types.
  - **Files:** `core/system/apikeys/model/{limits.go,system_api_key_utils.go}`,
    `core/runtime/rate-limit.go`, `client/packages/core/system/apikeys/types.ts`,
    `core/runtime/rate-limit_test.go`, `core/system/apikeys/model/security_test.go`.
- [*] **Anonymous fallback** (source IP, then global) covered by tests.
- [*] **Document the behavior.** `docs/guide/policies.md` + regenerated
  `docs/api/policies.md`/apikeys; note local/desktop mode installs no
  rate-limit/throttle links; note `ip.whitelist` stored-but-unenforced.

## Verification

- `go build ./...` — ok
- `go vet ./core/... ./utils/...` — ok
- `go test ./core/runtime/... ./core/system/policies/... ./core/system/apikeys/... ./core/system/auth/... ./core/interface/http/... -count=1` — ok
- `go test ./core/internal/boot/ -count=1` and
  `go test -run TestFirstRunSuppressesKeyWhenBootstrapped ./core/internal/boot/ -count=1` — ok (seeding/backfill path)
- `client/packages/core`: `bunx tsc --noEmit` — ok;
  `cd client && bunx vitest --run --fileParallelism=false system/policies system/apikeys` — 19 tests passed

## Relevant devnotes

- `#policy-20261211-001` / `-002` (resolved): `rateLimit: null`,
  `enabled:false`, and `throttle: null` now write explicit disabled configs.
  The new dimension field keeps that clear/disable behavior working.
