# Blob Storage

Namespaced file (blob) storage with metadata, resumable uploads, and
content-addressed cache validators. Blobs are scoped to a namespace; every
namespace gets its own policy bindings (`system:blobs:<ns>:<operation>`) so a
namespace can be exposed for public download without opening any other
operation.

## Namespaces

Namespace ids are lowercase slugs validated by the blobs library. They must be
supplied as `arguments.ns` — there is no `display_name` fallback — and the ids
`blob` and `namespace` are reserved because they collide with the static
`system:blobs:blob:*` / `system:blobs:namespace:*` routes.

```ts
// Create a namespace
const created = await api.blobs.createNamespace({
  ns: "user-avatars",
  display_name: "User avatars",
  public: true,                    // anonymous downloads only
  custom: { owner: "team-media" },
})

// List namespaces
const namespaces = await api.blobs.namespaces()

// Delete an empty namespace
await api.blobs.deleteNamespace("user-avatars")

// A namespace that still holds blobs requires explicit confirmation
await api.blobs.deleteNamespace("user-avatars", { force: true })
```

The `public` flag is stored out-of-band under the reserved `_hestia_public`
custom key and is never writable through `custom`. Caller custom keys starting
with `_hestia_` (and the legacy bare `public` key) are rejected on create and
stripped on read. The flag is enforced by seeding the namespace's `download`
binding with the built-in `public` rule; upload, delete, rename, stats, verify,
and the resumable operations stay `root`.

Namespace creation is compensated: if binding seeding or handler registration
fails after the namespace is created, handlers and bindings are removed and the
namespace is deleted before the error is returned. Deletion is retry-safe —
missing handlers, bindings, or a namespace that is already gone do not fail a
retry.

## Uploading

```ts
const ns = api.blobs.namespace("user-avatars")

// File/Blob: direct below 16 MiB, resumable above
const blob = await ns.upload(file, {
  key: "avatar-123.jpg",
  contentType: "image/jpeg",
  overwrite: false,
})

// Staged upload controller (progress, pause/resume, abort)
const upload = ns.createUpload(largeFile, { key: "video.mp4" })
upload.start()
await upload.done
```

- **Zero-byte blobs are not supported.** The storage engine cannot persist a
  blob with no chunks, so both the server and the client reject an empty file
  with `ZERO_BYTE_BLOB_INVALID` before any work is done.
- `overwrite: false` is atomic. The server checks existence and writes under a
  per-`(namespace, key)` lock, so concurrent uploads cannot silently replace
  each other; the loser receives `ALREADY_EXISTS`.
- The declared content type is caller-controlled. Active web types (`text/html`,
  SVG, XML, JavaScript, etc.) are stored as `application/octet-stream`, and an
  invalid declaration is dropped so the store can sniff the body.
- The single-shot upload handler accepts up to 16 MiB. Larger bodies (or
  `forceStaged: true`) use the resumable protocol: `begin` → `chunk` →
  `progress` → `complete`, with `abort` to discard a session.

## Downloading

```ts
// Download the body into JavaScript
const body = await ns.download("avatar-123.jpg")

// A URL suitable for <img>/<video>; supports HTTP Range
const url = await ns.streamUrl("avatar-123.jpg")
```

Responses carry a hardened header policy:

| Header | Value |
|---|---|
| `Content-Type` | Sanitised stored type, or `application/octet-stream` |
| `Content-Disposition` | `attachment` by default; `inline` only for a conservative allow-list (raster images, PDF, plain text, audio/video) |
| `Content-Security-Policy` | `sandbox` |
| `X-Content-Type-Options` | `nosniff` |
| `ETag` | Quoted content hash (strong validator) |
| `Last-Modified` | Blob update time |
| `Cache-Control` | `private, max-age=0, must-revalidate` |
| `Accept-Ranges` | `bytes` |

A GET with `If-None-Match` matching the ETag (weak validators compare equal) or
`If-Modified-Since` at/after the modification time answers `304 Not Modified`
with the cache headers and no body. Open-ended and suffix ranges are supported;
an unsatisfiable range answers `416` with `Content-Range: bytes */<size>`.

