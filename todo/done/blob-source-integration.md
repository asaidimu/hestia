# Structural blob sources + packaged Wails client

## Context

The desktop blob path works, but the API fuses picking and uploading, and the
Wails glue lives in `examples/wails-test/frontend/src/local-blobs.ts`. Downstream
apps would have to copy that file and regenerate Wails bindings for Hestia.

This workstream replaces the fused API with a structural `BlobSource` model
(pick → inspect/prepare → upload), moves batching into the SDK behind a single
polymorphic `upload(source | source[])`, and packages the Wails client so apps
only call `wails.Attach(...)` in Go and `createWailsClient()` in TypeScript.

Design decisions (approved):

- A pick is a lazy `BlobSource`. Native picks expose `/_hestia/local/<token>`
  with `Range` support; bytes enter JS only when the developer reads them.
- `upload(source, options)` and `upload(sources[], options)` are one method.
  Array input returns per-file results; single input returns the document.
- `pickAndUpload({ multiple: true })` replaces `pickAndUploadMany`.
- `prepare(source, index)` runs before upload. Returning the same source keeps
  the native zero-copy path; returning a `File`/`Blob` switches that file to the
  HTTP chunked path.
- Progress is `{ sent, total, percent }`; aggregate batch progress is separate.
- SDK orchestrates batching (default concurrency 3) and cancellation.
- Native tokens are read/consume separated, TTL-bound, size/mtime checked, and
  auto-released after upload.
- The Wails subpath calls the stable `V3Service` FQN via `Call.ByName`; no
  generated Hestia bindings are required downstream.

## Status

Implemented and verified in this change set:

- Core SDK: structural `BlobSource` / `WebBlobSource` / `LocalBlobReference`,
  `previewUrl`, `toBlobSource`, `toBlob`, `releaseBlobSource`,
  `defaultBlobKey`, `saveBlobToDisk`.
- Polymorphic `upload(source | source[])` with per-file results, `prepare`,
  default concurrency 3, `onBatchProgress`, and one `AbortSignal`.
  `pickAndUpload({ multiple })` returns a document or an array.
  `LocalBlobProgress = { sent, total, percent }`; `BatchProgress` is separate.
- `canHoldLocally()` with deprecated `canPick()`; `download()` returns a Blob.
- Go host: non-consuming token `get` for lazy reads, consuming `take` for
  upload, `release`, TTL pruning, size/mtime validation (`PICK_STALE`),
  `ReleaseFile`, and `/_hestia/local/<token>` via `http.ServeContent`
  (GET/HEAD/Range/Last-Modified, `no-store`, origin check, 410 on expiry).
- `wails.Attach(app, adapter)` registers the service (with the local route only
  in local mode) plus the `hestia:blob` stream; `V3RouteMiddleware` still
  serves `/api`.
- Packaged `@asaidimu/hestia/wails` subpath (`createWailsClient`,
  `createWailsLocalBlobs`, `createWailsTransport`) dispatching by stable
  `Call.ByName` FQN, with no `@wailsio/runtime` dependency in the core entry.
  Built by a second `tsdown` config so the two CJS entries cannot share chunks.
- Demo consumes the packaged client; its `local-blobs.ts` and binding imports
  are gone.

Verification:

- `go build ./...` and `go test ./utils/wails/... ./core/system/blobs/...`
  pass.
- SDK `bunx tsc --noEmit` is clean; full `bunx vitest run` passes
  (318 passed, 4 skipped).
- `bun run build` (core + wails entries) succeeds.
- Demo frontend `bun run build` succeeds and `wails3 build` completes.

## Tasks

- [*] Add structural source types (`BlobSource`, `WebBlobSource`,
      `LocalBlobReference`) and `previewUrl` in the core SDK.
- [*] Split progress types (`BlobProgress`, `BatchProgress`) and collapse
      `uploadMany` / `pickAndUploadMany`.
- [*] Refactor `ResumableUpload` to accept `UploadFile` instead of `File`.
- [*] Implement `pick`, polymorphic `upload`, `pickAndUpload`, `download`
      fallback, and `canHoldLocally`.
- [*] Go: split token read/consume, add stale checks, `ReleaseFile`, `Pick`
      with multiple selection, and the `/_hestia/local/<token>` range handler.
- [*] Go: simplify `hestia:blob` to single-file upload/download/cancel; remove
      host batch logic.
- [*] Add `@asaidimu/hestia/wails` subpath with `createWailsClient`,
      `createWailsLocalBlobs`, and dynamic `Call.ByName` dispatch.
- [*] Add `wails.Attach` and mount the local file route as a service route
      (asset middleware cannot be added after construction).
- [*] Rewrite `examples/wails-test` to consume the packaged client; delete its
      `local-blobs.ts` and binding imports.
- [*] Tests: source slicing, prepare→HTTP, batch concurrency/progress/cancel,
      token stale/range/origin, stream bridge.
- [*] Verify: Go tests, `go build ./...`, SDK build/tests, demo frontend build,
      `wails3 build`; restore `examples/wails-test/frontend/dist/gitkeep`.

## Follow-ups

- Remote upload body streaming remains deferred; remote uploads keep the
  chunked/resumable protocol and 16 MiB direct cap.
- Native drag-and-drop local references are not wired yet; `<input type=file>`
  and dropped `File`s use the HTTP path.

## Files

- `client/packages/core/system/blobs/types.ts`
- `client/packages/core/system/blobs/source.ts`
- `client/packages/core/system/blobs/store.ts`
- `client/packages/core/system/blobs/blobs.test.ts`
- `client/packages/core/core/wails-transport.ts`
- `client/packages/core/wails/*` (new subpath)
- `client/packages/core/package.json`, `tsdown.config.ts`,
  `tsdown.wails.config.ts`
- `utils/wails/*.go`
- `examples/wails-test/main.go`
- `examples/wails-test/frontend/src/*`

## Risks

- `Call.ByName` embeds the Go package FQN; expose a `service` override for forks.
- Native `blob()` on a huge file must be guarded (`maxBytes`).
- Local refs are not serialisable; do not persist them as resumable upload
  snapshots.
- Remote upload bodies still use the resumable/chunked protocol.
