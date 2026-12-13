# High-Priority Perf & Multi-Tab Auth Fixes

Fix batch selected from the open devnotes backlog on 2026-12-13: the four
remaining `high`-priority notes (`#perf-20261129-001`/`-002`/`-003`, `#worb9o`).
Each fix is landed with regression coverage and the notes are marked resolved
in source.

## Scope

| Note | Priority | Area |
|---|---|---|
| `#perf-20261129-001` | high | input validation copies the whole document into a map |
| `#perf-20261129-002` | high | result documents sanitized and cloned twice |
| `#perf-20261129-003` | high | HTTP serialization re-sanitizes an already-sanitized result |
| `#worb9o` | high | two browser tabs deauthenticate each other |

Every open note that lacked a priority was also triaged in the same pass so the
backlog sorts correctly (medium: `#41htq3`, `#mdzmre`, `#xsq85p`, `#74bt56`,
`#bwndvc`, `#83l69u`, `#b3muvk`; low: `#l2z9mr`, `#qhx9r0`,
`#perf-20261129-004`, `#err-20261103-7`, `#policy-20261211-004`).

## Tasks

- [*] **`#perf-20261129-001` — validate container-backed inputs without `ToMap()`**
  - **Context:** `ValidateInputDocument` raised every request document into a
    map just to call `ValidateLoose`, deep-copying all parsed fields.
  - **Fix:** `core/runtime/dispatch/input.go` adds a cached
    `definition.ContainerValidator` (`containerValidatorCache`) and a
    `containerBackedDocument` interface assertion for
    `*document.Document.AsContainer()`. Container-backed documents validate
    directly with `ContainerValidator.ValidateLoose`; only non-container
    documents still materialize `ToMap()`. The fail-closed
    `VALIDATOR_INIT_FAILED` behaviour moved into `validatorInitIssues`.
  - **Tests:** `core/runtime/dispatch/input_validation_test.go`
    (`TestValidateInputDocumentContainerLaneMatchesMapLane`) asserts the
    container lane and the map lane accept/reject the same payloads and agree
    with `definition.DocumentValidator`.

- [*] **`#perf-20261129-002` — sanitize exactly once and return superseded originals**
  - **Context:** `sanitizeResult` replaced each result document with a
    `Sanitize()` clone but never released the original; the HTTP serializer then
    cloned it again because `Result.Release()` only knew about the first clone.
  - **Fix:** `core/runtime/sanitization-dispatcher.go` centralizes the logic in
    `sanitizeDocument`/`sanitizeDocuments`. The superseded original is released
    as soon as the sanitized clone replaces it (guarding `sd != d`), and
    documents that fail sanitization are dropped *and* released so the slice
    path no longer leaks pooled containers.
  - **Tests:** `core/runtime/sanitization_result_test.go`
    (`TestSanitizationDispatcherReleasesSupersededOriginals`) asserts the
    original's `AsContainer()` is nil after dispatch.

- [*] **`#perf-20261129-003` — transfer response document ownership to the transport**
  - **Context:** `serializeOutputField` called `Sanitize()` on documents the
    dispatcher had already sanitized, leaking both the second clone and the
    dispatcher's clone.
  - **Fix:** `core/abstract/transport.go` adds `Response.Release func()`.
    `core/interface/http/register.go` reuses the already-sanitized documents,
    nils the matching `Result` fields, and hands ownership to the response
    (`Release: doc.Release` / `releaseDocuments`). `serializeOutputField` no
    longer clones. `drainChannelResponse` (non-streaming document channel) was
    fixed the same way. `writeSuccess`/`writeError` in
    `core/interface/http/transport_fasthttp.go` `defer resp.Release()` so the
    pooled documents outlive the handler's own `defer result.Release()` and are
    still returned on early returns and error paths.
  - **Tests:** `core/interface/http/register_test.go`
    (`TestSerializeResponse_TransfersDocumentOwnership`,
    `TestSerializeResponse_TransfersPageOwnership`).

- [*] **Wails transport — same ownership fix (`utils/wails/dispatch.go`)**
  - **Context:** the Wails adapter re-sanitized result documents for
    `buildResponse`/`writeResult`, and `Dispatch`/`writeResult`/`authenticate`
    never released the dispatcher's documents.
  - **Fix:** new `marshalDocumentJSON`/`marshalDocumentsJSON` serialize the
    already-sanitized documents to `json.RawMessage` (Wails v3 serializes
    binding results with `encoding/json`), then `defer result.Release()` returns
    them to the pool before the transport writes. `Login` releases the result
    and reads the sanitized document directly instead of cloning it.

- [*] **`#worb9o` — two tabs no longer sign each other out**
  - **Context:** every tab shares the same HttpOnly session cookie. A sliding
    heartbeat refresh (15 min) rotates the session ID and revokes the previous
    one, so a request already in flight in the other tab (or a concurrent
    request of the same tab) failed with `TOKEN_REVOKED`; its 401 cleared the
    shared cookie and the client's `onUnauthorized` erased the persisted
    identity. The `identity` store watch then broadcast the logout to every tab.
  - **Server fix:** `core/system/auth/credential_provider.go` serializes
    rotations (`rotationMu`), keeps the successor of each rotated-out ID for
    `sessionRotationGrace` (2 min), and:
    - `RefreshSession` returns the existing successor instead of rotating twice
      when a concurrent refresh races the first one (idempotent), and
    - `ValidateSession` resolves a rotated-out predecessor to its live
      successor inside the grace window, re-checking blocklist and session store
      so a later logout still wins.
    `core/interface/http/middleware.go` no longer sets the cookie-clearing
    action for `TOKEN_REVOKED` (`isRevokedSession`), because the cookie belongs
    to every tab and another tab may already hold the rotated value.
  - **Client fix:** `client/packages/core/container.ts` routes the transport's
    `onUnauthorized` through `handleUnauthorized`, which asks the server
    (`auth.session()`, dispatched with `notifyAuthStateChange: false`) before
    clearing identity. Only a 401 from that check wipes state; transient errors
    keep the last known identity. Concurrent 401s share one in-flight recheck.
  - **Tests:** `core/system/auth/session_rotation_grace_test.go`
    (predecessor accepted during grace, concurrent refresh idempotent,
    predecessor dies after successor revoke), `core/interface/http/
    internal_hardening_test.go`
    (`TestAuthMiddleware_RevokedSessionDoesNotClearCookie`,
    `TestAuthMiddleware_InvalidTokenClearsCookie`), and
    `client/packages/core/tests/cross-tab-auth.test.ts` (401 with live session
    keeps identity, 401 with dead session clears it, burst dedupes to one
    check).

## Verification

```sh
go build ./...
go vet ./...
go test ./...
go test -run TestFirstRunSuppressesKeyWhenBootstrapped ./core/internal/boot/

cd client/packages/core
./node_modules/.bin/tsc --noEmit
./node_modules/.bin/vitest run tests/cross-tab-auth.test.ts tests/wails-transport.test.ts system/auth
```

All green on 2026-12-13. `devnotes index update` re-synced the four notes to
`status: resolved`; `devnotes check` reports 0 errors.
