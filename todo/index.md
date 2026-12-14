# Todo Index

Working documents for Hestia. Files are grouped by state:

- [`active/`](active/) — workstreams that are partially landed or currently in progress.
- [`pending/`](pending/) — planned or captured work that has not been started (or only has open follow-ups).
- [`done/`](done/) — completed work kept for reference and history.

## Current focus

The Wails v2 → v3 migration is complete; the Go dependency, demo app, CLI config,
generated frontend bindings, and TS transport are now v3-only — see
[`done/wails-v3-upgrade.md`](done/wails-v3-upgrade.md). Desktop apps now start
in explicit `local` run mode (server-only chain links omitted, local identity
injected) — see [`done/desktop-run-mode.md`](done/desktop-run-mode.md).

Blob transfer is complete for the desktop path: local mode uses native file
dialogs and copies picked files into the store, remote downloads stream end to
end, and multi-file uploads report aggregate progress with per-file results.
Remote upload bodies still use the resumable/chunked protocol (deferred) — see
[`done/blob-transfer-local-vs-remote.md`](done/blob-transfer-local-vs-remote.md).
The blob API is now structural (pick → inspect/prepare → polymorphic upload) with
lazy token URLs and a packaged `@asaidimu/hestia/wails` client — see
[`done/blob-source-integration.md`](done/blob-source-integration.md).
Desktop setup is now a single `wails.Setup` call that boots Hestia in local
mode, wires the adapter/API middleware/blob route, and owns start/shutdown —
see [`done/wails-setup-helper.md`](done/wails-setup-helper.md).
Identity handling now exposes four host-declared usage styles (`remote`,
`local_open`, `local_auth`, `local_switch`) so authless players, private
diaries, and shift-based POS terminals do not share one implicit identity, with
`SwitchUser` and session-aware loopback requests — see
[`done/identity-style.md`](done/identity-style.md).

Both devnotes from `f7099cab` are resolved: `HestiaClient.close()` gives Node a
clean shutdown path (`o43rr0`), and the duplicate notification `created_at`
property is gone with a v2.0.0 migration (`w1k50b`) — see
[`done/devnotes-o43rr0-w1k50b.md`](done/devnotes-o43rr0-w1k50b.md).
Range support for blob downloads (206/416 + `Content-Range`,
`Accept-Ranges`) landed in the isolated `blob-range-support` worktree; the
4 MiB slice window was later replaced by streamed ranges to EOF so desktop
media can seek — see [`done/blob-range-support.md`](done/blob-range-support.md)
and [`done/wails-player-runtime-fixes.md`](done/wails-player-runtime-fixes.md).
Local-mode Wails apps now expose Hestia's real HTTP server on a loopback port
for media, blobs and large payloads, and their CORS preflight allows the staging
headers used by resumable chunk uploads (verified with a 35 MB file). The last session
completed the auth/session IAM integration, the blobs `v1.3.5` upgrade, and the
boot/DI review fixes — all in [`done/`](done/). The streaming implementation guide
([`../docs/guide/streaming.md`](../docs/guide/streaming.md)) is written; the
next feature workstream is the persistence-events stream in
[`pending/persistence-events-stream.md`](pending/persistence-events-stream.md).

The nearest in-flight workstream is **HandlerGenerics §2** — see
[`active/HandlerGenerics.md`](active/HandlerGenerics.md). Section 1 (document
standardization) has shipped; section 2 (struct-first output and registration)
is next.

The critical/high devnotes batch from 2026-12-13 is landed and the six notes are
resolved in source: the `BuildInputDocument` JSON round-trip
(`#perf-20260821-004`), resumable-upload namespace/principal binding and
overwrite persistence (`#blob-20261029-001`/`-002`/`-016`), fail-closed
`ValidateSession`/`RefreshSession`
(`#validatesession-must-reject-miss-c4110758`), and partial policy-rule updates
(`#policy-20261211-003`) — see
[`done/critical-high-devnotes-fixes.md`](done/critical-high-devnotes-fixes.md).
Blob space is now reclaimed by a protected nightly compaction job seeded at
03:00 local time — see
[`done/blob-namespace-compaction-schedule.md`](done/blob-namespace-compaction-schedule.md).

The four remaining high-priority notes are resolved as well: container-backed
input validation no longer materializes a map (`#perf-20261129-001`), result
documents are sanitized exactly once with pooled ownership handed to the
transport (`#perf-20261129-002`/`-003`), and two browser tabs no longer
deauthenticate each other on a sliding-refresh rotation (`#worb9o`) — see
[`done/high-priority-perf-fixes.md`](done/high-priority-perf-fixes.md).

