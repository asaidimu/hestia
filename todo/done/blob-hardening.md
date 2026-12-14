# Blob Hardening Batch

Workstream selected from the open devnotes backlog on 2026-12-13. It covers
the seven `medium` blob notes that harden downloads, uploads, namespace
lifecycle, and the blob error contract. Each fix lands with regression
coverage; the source notes are marked `@status resolved` and the devnotes index
is refreshed in the same pass.

**Status: complete (2026-12-14).** All seven notes are implemented, covered by
regression tests, documented in `docs/guide/blobs.md`, and marked resolved in
source.

## Scope

| Note | Priority | Area |
|---|---|---|
| `#blob-20261029-003` | high | downloads trust the uploader's content type; no disposition/CSP/validators |
| `#blob-20261029-005` | medium | zero-byte blobs rejected on both direct and resumable paths |
| `#blob-20261029-006` | medium | `overwrite=false` is check-then-put, so concurrent uploads overwrite |
| `#blob-20261029-009` | medium | namespace `public` flag is caller-overridable and unenforced |
| `#blob-20261029-010` | medium | namespace creation is not atomic and ids are barely validated |
| `#blob-20261029-011` | medium | namespace deletion is unconfirmed and can half-complete |
| `#blob-20261029-012` | medium | inconsistent blob/staging/hydrator error mapping and ad-hoc outputs |

## Tasks

- [*] **`#blob-20261029-003` — harden blob download responses**
  - **Context:** `core/interface/http/register.go` `blobResponse` sends only the
    client-declared `Content-Type`, `nosniff`, and range headers. An uploader
    with write access can store `text/html` or `image/svg+xml` and run script on
    the API origin. There is no `Content-Disposition`, CSP sandbox, ETag,
    `Last-Modified`, `Cache-Control`, or conditional request support.
  - **Fix:** add transport-neutral content-type/header helpers in
    `core/abstract` (inline allow-list, active-type coercion, ETag, disposition
    and cache validators). `blobResponse` defaults to
    `Content-Disposition: attachment`, uses `inline` only for a conservative
    allow-list (raster images, PDF, plain text, audio/video), always sends
    `Content-Security-Policy: sandbox` and `X-Content-Type-Options: nosniff`,
    and emits `ETag`/`Last-Modified`/`Cache-Control`. The download handler
    honours `If-None-Match`/`If-Modified-Since` with a 304, and upload handlers
    coerce active web types (`text/html`, SVG, XML, JS) to
    `application/octet-stream`. Mirror the header policy in the Wails loopback
    blob writer.
  - **Files:** `core/abstract/blob.go`, `core/abstract/blobtype.go`,
    `core/interface/http/register.go`, `core/system/blobs/handler.go`,
    `core/system/blobs/staging.go`, `core/system/blobs/model/inputs.go`,
    `core/system/blobs/inputs.go`, `utils/wails/dispatch.go`.
  - **Tests:** `core/abstract/blobtype_test.go`,
    `core/interface/http/blob_response_test.go`,
    `core/system/blobs/handler_test.go` (conditional + coercion).

- [*] **`#blob-20261029-005` — reject zero-byte blobs with a stable code**
  - **Context:** `NewUploadBlobHandler` rejected an empty payload with a
    generic `VALIDATION_ERROR` and `NewBeginUploadHandler` rejected
    `size <= 0`; the TS client sent 0-byte files down the direct path and only
    surfaced that generic error. Investigation showed the blobs v1.3.6 volume
    writer refuses a blob with no chunks (`refusing to store empty blob`), so
    accepting zero-byte files is not possible without an engine change. The
    note's second option — document the limit and fail early in the client —
    is the implemented one.
  - **Fix:** reject an empty buffered payload, an empty transport source, and
    `size <= 0` at begin with the stable `ZERO_BYTE_BLOB_INVALID` code. The TS
    client (`upload`, `createUpload`, `beginUpload`) throws the same code
    before dispatching. Documented in `docs/guide/blobs.md`.
  - **Files:** `core/system/blobs/handler.go`, `core/system/blobs/staging.go`,
    `client/packages/core/system/blobs/store.ts`,
    `client/packages/core/system/blobs/blobs.test.ts`.
  - **Tests:** `core/system/blobs/blobs_test.go`
    (`TestUploadBlobHandlerRejectsEmptyPayload`),
    `core/system/blobs/staging_bindings_test.go`
    (`TestZeroByteResumableUploadRejected`), client `zero-byte uploads` suite.

- [*] **`#blob-20261029-006` — make `overwrite=false` atomic**
  - **Context:** `ensureKeyWritable` does `Head` and the caller then does
    `Put`/`PutCustom`, so two racing uploads both observe `NOT_FOUND` and the
    later one silently replaces the earlier. The staging path repeats the
    check-then-put at complete.
  - **Fix:** add a striped per-`(namespace,key)` lock in the store service and a
    `PutIfAbsent`/`PutIfAbsentCustom` operation that holds the lock across
    `Head` + `Put`. Direct upload and complete use the atomic operation when
    overwrite is false; begin keeps the cheap advisory check for early failure.
    A new `KeyAlreadyExistsError` maps to `ALREADY_EXISTS`.
  - **Files:** `core/system/blobs/store/service.go`,
    `core/system/blobs/store/types.go`, `core/system/blobs/handler.go`,
    `core/system/blobs/staging.go`.
  - **Tests:** `core/system/blobs/store/service_test.go` (racing
    `PutIfAbsent` has exactly one winner).

