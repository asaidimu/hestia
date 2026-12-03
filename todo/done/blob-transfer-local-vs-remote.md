# Blob Transfer: Remote Streams Bytes, Local Hands a Handle

**Status:** complete for local desktop transfers and download streaming. Remote
upload body streaming remains deferred; remote uploads keep the resumable
protocol and the 16 MiB direct-upload guard. See the task list below.

## Why

Blob transfers are currently shaped by the HTTP model even on the desktop,
where the client and server share a process and a filesystem:

- `examples/wails-test/frontend/src/main.ts` points the blob/stream fallback at
  `http://wails.local`. That origin does not exist: Wails v3 desktop uses
  `wails://localhost` (macOS/Linux) and `http://wails.localhost` (Windows).
  Every blob upload in the demo therefore targets an unresolvable host.
- The non-HTTP path cannot carry a file either. Wails v3 bindings serialise
  arguments with `JSON.stringify` (`@wailsio/runtime/dist/runtime.js`), so a
  `File`/`Blob` payload becomes `{}`; Go sees an empty body and answers
  `VALIDATION_ERROR: request body is required`.
- Even when forced through HTTP, `utils/wails/dispatch.go` and
  `core/interface/http/doc.go` buffer the whole body
  (`io.ReadAll` → `[]byte` → base64 JSON → `[]byte` copy), which is the
  opposite of what a 4 GB video upload needs.

The efficient split is the one that matches where the bytes actually live:

| Mode | Where the bytes are | Best transfer |
|---|---|---|
| **Remote** (browser or desktop → remote server) | Only in the browser/webview | Stream the request body HTTP → `store.Put` (`io.Reader`), chunk only for resumability. |
| **Local** (embedded server in the Wails process) | On the same disk as the server | Hand Go a file handle (native dialog), `*os.File` → `store.Put`. No JS copies, no base64, no HTTP, no chunking, no size cap. |

`BlobNamespace.Put(ctx, key, contentType, reader io.Reader)` already accepts a
stream (`core/system/blobs/store/types.go:80`), so the store can stream in both
modes. The work is in the transports and the input plumbing.

## Target Design

### 1. A transport-neutral blob source

New file `core/system/blobs/localsource.go` (or `core/abstract/blobsource.go`
if the HTTP side needs it too):

```go
// BlobSource is an already-open, transport-owned byte source for a blob
// upload. Open returns a fresh reader; the caller closes it.
type BlobSource interface {
    Name() string
    Size() int64 // -1 when unknown
    ContentType() string
    Open() (io.ReadCloser, error)
}
```

- `FileSource` (local): wraps a dialog-validated path; `Open` = `os.Open`.
- `ReaderSource` (remote): wraps `r.Body`; one-shot; `Open` returns it once.

Hand it to the dispatcher through the context so the message interface and the
document/JSON layers stay untouched:

```go
func ContextWithBlobSource(ctx context.Context, src BlobSource) context.Context
func BlobSourceFromContext(ctx context.Context) (BlobSource, bool)
```

### 2. Make the upload handler stream

`NewUploadBlobHandler` in `core/system/blobs/handler.go`:

1. If `BlobSourceFromContext(ctx)` is present:
   - skip the `maxDirectUploadBytes` check (it is an HTTP body limit, not a
     store limit);
   - `rc, _ := src.Open(); defer rc.Close()`;
   - `svc.Namespace(ns).Put(ctx, key, contentType, rc)`.
2. Otherwise keep today's `input.Payload []byte` path for compatibility.

Schema validation still runs on the chain, so supply a metadata-only document
(`arguments.ns`, `arguments.key`, `modifiers.overwrite`, `content_type`) and let
the handler prefer the source over `payload`. Verify the generated upload
schema does not make `payload` mandatory before relying on this; if it does,
allow a `BlobSource` to satisfy the bytes field during `ValidateInputDocument`
or add an `Input.BlobStreaming` flag.

`NewDownloadBlobHandler` should set `Blob.Stream = rc` instead of
`io.ReadAll(rc)` for full downloads. Keep the 4 MiB ranged-window behaviour as
is for now. `abstract.Blob.Reader()` already prefers `Stream`.

### 3. Local (Wails) native file path

Extend `utils/wails` — the adapter already owns the chain, session and audit
identity, so reuse `Adapter.Dispatch` plumbing rather than reaching into the
blob service:

