# Range support for blob downloads — DONE

- **Context:** `blobResponse()` in `core/interface/http/register.go` emitted only
  `Content-Type`; `NewDownloadBlobHandler` in `core/system/blobs/handler.go`
  buffered the whole blob and always answered 200. Devnotes
  `#blob-20261029-003` (headers) and `#blob-20261029-004` (buffering) tracked the
  gaps, and a client sending `Range` received the full body with a 200, so media
  players could not seek. Work was isolated in the `blob-range-support` worktree
  on `main`; Go 1.27.4 was available, so everything was built and tested.

- **Outcome:** single-range downloads now return `206 Partial Content` with an
  inclusive `Content-Range`, every blob response advertises
  `Accept-Ranges: bytes` and `X-Content-Type-Options: nosniff`, and an
  unsatisfiable range returns `416` with `Content-Range: bytes */<size>`.
  Partial reads are capped at a 4 MiB window until streaming lands.

- **Completed:**
  - [*] Added `BlobDownloadInput` with `Range string \`input:"context.range"\``
    to both `core/system/blobs/model/inputs.go` and the legacy duplicate
    `core/system/blobs/inputs.go`. The HTTP input builder lifts the field from
    the `Range` request header via `contextHeaderCandidates`; pinned by
    `TestBuildDoc_RangeHeader` in `core/interface/http/register_test.go`.
  - [*] Bound `DownloadBlob` (`service.go`) and `NewDownloadBlobHandler`
    (`handler.go`) to the new type; regenerated `registrations.go` with
    `go run ./cmd/hestia service generate system blobs` (only the two download
    lines changed — no hand edit of generated code).
  - [*] Added `abstract.ByteRange{Start, End, Total int64}` and `Blob.Range` in
    `core/abstract/blob.go`; removed the now-stale 120-byte layout comment.
  - [*] Implemented `parseByteRange` in `handler.go`: supports `bytes=a-b`,
    `bytes=a-` and `bytes=-n`; missing/malformed/multi-range headers are ignored
    (full 200, permitted by RFC 9110); `start >= size` and `bytes=-0` are
    unsatisfiable; end is clamped to the blob end and to a 4 MiB window. Seek
    via `io.Seeker` when available, otherwise discard up to `start` (both
    paths covered by tests, including the cap).
  - [*] `blobResponse` adds `Accept-Ranges: bytes` + `nosniff` and emits 206 +
    `Content-Range` for `Blob.Range`; unit test added in `register_test.go`.
  - [*] Unsatisfiable ranges map to 416 with `Content-Range: bytes */<size>`:
    `RangeNotSatisfiableError` in the blobs package unwraps to a
    `RANGE_NOT_SATISFIABLE` SystemError and declares `HTTPStatus()` /
    `HTTPHeaders()`; the transport's `writeError` recognises that contract via
    `errors.As`. Added the code → 416 mapping in `codeToStatus`.
  - [*] Tests: full/no-header, explicit, open-ended, suffix, oversized suffix,
    non-seekable reader, malformed/multi-range/garbage, 416 cases, 4 MiB cap,
    HTTP header/status unit tests, and the transport's 416 header emission.
    `go test ./...` is green.

- **Devnotes:** refreshed the bodies of `#blob-20261029-003` and
  `#blob-20261029-004` in place (both remain open — Content-Disposition/ETag
  and true streaming respectively), then `devnotes index update` on the two
  touched files. Pre-existing `UNRESOLVED_REFERENCE` warnings remain.

- **Out of scope / follow-ups:** true streaming and `GetRange` in the
  `asaidimu/blobs` library (#004) — the seek fallback still reads `start` bytes
  server-side. CORS must expose `Range`/`Content-Range` if the player is served
  from another origin. ETag/Last-Modified/conditional requests and the
  Content-Disposition/CSP work in #003 remain separate.