The **blob hardening batch** is complete — seven devnotes covering download
response hardening (`#blob-20261029-003`), stable zero-byte rejection (`-005`),
atomic `overwrite=false` (`-006`), the namespace public flag (`-009`),
namespace create/delete robustness (`-010`/`-011`), and the blob error contract
(`-012`). All are resolved in source and documented in
[`../docs/guide/blobs.md`](../docs/guide/blobs.md) — see
[`done/blob-hardening.md`](done/blob-hardening.md).

The follow-up **policy clear + upload restore** pair is also complete:
`rateLimit: null`/`enabled:false` and `throttle: null` now switch limits off,
and `UploadQueue.restore()` rebuilds paused jobs for synchronous persistence
instead of returning `[]` — see
[`done/policy-rate-limit-clear-and-upload-restore.md`](done/policy-rate-limit-clear-and-upload-restore.md).

An investigation into **per-actor rate limits/throttles** is captured in
[`pending/per-actor-rate-limits.md`](pending/per-actor-rate-limits.md). It
records that `identity: apikey` currently collapses to one global bucket
(API-key auth never populates `token_id`), throttles have no actor dimension at
all, and the per-key `limits.rph/rpm` fields are persisted but never enforced.

The **secure workflow runtime** refactor spec was validated against the codebase
and Hermes v1.3.0 on 2026-11-13 and adopted as
[`active/secure-workflow-runtime.md`](active/secure-workflow-runtime.md). The
draft root `refactor-spec.md` was retired; the todo is now authoritative and
contains the corrected API map, the validated compile fixes, and the phased task
list. **Phase 0 landed** (Hermes v1.3.0 pinned, provider rewired, durable action
log wired, `go test -race ./core/...` green); Phase 1 (runtime ownership and
startup recovery) is next.

## Active

| File | Summary |
|---|---|
| [`active/HandlerGenerics.md`](active/HandlerGenerics.md) | Handler framework spec. §1 (document standardization) shipped; §2 (struct-first output + registration) is next. |
| [`active/async_dispatcher_refactor.md`](active/async_dispatcher_refactor.md) | Async-native dispatcher. Epic 1, 1.5, 1.6 landed; Epic 2 (durable lane via `go-events/v2`) remains. |
| [`active/secure-workflow-runtime.md`](active/secure-workflow-runtime.md) | Secure workflow runtime: Hermes v1.3.0 + durable log (Phase 0 done), workflow principals/manifests/approval, runtime snapshots, `hestia.*` nodes, budgets/tiers. |
| [`active/scheduler-system-schedules.md`](active/scheduler-system-schedules.md) | Creator-less protected system schedules now dispatch as SYSTEM; first-boot seeds register immediately. Fix tested; prod deploy pending. |
| [`active/streaming-codegen.md`](active/streaming-codegen.md) | Streaming + codegen coverage. B1–B10, B12, B13 landed; B11 deferred (needs a persistent-connection transport); B14 (client SDK streaming ergonomics) open. |

## Pending