```go
// V3Service (utils/wails/v3.go)
func (s *V3Service) PickAndUpload(req UploadRequest) (BlobMeta, error)
func (s *V3Service) PickAndSave(req DownloadRequest) (string, error)
```

- `PickAndUpload`: `application.Get().Dialog.OpenFile()` with optional filters
  and title → `os.Stat` for size → content type from `mime.TypeByExtension`
  then `http.DetectContentType` on the first 512 bytes → build the document →
  `blobs.ContextWithBlobSource(ctx, FileSource{...})` →
  `adapter.dispatchWithContext("system:blobs:blob:upload", ...)`.
- `PickAndSave`: `SaveFile()` over `blobMeta.name` → dispatch
  `system:blobs:blob:download` → `io.Copy(file, result.Blob.Reader())`.
  This also needs `Adapter` to expose the raw `*abstract.Result` (today
  `buildResponse` drops `Result.Blob` entirely, so downloads over bindings
  return `nil`).
- Gate both methods on `abstract.RunModeLocal`; in remote mode the frontend
  must use HTTP.
- Return metadata only. No raw path crosses into JS; the dialog is the only
  source of paths, so the webview cannot ask Go to read an arbitrary file.

### 4. Remote HTTP streams the body

In the HTTP interface:

- Mark blob upload routes as streaming-input (there is already
  `abstract.RouteOptions.StreamingBody` / `WithStreamingBody` for NDJSON).
- In `core/interface/http/doc.go`, when the payload is bytes and a body stream
  is present, build the document without the body and attach
  `blobs.ContextWithBlobSource(ctx, ReaderSource{BodyStream})`.
- `writeResult` in `utils/wails/dispatch.go` and the HTTP writer should use
  `io.Copy(w, result.Blob.Reader())` so downloads stream too.
- Keep the resumable protocol for interruption/retry; chunks remain their own
  messages.

### 5. Client capability

The transport, not the server, knows which path is available:

```ts
// client/packages/core/core/wails-transport.ts
export interface LocalBlobBindings {
  PickAndUpload(req: UploadRequest): Promise<BlobMeta>;
  PickAndSave(req: DownloadRequest): Promise<string>;
}
export interface WailsTransportConfig {
  // ...
  localBlobs?: LocalBlobBindings;
}
```

`WailsTransport` exposes `localBlobs`; `BlobNamespace` in
`client/packages/core/system/blobs/store.ts` gets:

```ts
if (transport.localBlobs) return transport.localBlobs.pickAndUpload(...)
// else existing upload(file) / resumable path
```

Keep `upload({ file })` for the browser and for drag-and-drop from the
webview; add `uploadNative({ key })` (or `pickAndUpload`) for the desktop
button. Do not try to route a webview `File` through bindings.

## Tasks

- [*] Add `BlobSource` + `FileSource`/`ReaderSource` and context helpers.
  - **Files:** `core/abstract/blobsource.go` (interface),
    `core/runtime/context/blobsource.go` (context helpers). A `FileSource`
    lives in `utils/wails` because it is the only consumer today.
- [*] Teach `NewUploadBlobHandler` to stream a context source and skip the
  16 MiB direct limit for it; keep the `payload` path working.
  - **Files:** `core/system/blobs/handler.go`, `core/system/blobs/blobs_test.go`
    (`TestUploadBlobHandlerStreamsBlobSource`).
- [*] Make `NewDownloadBlobHandler` stream (`Blob.Stream = rc`) and let the
  adapters copy it.
  - **Files:** `core/system/blobs/handler.go`,
    `core/interface/http/register.go` (+ `transport_fasthttp.go`),
    `utils/wails/dispatch.go`.
- [*] Fix `buildResponse`/`Dispatch` so blob results are not silently dropped;
  add `Adapter.DispatchResult` and `DispatchResultWithContext` for raw results.
  - **Files:** `utils/wails/dispatch.go`.
- [*] Add native dialog methods to the Wails service and register them.
  Native behavior differs from the original sketch: `PickFile`/`PickFiles`
  return an opaque single-use token, and a `hestia:blob` stream carries
  upload/download/progress/cancel so JS drives progress and cancellation.
  - **Files:** `utils/wails/blobs.go`, `utils/wails/v3.go`,
    regenerated `examples/wails-test/frontend/bindings`.