- [*] **`#blob-20261029-009` — make the namespace public flag out-of-band and enforce it**
  - **Context:** `CreateNamespace` writes `custom["public"]` and then copies the
    caller map over it, reads strip the key, and no code consults `Public`, so
    the flag is caller-controlled and has no effect.
  - **Fix:** persist the flag under a reserved `_hestia_public` custom key that
    callers cannot supply (reserved prefix and `public` are rejected), strip all
    reserved keys on read, and enforce it by seeding the per-namespace
    `download` binding with the `public` rule when `Public` is true. Other
    operations stay `root`. Legacy `custom["public"]` is read for backward
    compatibility and stripped.
  - **Files:** `core/system/blobs/store/service.go`,
    `core/system/blobs/store/types.go`, `core/system/blobs/handler.go`,
    `core/system/module.go`, `client/packages/core/system/blobs/types.ts`,
    `client/packages/core/system/blobs/store.ts`.
  - **Tests:** `core/system/blobs/store/service_test.go` (reserved key
    rejection/stripping), `core/system/blobs/blobs_test.go` (public download
    binding rule).

- [*] **`#blob-20261029-010` — validate namespace ids and compensate on create failure**
  - **Context:** creation runs `CreateNamespace` → `SeedNamespaceBindings` →
    `RegisterBlobHandlers` with no rollback. Ids fall back to `display_name` and
    accept anything non-empty, including route-colliding `blob`/`namespace`.
  - **Fix:** require `arguments.ns`, validate with the blobs library's
    `object.ValidateNamespaceID`, reject reserved ids, and on a later-step
    failure unregister handlers, delete the namespace bindings, and delete the
    namespace (all best-effort) before returning a `common.SystemError`.
  - **Files:** `core/system/blobs/handler.go`.
  - **Tests:** `core/system/blobs/blobs_test.go` (invalid/reserved id,
    compensation with a failing policy store).

- [*] **`#blob-20261029-011` — confirm namespace deletion and make it retry-safe**
  - **Context:** deletion removes handlers/bindings and then destroys the
    namespace with no emptiness check, and returns on the first binding error,
    so a retry can face a half-deleted namespace.
  - **Fix:** add a `force` modifier (`?force=true`), return
    `NAMESPACE_NOT_EMPTY` (HTTP 409) when stats report blobs and force is false,
    tolerate missing bindings while deleting, and continue through reload,
    handler removal, and namespace delete so a retry converges. Namespace delete
    errors flow through the shared mapper.
  - **Files:** `core/system/blobs/handler.go`,
    `core/system/blobs/inputs.go`,
    `core/system/blobs/model/inputs.go`,
    `core/interface/http/transport_fasthttp.go` (status map),
    `client/packages/core/system/blobs/store.ts`.
  - **Tests:** `core/system/blobs/blobs_test.go` (non-empty rejected,
    force deletes, missing binding tolerated).

- [*] **`#blob-20261029-012` — one error mapper, documented codes, structured outputs**
  - **Context:** list/create/delete/begin wrap with `fmt.Errorf`, the hydrator
    does the same for an unknown namespace, staging uses a second mapper, and
    rename/verify return ad-hoc `{message}` documents with no output schema.
  - **Fix:** move the mapper to `core/system/blobs/store/errors.go`
    (`MapError`) covering blobs and staging errors and generic `SystemError`
    preservation; use it from handlers, staging, and the hydrator. Rename returns
    the new `BlobMeta` and accepts an `overwrite` modifier; verify returns a
    `NamespaceVerifyDocument` (`namespace_id`, `ok`, `message`) and both are
    declared in registrations and the TS client. Add an error-code table and a
    corrected API guide to `docs/guide/blobs.md`.
  - **Files:** `core/system/blobs/store/errors.go`,
    `core/system/blobs/store/dispatcher.go`,
    `core/system/blobs/handler.go`, `core/system/blobs/staging.go`,
    `core/system/blobs/model/outputs.go`,
    `core/system/blobs/registrations.go`,
    `client/packages/core/system/blobs/store.ts`,
    `client/packages/core/system/blobs/types.ts`, `docs/guide/blobs.md`.
  - **Tests:** `core/system/blobs/store/errors_test.go`,
    `core/system/blobs/blobs_test.go` (rename meta/overwrite, verify report,
    hydrator NOT_FOUND).

## Verification

- `go build ./...`
- `go vet ./...`
- `go test ./...` (plus the skipped bootstrap test for boot-affecting changes)
- `cd client/packages/core && ./node_modules/.bin/tsc --noEmit`
- `./node_modules/.bin/vitest run system/blobs`
- `devnotes index update` and `devnotes check`
