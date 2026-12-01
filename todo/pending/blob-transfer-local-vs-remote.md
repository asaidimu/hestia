# Blob Transfer: Remote Streams Bytes, Local Hands a Handle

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

- [ ] Add `BlobSource` + `FileSource`/`ReaderSource` and context helpers.
  - **Files:** new `core/system/blobs/blobsource.go` (+ test), or
    `core/abstract/blobsource.go` if HTTP needs it without importing blobs.
- [ ] Teach `NewUploadBlobHandler` to stream a context source and skip the
  16 MiB direct limit for it; keep the `payload` path working.
  - **Files:** `core/system/blobs/handler.go`, `core/system/blobs/handler_test.go`.
- [ ] Make `NewDownloadBlobHandler` stream (`Blob.Stream = rc`) and let the
  adapters copy it.
  - **Files:** `core/system/blobs/handler.go`, `utils/wails/dispatch.go`,
    `core/interface/http` response writer.
- [ ] Fix `buildResponse`/`Dispatch` so blob results are not silently dropped;
  add `Adapter.DispatchResult` (or a private raw-result variant).
  - **Files:** `utils/wails/dispatch.go`.
- [ ] Add native dialog methods to the Wails service and register them.
  - **Files:** `utils/wails/v3.go`, new `utils/wails/native_blobs.go`,
    regenerate `examples/wails-test/frontend/bindings`.
- [ ] Restrict native methods to `RunModeLocal` and audit them with the same
  identity as other in-process dispatches.
- [ ] Stream remote HTTP upload bodies (streaming-input route + context source).
  - **Files:** `core/interface/http/register.go`, `core/interface/http/doc.go`,
    `utils/wails/dispatch.go` (`serveHTTP`/`buildDoc`).
- [ ] TS: expose `localBlobs`, add `pickAndUpload`/`pickAndSave` to
  `BlobNamespace`, and document the two modes.
  - **Files:** `client/packages/core/core/wails-transport.ts`,
    `client/packages/core/system/blobs/store.ts`,
    `client/packages/core/README.md`, `docs/guide/blobs.md`.
- [ ] Update the demo to use native dialogs and correct the bogus
  `http://wails.local` base URL (or drop it) so the remote path uses a real
  origin.
  - **Files:** `examples/wails-test/frontend/src/main.ts`.
- [ ] Tests: local stream upload (file → store, >16 MiB), download to file,
  remote body streaming, mode gating, unchanged size limit for the HTTP
  `payload` path.
- [ ] Clean up the `http://wails.local` references in
  `client/packages/core/README.md` and `wails-transport.ts` defaults: use a
  relative URL (best on all platforms) or the platform origin
  (`wails://localhost`, `http://wails.localhost`).

## Open Questions

- **Copy or reference?** Local mode could store only a path/manifest instead of
  copying bytes into the blob store. That is zero-copy but breaks the store's
  dedupe, compaction and portability guarantees; files move/change. Default to
  streaming a copy. Revisit only if a real workload needs it.
- **JS-orchestrated handles.** Should `PickFile` return an opaque token so JS
  can choose the key, show progress, and then call `uploadFromToken`? The
  single-call `PickAndUpload` is simpler and keeps the handle out of JS; add
  the token variant only if progress UI needs it.
- **Multipart.** The current direct upload is a raw body with `Content-Type`;
  resumable chunks carry offsets in headers. Preserve that contract rather than
  introducing multipart.
- **`payload` required in schema?** Confirm the generated upload schema before
  choosing between "metadata-only document + source" and a new streaming flag.

## Current State

- `examples/wails-test` has `create-ns`, `upload` (webview `<input type=file>`),
  `download` (HTTP `blob`), and `list-blobs` buttons, but the upload/download
  buttons cannot work as written (wrong origin, non-JSON-serialisable payload,
  blob results dropped by `buildResponse`).
- `system:blobs:blob:upload` and friends already exist in the chain
  (`blob` link hydrates `arguments.ns` and rewrites to
  `system:blobs:{ns}:{action}`).
- `BlobNamespace.Put` accepts `io.Reader`; nothing below the handler needs to
  change to stream.