| File | Summary |
|---|---|
| [`pending/blobs_refactor.md`](pending/blobs_refactor.md) | Deduplicate `core/system/blobs/inputs.go` vs `model/inputs.go`; pick `model/` as canonical, update consumers, delete the copy. |
| [`pending/cache-audit.md`](pending/cache-audit.md) | P1: replace unbounded `sync.Map` caches (`docValidators`, `fieldsCache`, `inputPoolCache`, `envelopeSchemas`) with the anansi cache. |
| [`pending/command_hooks.md`](pending/command_hooks.md) | Pre/post command hooks. Captured, open questions unresolved — do not implement until they are settled. |
| [`pending/command_router.md`](pending/command_router.md) | Cobra-like setup/command router so `--version`/`--help` short-circuit boot; no external dependency. |
| [`pending/dev-questions.md`](pending/dev-questions.md) | 101 due-diligence questions for adopting Hestia as a production platform (reference). |
| [`pending/first_run_api_key.md`](pending/first_run_api_key.md) | First-run key printing is implemented; remaining: stop printing after bootstrap and verify end-to-end on `:8070`. |
| [`pending/framework-dir.md`](pending/framework-dir.md) | Framework/consumer directory layout spec (reference for CLI and codegen). |
| [`pending/future-review.md`](pending/future-review.md) | Correctness review checklist: error handling, nil safety, resource cleanup, type assertions, HTTP/dispatch paths. |
| [`pending/general_todo.md`](pending/general_todo.md) | Config precedence done; open: notification broadcast, sync.Map cache replacement, future correctness review. |
| [`pending/hedwig_cleanup.md`](pending/hedwig_cleanup.md) | Remove the deprecated Hedwig flows editor `api.ts` and migrate consumers to the Hestia client. |
| [`pending/hestia-audit-report.md`](pending/hestia-audit-report.md) | Deep-dive audit (4 critical, 6 high, 9 medium, ~8 low findings) — reference and fix backlog. |
| [`pending/login_credential_boundary.md`](pending/login_credential_boundary.md) | Unify the auth/users credential boundary: no raw `SystemUser` (password hash) across it; add a login-response regression test. |
| [`pending/mcp-server.md`](pending/mcp-server.md) | Embedded opt-in MCP server (Streamable HTTP) so agents can observe/diagnose/fix a live instance **and** assist business operations: surface profiles, meta-tools + curated tools, API-key or delegated auth, policy/audit/workflow reuse. Plan only; open questions unanswered. |
| [`pending/notifications_security_check.md`](pending/notifications_security_check.md) | Open questions on notifications: `MarkRead` must filter by recipient as well as notification ID, `TrySend` backpressure may drop events, and stream subscription/ack/list ordering needs verification. |
| [`pending/per-actor-rate-limits.md`](pending/per-actor-rate-limits.md) | Investigate per-actor (API key/user/tenant) rate limits and throttles: `identity: apikey` falls back to a shared global bucket, throttle has no dimension, and per-key `limits.rph/rpm` are unenforced. |
| [`pending/persistence-events-stream.md`](pending/persistence-events-stream.md) | Expose go-anansi persistence events over SSE. Guide written in `docs/guide/streaming.md`; design questions and implementation tasks are open. |
| [`pending/resource-level-security.md`](pending/resource-level-security.md) | Epic A (planned): resource Ref/scope descriptors, durable grants and quotas, `Authorizer.Decide` returning allow/deny + query predicate + quota claims, and persistence/blob decorators rolled out shadow → strict. Prerequisite for workflow-runtime hardening. |
| [`pending/sanitize_type_blindness_followups.md`](pending/sanitize_type_blindness_followups.md) | Surface document sanitization failures instead of dropping rows; make the upstream sanitizer type-aware. |
| [`pending/updater-keychain-token.md`](pending/updater-keychain-token.md) | Resolve self-update provider secrets (e.g. GitHub PAT) from the OS keychain so desktop apps can use the same update path as servers without embedding tokens. |
| [`pending/user_query_filter.md`](pending/user_query_filter.md) | QDSL `filter`/`filters` fix landed; follow-ups: reject unknown top-level query keys upstream, restart the `:8090` dev server. |

## Done