- [*] Restrict native methods to `RunModeLocal` and audit them with the same
  identity as other in-process dispatches.
- [=] Stream remote HTTP upload bodies (streaming-input route + context source).
  Deferred: the remote path still uses the existing resumable/chunked protocol
  for large files, and direct uploads keep the 16 MiB buffered guard. Downloads
  now stream end to end. This is the honest remaining gap.
  - **Files:** `core/interface/http/register.go`, `core/interface/http/doc.go`.
- [*] TS: expose `localBlobs` as a capability interface and add
  `pickAndUpload`/`pickAndUploadMany`/`pickAndSave` to `BlobNamespace`.
  The SDK intentionally has no `@wailsio/runtime` dependency: the host injects
  the implementation.
  - **Files:** `client/packages/core/core/wails-transport.ts`,
    `client/packages/core/container.ts`,
    `client/packages/core/system/blobs/store.ts`,
    `client/packages/core/system/blobs/types.ts`.
- [*] Update the demo to use native dialogs, multi-select uploads, aggregate
  progress and cancel, and correct the bogus `http://wails.local` base URL.
  - **Files:** `examples/wails-test/frontend/src/main.ts`,
    `src/local-blobs.ts`, `index.html`, `src/style.css`.
- [*] Tests: local source upload (source → store, >16 MiB path is exercised by
  skipping the buffered cap), progress/cancel reader, token single-use/expiry,
  client capability delegation. Remote body-streaming test is deferred with the
  task above.
- [*] Clean up the `http://wails.local` references in
  `client/packages/core/core/wails-transport.ts`: use a relative URL.

## Implementation Decisions (this pass)

- **Token + stream, not single-call bindings.** `PickFile`/`PickFiles` return
  opaque tokens; upload/download run as operations on the `hestia:blob` stream.
  This keeps filesystem paths inside Go and lets JS own progress/cancel.
- **Bytes are copied into the store.** Local mode `os.Open`s the picked path
  and feeds the store; nothing is path-referenced.
- **Blob metadata only over bindings.** Bindings cannot carry bytes
  (`JSON.stringify` erases `File`/`Blob`, and results are JSON), so
  `Dispatch`/`buildResponse` answer `BLOB_REQUIRES_STREAM_TRANSPORT` and the
  stream/native save path handles payloads.
- **Multi-select is a first-class local capability.** `PickFiles` +
  `pickAndUploadMany` upload every selected file over one stream, report
  aggregate progress and per-file errors, and cancel all in-flight files.
- **Deferred remote upload streaming.** Remote uploads keep the resumable
  protocol and the 16 MiB direct cap; only downloads were made truly streaming.

## Open Questions (resolved)

- **Copy or reference?** Copy. Local mode streams the picked file into the
  store, preserving dedupe, compaction and portability. Path references were
  rejected because the file can move or change after the pick.
- **JS-orchestrated handles.** The pick returns an opaque single-use token;
  JS chooses the key and drives progress/cancel over the `hestia:blob` stream.
  No path crosses into JavaScript and no separate `uploadFromToken` binding was
  needed.
- **Multipart.** Not introduced. Direct uploads stay a raw body with
  `Content-Type`; resumable chunks keep their offset headers.
- **`payload` required in schema?** No. Input validation runs `ValidateLoose`,
  so a metadata-only document plus a context `BlobSource` is valid.

## Current State

- Local mode (Wails v3, `RunModeLocal`) uses native dialogs:
  - `PickFile` (single) / `PickFiles` (multi) return single-use opaque tokens.
  - `hestia:blob` stream ops: `upload`, `download`, `cancel`; events:
    `progress`, `done`, `error`, `cancelled`.
  - Uploads copy the picked file into the store; downloads write to the save
    dialog target and delete the partial file on cancel.
  - Progress is measured by a reader wrapper in the transport and updated at
    most every 100 ms; cancel aborts via the operation context.
- Remote mode still uses the HTTP resumable/chunked protocol for uploads; full
  downloads now stream from the store to the response instead of buffering.
- Blob bytes cannot cross Wails bindings; the native stream (or HTTP) is the
  only local transfer path, and bindings return a clear
  `BLOB_REQUIRES_STREAM_TRANSPORT` error instead of `nil`.
- The demo has single and multi-file native uploads (aggregate progress +
  cancel), native download, and relative URLs.
