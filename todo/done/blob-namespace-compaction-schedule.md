# Blob Namespace Compaction Schedule

Blob deletions leave dead chunks in the namespace's segment files; until now
reclaiming them required an operator to call the root-only
`system:blobs:namespace:compact` endpoint per namespace. `#blob-20261029-014`
also notes that the resolved `#storage-leak-blobs-never-compact-ad27adbb` claim
("delete triggers async compaction") does not hold in this tree: `Delete` only
removes index entries.

## What landed

- **Internal job** `system:blobs:namespace:compact:all`
  - `core/system/blobs/service.go`: `BlobsService.CompactAllNamespaces`
    (`@hestia.register`, `rule="public"`, `internal="true"`), regenerated into
    `registrations.go` / `policies.go` with `hestia service generate system blobs`.
  - `core/system/blobs/handler.go`: `NewCompactAllNamespacesHandler` enumerates
    namespaces, reads `Stats`, skips namespaces with no dead bytes/chunks, and
    `Compact`s the rest. Per-namespace failures are logged, counted and
    reported in `failures` without stopping the pass.
  - `core/system/blobs/model/outputs.go`: `CompactAllResultDocument`
    (`namespaces_compacted`, `namespaces_skipped`, `failed`, `blobs_removed`,
    `chunks_removed`, `bytes_freed`, `segments_compacted`, `failures`).
- **Default schedule** in `core/system/schedules/seed.go`:
  `{ message: "system:blobs:namespace:compact:all", cron: "0 3 * * *" }`,
  protected system-owned, dispatched as SYSTEM through the normal middleware
  chain. `0 3 * * *` is standard 5-field cron in the server's local timezone.
  Seeding is idempotent, so existing installs pick it up on the next boot.
- **Tests**
  - `core/system/blobs/compact_all_test.go`: dirty namespace is compacted and
    reports freed bytes, clean namespace is skipped, empty store is a no-op.
  - `core/system/schedules/seed_test.go`: three protected seeds, including the
    03:00 compaction cron.

## Notes / follow-ups

- Deletion still does not compact immediately; space is reclaimed by the
  nightly pass (or an on-demand `namespace:compact`).
- Compaction is skipped when `stats.dead_bytes == 0 && stats.dead_chunks == 0`,
  so a quiet store costs one stats read per namespace.
- If immediate reclamation is wanted later, consider async compaction after
  delete or a dead-byte threshold trigger, rather than shortening the cron.
