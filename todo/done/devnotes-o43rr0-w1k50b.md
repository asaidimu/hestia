# Devnotes o43rr0 + w1k50b — done

- **Context:** Two in-source devnotes landed on `main` in `f7099cab`:
  - `#o43rr0` (`client/packages/core/container.ts`): creating a `HestiaClient`
    leaked open handles, so a Node process never exited after its main routine.
    Candidates noted in the issue: notification streams, keep-alive
    connections, heartbeats.
  - `#w1k50b` (`core/system/notifications/model/notifications.schema.model.go`):
    the notifications schema duplicated `created_at`, already carried by
    document metadata (`_metadata_.created`).
- **Completed:** 2026-11-28 on `main`.

## o43rr0 — client shutdown

- [*] Traced every long-lived resource: the refed, recursively scheduled
  auto-heartbeat timer (started when an identity is restored or set),
  `BroadcastChannel`, SSE fetch streams, and `ReactiveDataStore` persistence
  (file watcher). Confirmed by reproduction: bare construction exits cleanly
  today only because `unref()` is called on the channel; an identity or an open
  SSE stream keeps the process alive.
- [*] Added idempotent `HestiaClient.close()`: unsubscribes the identity
  watcher, stops the heartbeat, closes the auth channel, calls
  `transport.close?.()` and awaits `store.dispose()`. All repeated calls share
  one promise.
- [*] Added optional `close?()` to the `Transport` interface so custom
  transports remain source-compatible.
- [*] `HttpTransport` now tracks every `openStream()` with an internal
  `AbortController` (composed with the caller's signal via `AbortSignal.any`)
  and aborts them in `close()`.
- [*] `WailsTransport` records registered `EventsOn` names and unbinds them via
  `EventsOff` in `close()`, then delegates to its internal HTTP transport.
- [*] `MockHestia.destroy()` now closes the client before closing the server.
- [*] Added `client/packages/core/tests/shutdown.test.ts` (3 tests) covering
  handle release, idempotency and stream aborts. Full client suite: 306 passed.

## w1k50b — duplicate created_at

- [*] Removed the `created_at` field and its `idx_user_created` index from
  `notifications.schema.json`; regenerated with `anansi migrate generate` and
  `anansi codegen golang` (v1.0.0 → v2.0.0 major migration).
- [*] Implemented the generated migration transformer to `Unset("created_at")`
  on existing documents; creation time remains in `_metadata_.created`.
- [*] Updated both write paths (typed service and raw in-app channel), the
  stream/list output views, the TS `Notification` type and the mock handler to
  stop writing/declaring `created_at`.
- [*] Changed `SystemNotificationss.List` to order by UUIDv7 `_id_` (equivalent
  to creation order, uses the primary index) and documented why.
- [*] Added newest-first ordering and `_metadata_.created` assertions to
  `core/system/notifications/leak_harness_test.go` (kept in that test because
  generated model collections are process-wide singletons, so a second
  `Init...` in a new test would bind/close the wrong persistence).
- [*] Relevant Go packages and the full client suite pass.

## Devnotes close-out

- [*] Both notes resolved in source and `.devnotes/index.json` re-synced.
  `w1k50b` was re-homed into `system_notifications_utils.go` because its
  original location was a generated model file.
- [*] Note: `devnotes note resolve` injects `//`-prefixed directives even into
  `/* */` blocks in `.ts` files, which breaks parsing; the closing text was
  added manually with the matching `*` marker for `#o43rr0`.
