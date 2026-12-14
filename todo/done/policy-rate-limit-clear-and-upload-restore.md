# Policy rate-limit clearing + upload restore

Two medium devnotes picked from the open backlog. **Status: complete
(2026-12-14).** Both are implemented, tested, and resolved in source.

- `#policy-20261211-001` — rate limits cannot be disabled or removed.
- `#blob-20261029-017` — `UploadQueue.restore()` is a stub that always returns
  an empty array.

## `#policy-20261211-001` — rate limits cannot be disabled or removed

- [*] Make `enabled: false` and `rateLimit: null` explicit disable signals.
  - **Context:** `parseRateLimit` returns `nil` for absent, malformed, *and*
    disabled payloads. `UpdatePolicy` then writes only non-nil configs, so a
    stored rate limit can never be cleared or switched off. The client type
    already advertises `rateLimit?: RateLimitConfig | null`, so `null` should
    mean "remove".
  - **Fix:** `parseRateLimit` reports whether the `rateLimit` key was present
    and returns a disabled `RateLimitPolicy{Enabled:false}` for `null` or
    `enabled:false`. An object without `enabled` is treated as enabled so a
    partial edit does not silently disable it. `UpdatePolicy` writes the
    disabled struct, which zeroes the stored rate columns and clears the live
    cache via the normal model update. Do the same for `throttle: null` so the
    client's matching nullable type is honest.
  - **Files:** `core/system/policies/service.go`,
    `core/system/policies/model.go` (verification only —
    `policyFields`/`policyFromGenerated` already treat `Enabled=false`/limit 0
    as absent).
  - **Tests:** parser unit tests (absent / null / `enabled:false` / partial
    edit) and a model round-trip that disables, reads back nil, then re-enables.

## `#blob-20261029-017` — upload restore stub

- [*] Make the synchronous `restore()` real or throw, and share wiring.
  - **Context:** `restore()` calls `persistence.load()` and discards the result.
    Only `restoreAsync()` works. Restored jobs are registered in `jobs` without
    the `onStatusChange` hook that `enqueue()` installs, so resuming them
    bypasses the queue's concurrency accounting. Snapshots with no `File` and
    no provider result are skipped without any signal.
  - **Fix:** extract the creation/wiring path. `restore()` supports synchronous
    persistence (`load()` returning an array) and throws a clear message
    pointing at `restoreAsync()` when the adapter returns a Promise. Both paths
    install the same status hook and register the job as paused. Add an
    `onUnrestorable` queue option so a skipped snapshot is reported (it stays
    in persistence so a later provider can recover it).
  - **Files:** `client/packages/core/system/blobs/store.ts`,
    `client/packages/core/system/blobs/types.ts`,
    `client/packages/core/system/blobs/blobs.test.ts`.
  - **Tests:** sync restore returns paused jobs; async adapter makes `restore()`
    throw; `onUnrestorable` fires for a snapshot without a file.

## Verification

- [*] `go build ./...`, `go vet ./core/... ./utils/...`,
  `go test ./core/system/policies/...`.
- [*] `client/packages/core` `tsc --noEmit` + `vitest run system/blobs`.
- [*] Mark both notes `@status resolved` with resolution bodies, refresh
  `.devnotes/index.json`, move this file to `todo/done/`, update
  `todo/index.md`, commit.

## Outcome

- `#policy-20261211-001` and `#policy-20261211-002` are resolved: `rateLimit:
  null`/`enabled:false` and `throttle: null` now write an explicit disabled
  config, and a partial edit without `enabled` stays enabled. Verified with
  `TestParseRateLimit`, `TestParseRateLimitValues`, `TestParseThrottle`,
  `TestUpdatePolicyCanDisableRateLimit`, and
  `TestUpdatePolicyCanNeutraliseThrottle`.
- `#blob-20261029-017` is resolved: `restore()` returns paused jobs for
  synchronous persistence, throws a clear error for Promise adapters, and both
  restore paths share `wire()`/`adopt()`, resume/retry route through the
  concurrency queue, and `onUnrestorable` reports skipped snapshots. Verified
  by the new restore tests, including "queues restored jobs through the
  concurrency cap".
- Verification: `go build ./...`, `go vet ./core/... ./utils/...`,
  `go test ./core/... ./utils/...`, client `tsc --noEmit`, and
  `vitest run system/blobs` (66 passed, 1 skipped) all green.
