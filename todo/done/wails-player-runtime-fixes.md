# Wails music-player runtime fixes (seed, upload, picker)

**Intent:** The external Wails demo (`~/projects/examples/player`) failed at
runtime after the Wails v3 / blob-source migration: demo seeding rejected the
`albums` document, uploads never reached the store, and the file picker froze
the desktop window. All three are fixed.

## Root causes and fixes

- [*] Wails HTTP adapter ignored greedy catch-all routes
  - **Cause:** `pathTrie` (the fasthttp transport) learned `{key*}` in
    `done/blob_slash_keys.md`, but the Wails adapter's `serveHTTP` matches
    routes with `core/interface/http.ExtractPathParams`, which compared segment
    counts for equality. A blob key such as `tracks/<uuid>.wav` therefore never
    matched `/system/blobs/blob/upload/{ns}/{key*}` and every nested-key upload
    (tracks, episodes, covers) 404'd.
  - **Fix:** `ExtractPathParams` now implements the same greedy trailing
    catch-all rule (`{name*}` consumes the remaining path segments, joined with
    `/`) and drops empty segments.
  - **Files:** `core/interface/http/transport_fasthttp.go`,
    `core/interface/http/transport_fasthttp_test.go`.

- [*] Document create/update rejected JSON numbers delivered as `float64`
  - **Cause:** JSON from a Wails binding or HTTP body decodes numbers as
    `float64`. `document:create` built a schema-free `data.MustNewDocument`
    from the raw map, so an `integer` field (`year: 2026`) failed validation.
    The `albums` seed (with a `cover` blob ref) was the first document to hit
    this.
  - **Fix:** Build the document through the collection's schema-bound
    `DocumentPool` (`docPool.FromMap(body)`), which coerces each value into its
    declared field type. Updates use `pool.Patch()` plus typed `Set` instead of
    `data.Patch(...).Document(ctx)`. No marshal round-trip is needed.
  - **Files:** `core/system/collections/handler.go`,
    `core/system/collections/handler_coercion_test.go`.

- [*] Staged uploads failed over the Wails JSON binding
  - **Cause:** The player materialises picked files into `File` objects, so
    large files take the SDK's resumable path. `system:blobs:blob:begin` went
    through `Call.ByName`, where a JSON `size`/`block_size` arrives as
    `float64` and failed schema validation (`VALIDATION_ERROR`); `complete`
    and related calls also lost transport headers such as `X-Session-ID`.
  - **Fix:** `WailsTransport` now sends the whole `system:blobs:` family over
    same-origin HTTP (as it already did for raw blob bodies), and the Wails
    adapter builds dispatch input through the schema-bound `DocumentPool` so
    binding numbers coerce to declared integer fields.
  - **Files:** `client/packages/core/core/wails-transport.ts`,
    `client/packages/core/tests/wails-transport.test.ts`,
    `utils/wails/dispatch.go`, `utils/wails/dispatch_input_test.go`.

- [*] Desktop file picker used an HTML `input[type=file]`
  - **Cause:** An HTML file input hangs inside the Wails v3 webview; the
    player's Browse/Choose buttons stopped responding.
  - **Fix:** The player now opens the picked source through the SDK's
    `blobs.namespace(ns).pick()` / `pickFiles()` helper, which uses the host's
    native dialog (Wails `PickFile`/`PickFiles`) when the local-blob capability
    is present and falls back to the browser input otherwise. Picked bytes are
    materialised into `File` objects for the existing preview/duration UI, then
    the host tokens are released. Updated `DropZone`, `EpisodeDialog`, and
    `ImagePicker`.
  - **Files (player):** `frontend/src/lib/uploads.ts`,
    `frontend/src/components/DropZone.tsx`,
    `frontend/src/studio/UploadTracksDialog.tsx`,
    `frontend/src/studio/EpisodeDialog.tsx`,
    `frontend/src/studio/ImagePicker.tsx`,
    `frontend/src/styles.css`.