| File | Summary |
|---|---|
| [`done/policy-rate-limit-clear-and-upload-restore.md`](done/policy-rate-limit-clear-and-upload-restore.md) | Explicitly disable/clear rate limits and throttles on policy update, and make `UploadQueue.restore()` real for synchronous persistence with shared job wiring and an `onUnrestorable` report. |
| [`done/blob-hardening.md`](done/blob-hardening.md) | Seven-note blob hardening batch: attachment-by-default downloads with CSP/validators/conditional GETs, stable zero-byte rejection, atomic put-if-absent, reserved namespace public flag with policy enforcement, validated/compensated create, retry-safe force delete, and one instance-wide error mapper with structured rename/verify outputs. |
| [`done/blob-namespace-compaction-schedule.md`](done/blob-namespace-compaction-schedule.md) | Protected nightly (03:00) `system:blobs:namespace:compact:all` job that compacts namespaces with dead chunks and reports aggregated freed bytes. |
| [`done/codegen-automatic.md`](done/codegen-automatic.md) | Run `cmd/gen-routes` via a `//go:generate` directive, a `make generate` target wired into `build`/`test`/`test-server`, and `go generate ./...` in CI; regenerated the stale route table. |
| [`done/ci-wails-v3-deps.md`](done/ci-wails-v3-deps.md) | Install GTK4/WebKitGTK 6.0 build deps in CI and track a `frontend/dist` placeholder so `go vet`/`go test ./...` can compile the Wails v3 examples on a clean checkout. |
| [`done/critical-high-devnotes-fixes.md`](done/critical-high-devnotes-fixes.md) | Critical/high devnotes batch: input-doc direct population, resumable-upload session binding + overwrite persistence, fail-closed session validation, partial policy-rule updates. Landed with regression tests. |
| [`done/high-priority-perf-fixes.md`](done/high-priority-perf-fixes.md) | Remaining high notes: container-backed input validation, single-sanitize result ownership across HTTP/Wails, and multi-tab session rotation grace. Landed with regression tests. |
| [`done/example-module-migration.md`](done/example-module-migration.md) | Music-player YouTube importer moved from a manual Wails service binding to a Hestia module (messages, DTOs, policies, blob service, non-blocking yt-dlp), plus the core DI fix that lets later `RegisterModules` batches register providers in `Setup`, and a progress UI that survives dismissing the dialog. |
| [`done/identity-style.md`](done/identity-style.md) | Host-declared identity usage styles (`remote`, `local_open`, `local_auth`, `local_switch`), session-required local enforcement, Wails `ConnectionInfo` metadata, `SwitchUser`, and session-aware loopback requests. |
| [`done/wails-player-runtime-fixes.md`](done/wails-player-runtime-fixes.md) | Wails demo runtime fixes: greedy catch-all matching, schema-bound numeric coercion, native desktop file picking, loopback HTTP for media/blobs, streamed blob ranges with correct `Content-Length`, and CORS preflight for resumable chunk uploads. |
| [`done/wails-setup-helper.md`](done/wails-setup-helper.md) | Unified `wails.Setup` entry point that boots Hestia in local mode, builds the adapter, configures Wails and owns start/shutdown lifecycle. |
| [`done/blob-source-integration.md`](done/blob-source-integration.md) | Structural `BlobSource` API (pick → prepare → polymorphic upload), lazy native token URLs, SDK batch orchestration, and a packaged Wails client with no generated bindings. |
| [`done/blob-transfer-local-vs-remote.md`](done/blob-transfer-local-vs-remote.md) | Local desktop blob transfer via native dialogs (single/multi), token + `hestia:blob` stream progress/cancel, streamed downloads, and the `LocalBlobCapability` SDK surface. Remote upload body streaming deferred. |
| [`done/desktop-run-mode.md`](done/desktop-run-mode.md) | Explicit `remote`/`local` run modes with mode-specific dispatcher chains; local drops `secure`/`ratelimit`/`throttle` and injects a declared local identity. |
| [`done/wails-v3-upgrade.md`](done/wails-v3-upgrade.md) | Full Wails v2 → v3 migration: Go v3.1.0, v3 service/middleware, `wails3` CLI/config, generated bindings, v3-only TS transport. |
| [`done/blob-range-support.md`](done/blob-range-support.md) | HTTP Range support for blob downloads: 206/416 + `Content-Range`, `Accept-Ranges`, 4 MiB slice window. |
| [`done/devnotes-o43rr0-w1k50b.md`](done/devnotes-o43rr0-w1k50b.md) | `HestiaClient.close()` for clean Node shutdown; removed duplicate notification `created_at` with a v2.0.0 migration. |
| [`done/auth-session-iam-integration.md`](done/auth-session-iam-integration.md) | Server session restore + `@asaidimu/iam` client integration (multi-tab, heartbeat, `session()`). |
| [`done/blobs-1.3.5-update.md`](done/blobs-1.3.5-update.md) | Blobs `v1.3.5` bump, migration-report logging, `CleanupPendingError` handling, namespace lifecycle test. |
| [`done/blob_slash_keys.md`](done/blob_slash_keys.md) | Greedy catch-all route segments so blob keys containing `/` route correctly. |
| [`done/prebootstrap-session-probe.md`](done/prebootstrap-session-probe.md) | Make `system:auth:session:get` bootstrap-safe so a fresh server returns 401 (not 403) and the auth page can render. |
| [`done/review-fixes-and-notes.md`](done/review-fixes-and-notes.md) | Boot lifecycle fixes (`Close`/`Shutdown`, `Start` errors, `topoSort`, DI) and the 13-note devnotes merge. |
| [`done/root_rename.md`](done/root_rename.md) | `administrator` → `root` role rename across rules, bindings, seeds, tests, client, and docs. |
| [`done/sse-stream-lifecycle.md`](done/sse-stream-lifecycle.md) | S-19 follow-up: transport/context-lifetime fix, panic-safe `streamsink`, logs cursor, audit subscribe ordering, workflow replay dedupe, TS `openStream`/async-stream migration, in-repo SSE E2E test, CORS credentials. |
