# Critical & High Devnotes Fixes

Fix batch selected from the open devnotes backlog (`devnotes report`) on
2026-12-13: one critical and five high-priority notes. Each fix is landed with
regression coverage; notes are marked resolved in source via `devnotes note
resolve`.

## Scope

| Note | Priority | Area |
|---|---|---|
| `#perf-20260821-004` | critical | `BuildInputDocument` JSON round-trip |
| `#blob-20261029-002` / `#blob-20261029-016` | high | resumable upload overwrite / data loss |
| `#blob-20261029-001` | high | resumable session namespace + principal binding |
| `#validatesession-must-reject-miss-c4110758` | high | `ValidateSession` must fail closed |
| `#policy-20261211-003` | P1 | partial rule update wipes composite trees |

Deliberately out of scope: the remaining medium/low open notes (e.g.
`#blob-20261029-017` `restore()` stub, `#blob-20261029-006` atomic
put-if-absent, `#review2-20260821-004` malformed note header).

## Tasks

- [*] **`#perf-20260821-004` — drop the JSON round-trip in `BuildInputDocument`**
  - **Context:** The old builder marshalled context/arguments/modifiers into a
    hand-concatenated JSON object and parsed it back through the document pool.
    Bytes payloads were base64-encoded by `json.Marshal`, then decoded again.
  - **Fix:** `core/interface/http/doc.go` now allocates with `pool.New()`,
    writes context/arguments/modifiers through `doc.Set` (typed coercion),
    stores byte payloads with `doc.Set("payload", req.Body)`, and decodes JSON
    payloads in place with `cjson.DecodeJSONField`. `doc.Hash()` refreshes the
    checksum after population. `applyEnvelope` holds the constant sections.
  - **Regression guard:** the old JSON decode enforced required fields during
    decode; `validateRequiredFields` now restores that using a cached
    `definition.ContainerValidator` (strict, then only `REQUIRED_FIELD_MISSING`
    is surfaced) so `BuildInputDocument` still rejects missing required input
    before the normal loose validation runs.
  - **Tests:** `go test ./core/interface/http/` (incl. `register_test.go`,
    `streaming_test.go`, `utils/wails` buildDoc parity tests).

- [*] **`#blob-20261029-002` — persist overwrite at begin; never abort on conflict**
  - **Context:** `overwrite` was a per-call modifier at both begin and complete,
    and the session did not remember it. `complete` without the modifier (or a
    key that appeared in the meantime) aborted a fully uploaded session.
  - **Fix:** `core/system/blobs/staging.go` records the begin-time overwrite in
    the session binding and complete now ignores the complete-time modifier.
    An `ALREADY_EXISTS` at complete leaves the session, bytes and binding
    intact so the caller can retry or rename.

- [*] **`#blob-20261029-001` — bind sessions to namespace and principal**
  - **Context:** Policy was resolved from `arguments.ns`, but chunk, progress,
    abort and complete acted on the session id alone, so a caller authorised in
    namespace A could drive a session begun in namespace B.
  - **Fix:** new sidecar store `core/system/blobs/store/bindings.go`
    (`StageBindings`, JSON under `<dataDir>/stage-bindings`, 24h opportunistic
    prune, staging-id validation). Begin writes
    `{namespace, key, principal, overwrite}`; every staging handler resolves
    the binding first and answers `NOT_FOUND` on namespace or principal
    mismatch. Complete cross-checks `cu.NamespaceID`/`cu.Key` against the
    binding. Bindings are deleted on complete/abort and when the staging
    session is already gone.
  - **Tests:** `core/system/blobs/staging_bindings_test.go` covers
    overwrite-at-begin, conflict-keeps-session, cross-namespace rejection and
    other-principal rejection.
  - **Follow-up:** the binding store is a Hestia-owned sidecar because
    go-blobs v1.3.6 exposes session metadata only at complete
    (`CompletedUpload.Custom`). If go-blobs gains a session-meta accessor, the
    sidecar can collapse into `BeginOptions.Custom`.

- [*] **`#blob-20261029-016` — persist upload options in snapshots**
  - **Context:** `UploadJobSnapshot` persisted no options; `restoreAsync`
    rebuilt jobs with `{overwrite: false, contentType: snap.type}`.
  - **Fix:** `client/packages/core/system/blobs/types.ts` adds
    `UploadOptionsSnapshot` (serialisable subset: contentType, overwrite,
    threshold, concurrency, retries, forceStaged) and an optional `options`
    field on the snapshot. `store.ts` captures it in `snapshot()` and
    `restoreAsync(fileProvider?, optionOverrides?)` restores it, with overrides
    applied per job. Older snapshots keep `contentType: snap.type` and
    `overwrite: false`.
  - **Tests:** `client/packages/core` vitest `system/blobs/blobs.test.ts`
    ("restores serialised upload options for a renewed session").

- [*] **`#validatesession-must-reject-miss-c4110758` — SessionStore is authoritative**
  - **Context:** A signed token validated even when the configured store had no
    record, so after a desktop restart with the in-memory store previously
    issued tokens stayed valid until expiry.
  - **Fix:** `core/system/auth/credential_provider.go` `ValidateSession` fails
    closed on store lookup errors and on missing records (`TOKEN_REVOKED`,
    "session is no longer active"), and only touches/accepted active records.
    `RefreshSession` now checks the store before rotating (stale/revoked
    sessions cannot be refreshed) and returns an error if the rotated record
    cannot be persisted.
  - **Tests:** `core/system/auth/session_tracking_test.go`
    (`TestValidateSession_RejectsMissingStoreRecord`,
    `TestRefreshSession_RejectsRevokedStoreRecord`).

- [*] **`#policy-20261211-003` — rule update preserves absent fields**
  - **Context:** `UpdateRule` rewrote every column, so updating only
    ruleType/expression/description cleared a stored composite rule tree.
  - **Fix:** `core/system/policies/model.go` introduces `PolicyRulePatch`
    (nil = leave unchanged, `ClearRules` for explicit removal) and
    `core/system/policies/service.go` builds the patch from the payload keys
    actually present. Invalid `rules` payloads now return `INVALID_RULES`
    instead of being silently dropped.
  - **Tests:** `core/system/policies/policies_test.go`
    (`TestUpdateRulePreservesAbsentFields`).

- [*] **Wrap-up**
  - `gofmt`, `go build ./...`, targeted `go test` per package.
  - `devnotes note resolve` for each note above, then `devnotes index update`.

## Verification

```sh
go build ./...
go test ./core/interface/http/ ./core/system/auth/ ./core/system/policies/ ./core/system/blobs/... ./utils/wails/
cd client/packages/core && ./node_modules/.bin/tsc --noEmit -p tsconfig.json
cd client/packages/core && ./node_modules/.bin/vitest --run system/blobs
```