## Metadata and keys

```ts
const meta = await ns.read("avatar-123.jpg")       // Document<BlobMeta>, includes etag
const results = await ns.find({ limit: 50 })       // list/search
await ns.update({ id: "avatar-123.jpg", data: { custom: { owner: "a" } } })
const renamed = await ns.rename("old.txt", "new.txt", { overwrite: false })
await ns.delete("avatar-123.jpg")
```

`rename` returns the new `BlobMeta` and refuses to replace an existing target
unless `overwrite: true`. `update` persists custom metadata only.

## Namespace maintenance

```ts
const stats = await ns.stats()
const report = await ns.verify()   // { namespace_id, ok, message }
const compact = await ns.compact()
```

`verify` walks the namespace and reports whether its index and physical chunks
agree; a corruption is returned as `CORRUPTION`. `compact` reclaims space from
overwritten or deleted blobs.

## API routes

| Method | Route | Description |
|---|---|---|
| `POST` | `/system/blobs/namespace/list` | List namespaces |
| `POST` | `/system/blobs/namespace/create/{ns}` | Create namespace |
| `DELETE` | `/system/blobs/namespace/delete/{ns}` | Delete namespace (`?force=true` for non-empty) |
| `POST` | `/system/blobs/namespace/stats/{ns}` | Namespace stats |
| `POST` | `/system/blobs/namespace/verify/{ns}` | Verify namespace integrity |
| `POST` | `/system/blobs/namespace/compact/{ns}` | Compact namespace |
| `POST` | `/system/blobs/blob/list/{ns}` | List blobs |
| `POST` | `/system/blobs/blob/head/{ns}/{key}` | Blob metadata |
| `POST` | `/system/blobs/blob/upload/{ns}/{key}` | Direct upload |
| `GET` | `/system/blobs/blob/download/{ns}/{key}` | Download (Range/conditional) |
| `DELETE` | `/system/blobs/blob/delete/{ns}/{key}` | Delete blob |
| `PATCH` | `/system/blobs/blob/update/{ns}/{key}` | Update custom metadata |
| `POST` | `/system/blobs/blob/rename/{ns}/{key}` | Rename (`payload.new_key`) |
| `POST` | `/system/blobs/blob/begin/{ns}` | Begin resumable upload |
| `POST` | `/system/blobs/blob/chunk/{ns}` | Upload a chunk |
| `POST` | `/system/blobs/blob/complete/{ns}` | Complete resumable upload |
| `POST` | `/system/blobs/blob/progress/{ns}` | Session progress |
| `POST` | `/system/blobs/blob/abort/{ns}` | Abort session |

## Error codes

Every blob, namespace, staging, and hydrator failure is mapped by a single
mapper (`core/system/blobs/store/errors.go`) to a `SystemError` with one of
these stable codes:

| Code | HTTP | Meaning |
|---|---|---|
| `NOT_FOUND` | 404 | Missing namespace, blob key, or upload session |
| `ALREADY_EXISTS` | 409 | Namespace or key already exists (`overwrite=false`) |
| `NAMESPACE_NOT_EMPTY` | 409 | Delete refused because the namespace holds blobs and `force` was not set |
| `VALIDATION_ERROR` | 400 | Malformed namespace id/key, staging size/alignment/checksum, missing argument |
| `ZERO_BYTE_BLOB_INVALID` | 400 | Empty upload or `size: 0` resumable session |
| `QUOTA_EXCEEDED` | 413 | Namespace quota would be exceeded |
| `CORRUPTION` | 500 | Physical integrity failure reported by verify |
| `BLOBS_INTERNAL` | 500 | Unclassified store failure (cause retained in logs) |
| `BLOBS_MISCONFIGURED` | 500 | Staging bindings are not configured |

Configuration and transient failures from the surrounding runtime (policy
backend, missing dependency) keep their own codes; creation rolls back before
returning them.