- [*] `wails://` media playback was unsupported on Linux
  - **Cause:** WebKitGTK hands `<audio>`/`<video>` sources to GStreamer, which
    only understands standard schemes. A blob URL served from the app's custom
    `wails://` scheme failed with `MEDIA_ERR_SRC_NOT_SUPPORTED` even though
    `fetch` and `<img>` could read it (wailsapp/wails#4412).
  - **Fix:** Local mode now starts Hestia's real HTTP interface on
    `127.0.0.1:0` (ephemeral loopback port), exposes its bound address and a
    lazily minted local API key through the `Connection` Wails binding, and
    points media URLs at that server. `WailsTransport` resolves the connection
    once and routes every `system:blobs:` call (headers, raw bodies, streams)
    through the same loopback server, so uploads, downloads and media all use
    the production request path. The bespoke media-token server was deleted.
  - **Files:** `core/interface/http/{config,server,transport_fasthttp}.go`,
    `utils/wails/{setup,dispatch,v3}.go`,
    `client/packages/core/core/wails-transport.ts`,
    `client/packages/core/wails/index.ts`.

- [*] Streamed downloads were chunked and open-ended ranges were capped
  - **Cause:** `writeStreamedBlob` set `Content-Length` before
    `SetBodyStreamWriter`, which resets it to `-1`; full blob responses were
    therefore chunked with no declared size. GStreamer could not compute a
    duration or seek. Ranged responses also buffered at most a 4 MiB window, so
    a seek near the end looked like a short file and stopped at the window
    boundary. Seeking triggered `blob stream write failed` warnings when the
    client aborted the previous response.
  - **Fix:** Restore `Content-Length` after registering the blob writer,
    stream ranged responses from the store reader (the blobs `chunkReader` is
    seekable, so the skipped prefix is not read) all the way to the requested
    end/EOF, and treat client disconnects as normal rather than warnings.
  - **Files:** `core/interface/http/transport_fasthttp.go`,
    `core/system/blobs/handler.go`,
    `core/system/blobs/blobs_test.go`,
    `core/interface/http/transport_fasthttp_test.go`.

- [*] Resumable chunk uploads failed CORS preflight on the loopback server
  - **Cause:** Once `WailsTransport` sent `system:blobs:*` to Hestia's real
    loopback HTTP server, WebKit preflighted chunk POSTs from `wails://localhost`.
    The allowlist omitted the staging headers `X-Session-ID`, `X-Offset` and
    `X-Chunk-SHA256`, so the preflight returned 204 without permitting them and
    WebKit surfaced the request failure as `Load failed`. A resumed upload that
    already had 24 MiB staged reported the failure at offset `25165824`
    (`1 of 1 uploads failed`), which made the problem look like a 24 MiB body
    limit rather than a header negotiation failure.
  - **Fix:** Added the staging headers (plus `HEAD`, exposed range/length
    headers, and a 600s preflight cache) to the CORS response, with
    `TestCORSPreflightAllowsResumableUploadHeaders` pinning the allowlist.
    Rebuilt the SDK dist, player frontend and player binary, then verified a
    live upload accepted five 8 MiB chunks and completed a 35,932,921-byte MP3.
  - **Files:** `core/interface/http/transport_fasthttp.go`,
    `core/interface/http/transport_fasthttp_test.go`.

## Verification

- `go build ./...`, `go test ./...`, and `make test-client` pass in Hestia
  (client: 319 passed, 4 skipped). The client E2E suite must be run with
  `make test-client`, which builds and manages `test-server`; plain
  `bun test` from `client/packages/core` does not start it.
- New regression tests cover float64 integer coercion on create and update, a
  nested `blobRef` object, catch-all path extraction with nested/empty
  remainders, `Content-Length` on streamed blob responses, and CORS preflight
  approval of resumable-upload staging headers.
- Player `bun run build` and `wails3`/`go build` pass.
- Demo seeding in the running player now creates the artist, album, tracks,
  show, and episodes, and writes the tone audio blobs; uploads with
  slash-containing keys reach the blob store.
- The player opens a real loopback HTTP listener (`127.0.0.1:<random>`), and
  `gst-discoverer-1.0` reports the correct duration over that URL (58:21 for the
  140 MB test MP3). GStreamer seeking to 85% then 30% issues
  `Range: bytes=<offset>-` requests, receives `206`, keeps the full duration,
  and lands at the requested position. WebKit media elements now stream and
  seek through the same endpoint.
- After the CORS fix, a 35,932,921-byte MP3 uploaded through the rebuilt player:
  `begin`, five `chunk` POSTs, and `complete` all returned successfully with no
  preflight failures. This is well past the reported 24 MiB failure offset.

## Notes

- `pickFiles` currently materialises the native reference into a `File` so the
  existing UI can preview images and probe audio duration. A later refinement
  could upload the `BlobSource` directly (zero-copy native transfer) and use
  `previewUrl()` for artwork.
