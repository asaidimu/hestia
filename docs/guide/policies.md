# Policies, Rate Limits, and Throttles

Policies are per-operation rules that control **who may call an operation** (IAM rule) and **how often** (rate limit / throttle). Manage them with the [Policies API](/api/policies).

## Policy shape

A policy binds to an operation name (exact or wildcard like `system:auth:*`):

- `rule` — IAM rule expression evaluated by go-iam.
- `enabled` — disables the whole policy when `false`.
- `rateLimit` — hard request ceiling (rejects with `429`).
- `throttle` — soft ceiling (fires an action; does **not** reject the request).

## Rate limits

```json
{
  "rateLimit": {
    "enabled": true,
    "identity": "ip",
    "capacity": 5,
    "refill": 5,
    "period": 60
  }
}
```

- `enabled` — toggle without deleting the limit.
- `identity` — how requests are bucketed. One of `user`, `ip`, `apikey`, `tenant`, `global`.
  - `user` — authenticated user id.
  - `ip` — source IP.
  - `apikey` — **API key id** (`api_key_id` claim). This is distinct from `token_id` (session id) so limits stay stable across sessions.
  - `tenant` — tenant id.
  - `global` — one shared bucket for the operation (use sparingly).
  - Unknown values are rejected with `INVALID_RATE_IDENTITY`. An empty/missing identity normalizes to `global`.
- `capacity` / `refill` / `period` — token-bucket parameters (`period` in seconds).

**Fallback for anonymous/unresolvable dimensions.** When the selected dimension cannot be resolved (e.g. `user` on an unauthenticated request, or `apikey` on a non-API-key call), the bucket falls back to the source IP. If there is no source IP, it falls back to `global`. An explicit `identity: "global"` never falls back to IP.

**Per-key quotas (API keys).** An API key may carry `limits.rpm` / `limits.rph` (requests per minute / per hour). These are enforced by the rate-limit dispatcher as fixed windows (60s / 3600s) **independently** of the operation policy: both the operation policy and the key quota are ceilings, and either can deny. A key with no quota fields is limited only by operation policy. Quotas are carried on the authenticated identity (loaded at auth time) so enforcement does not read the database per request.

`system_api_key.ip.whitelist` is **stored but not enforced** by the runtime today; treat it as metadata until enforcement is added.

## Throttles

```json
{
  "throttle": {
    "limit": 10,
    "window": 300,
    "identity": "ip",
    "action": {
      "message": "system:users:user:disable",
      "input": { "arguments.id": "{{ .claims.user_id }}" }
    }
  }
}
```

- `limit` / `window` — count events within `window` seconds; when the count exceeds `limit`, the action fires.
- `identity` — same values/fallback as rate limits. An empty identity normalizes to `global` on write; legacy rows with an empty throttle identity are backfilled to `ip` on seed so existing deployments do not share a cross-actor bucket.
- `action` — a fire-and-forget message dispatch. Input values are Go templates rendered against the triggering message (`.claims.*`, `.arguments.*`, `.payload.*`, `.context.*`).
- Throttles are **reactive**: they fire the action but do not reject the triggering request.

## Seeded protections

`SeedPolicies()` installs idempotent defaults (only when a policy does not already exist):

- `system:users:user:create` — `rateLimit` `ip`, 3/60s.
- `system:auth:session:create` — `rateLimit` `ip`, 5/60s; `throttle` `ip`, 10/300s firing `system:users:user:disable` for `{{ .claims.user_id }}`.
- `system:auth:password:reset` — `rateLimit` `ip`, 3/60s.

These are IP-scoped so one source cannot consume a system-wide budget. The session-create throttle's disable action resolves the user from claims; anonymous/unresolvable identities yield an empty user id, so the action is inert for anonymous traffic while the IP bucket still limits it.

## Modes

`ratelimit` and `throttle` dispatchers are installed in **`server`** mode. `local` / `desktop` modes omit them (single-user / trusted runtime). Per-key quotas are part of the rate-limit dispatcher and therefore also apply only where that dispatcher is installed.
