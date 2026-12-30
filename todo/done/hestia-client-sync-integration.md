# Hestia TypeScript client offline-first sync integration

Status: done (with documented follow-ups)

## Context

`hestia-sync-proto.zip` prototypes an offline-first sync layer (local outbox,
watermark pull, conflict strategies) over go-anansi document envelopes. The
prototype used `@asaidimu/utils-persistence`, which is snapshot-oriented. The
requirement was to integrate the layer into the TypeScript client using
`@asaidimu/utils-database` instead, because its granular per-record stores are
Anansi-compatible and suited to outbox/cursor updates.

## What landed

- New module `client/packages/core/sync/`:
  - `types.ts` — `SyncDocument`, outbox/cursor/status types, local/remote interfaces.
  - `local-store.ts` — `DatabaseSyncLocalStore`: per-record docs, outbox, cursors,
    tombstones in four utils-database collections; no persistence snapshots.
  - `engine.ts` — local-first create/update/delete, outbox push, watermark pull,
    conflict strategies, server-ID reconciliation, best-effort OCC read-compare.
  - `hestia-remote.ts` — `HestiaCollectionRemote` over real
    `system:collections:document:*` messages, with go-anansi QDSL pull filters.
  - `sync.test.ts` — E2E coverage against the Go test server (push, ID
    reconciliation, update, pull hydration).
- Exported from `@asaidimu/hestia` via `client/packages/core/index.ts`.
- `@asaidimu/utils-database` added as a core dependency; unused
  `@asaidimu/utils-persistence` peer dependency removed; lockfile refreshed.
- README section documenting usage and caveats.

## Verification

- `bunx tsc -p client/packages/core/tsconfig.json --noEmit` — clean.
- `cd client && bunx vitest --run --fileParallelism=false packages/core/core/sync/sync.test.ts` — 3/3 passing.
- `make test-client` — 27 failures are pre-existing (confirmed identical failure count on a clean HEAD worktree); the 3 new sync tests pass.

## Follow-ups

- [ ] Add server-side `expectedVersion` enforcement for generic
      `system:collections:document:update|delete` so conflicts are authoritative
      instead of best-effort.
- [ ] Propagate remote deletes via pull; the watermark query is upsert-only today.
- [ ] Add a convenience factory on `HestiaClient` that composes DB + remote + engine
      if callers want a one-line setup API.
