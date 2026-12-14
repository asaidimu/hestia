import type { Document } from "../../core/types"

// @note #blob-20261029-026 todo : Naming and typing drift between client and server
// @priority low
// @tags #blobs #client #types
// @author claude
// @see #blob-20261029-009
// @see #blob-20261029-022
//
// One concept, three spellings: ns (CreateNamespaceRequest, route arguments), id (NamespaceInfo), namespace_id (BlobMeta, NamespaceStats). NamespaceInfo.custom is Record<string, string> but BlobMeta.custom is Record<string, any>, while the server uses map[string]string for both (#blob-20261029-022 shows the consequence). NamespaceInfo and CreateNamespaceRequest lack the server's public field (#blob-20261029-009). BlobMeta timestamps are strings while Document metadata uses created/updated, and UploadJobSnapshot.name/type duplicate the File.
// Fix: one spelling per concept, and generate these types from the server schemas, which are already derived with SchemaFromType.

export interface NamespaceInfo {
  id: string
  display_name: string
  public?: boolean
  custom?: Record<string, string>
}

export interface NamespaceStats {
  namespace_id: string
  blob_count: number
  bytes_stored: number
  bytes_physical: number
  chunk_count: number
  dead_bytes: number
  dead_chunks: number
  segment_count: number
}

export interface CompactResult {
  blobs_removed: number
  chunks_removed: number
  bytes_freed: number
  segments_compacted: number
}

export interface BlobMeta {
  key: string
  namespace_id: string
  content_type: string
  size: number
  created_at: string
  updated_at?: string
  custom?: Record<string, any>
  /** Content validator, quoted by the server as a strong ETag. */
  etag?: string
}

export type BlobDocument = Document<BlobMeta>

export interface ListBlobsRequest {
  prefix?: string
  limit?: number
}

export interface CreateNamespaceRequest {
  display_name?: string
  ns: string
  /** Expose downloads to anonymous callers (seeds the public download rule). */
  public?: boolean
  custom?: Record<string, string>
}

/** Result of an integrity check over one namespace. */
export interface NamespaceVerifyReport {
  namespace_id: string
  ok: boolean
  message: string
}

export interface UploadBeginResult {
  session_id: string
  key: string
  offset: number
  block_size: number
}

export interface UploadProgressResult {
  total: number
  ranges: { start: number; end: number }[]
  block_size: number
  expected_size: number
}

export type UploadPhase = "hash" | "upload"

export interface UploadProgressInfo {
  /** Current phase: hashing blocks or uploading chunks. */
  phase: UploadPhase
  /** Bytes pre-hashed during the hash phase. */
  hashed: number
  /** Total bytes to pre-hash (== total). */
  hashTotal: number
  /** Bytes persisted on the server. */
  uploaded: number
  /** Total file size in bytes. */
  total: number
  /** Overall progress in [0, 1]. */
  percent: number
  /** EWMA-smoothed upload throughput in bytes/second. */
  bytesPerSecond: number
  /** Estimated seconds remaining (0 when idle or done). */
  etaSeconds: number
  /** SHA-256 of the concatenated block hashes, set once hashing completes. */
  fingerprint?: string
}

export type UploadStatus =
  | "queued"
  | "hashing"
  | "uploading"
  | "paused"
  | "completing"
  | "completed"
  | "error"
  | "cancelled"

/**
 * Progress reported by one blob transfer, whether the bytes move through the
 * host's native stream or through the HTTP chunked protocol.
 *
 * Batch callers receive a `BatchProgress` separately; this type deliberately
 * carries no file identity so single transfers stay simple.
 */
export interface LocalBlobProgress {
  /** Bytes transferred so far. */
  sent: number
  /** Total bytes, or 0 when the total is unknown. */
  total: number
  /** `sent / total` in [0, 1]; 0 when the total is unknown. */
  percent: number
}

/** Alias for the unified transfer progress type. */
export type BlobProgress = LocalBlobProgress

/** The part of a source a chunked HTTP upload needs. */
export interface BlobSlice {
  readonly size: number
  readonly type: string
  arrayBuffer(): Promise<ArrayBuffer>
  stream(): ReadableStream<Uint8Array>
}

/**
 * Structural file surface accepted by the HTTP uploader. A browser `File`
 * already satisfies it; `LocalBlobReference` satisfies it lazily.
 */
export interface UploadFile {
  readonly name: string
  readonly size: number
  readonly type: string
  /**
   * Optional because some runtimes type `File` without `slice` even though it
   * exists at runtime. The uploader checks it before staging a chunk.
   */
  slice?(start?: number, end?: number, contentType?: string): BlobSlice
  arrayBuffer(): Promise<ArrayBuffer>
}

/**
 * A readable blob source. A browser `File` can be wrapped with
 * `toBlobSource()`; native picks return `LocalBlobReference`, which reads from
 * the host only when the developer asks for bytes.
 *
 * App code can therefore inspect, hash, preview, slice and transform a pick
 * before uploading it, on both web and desktop.
 */
export interface BlobSource extends UploadFile {
  readonly name: string
  readonly size: number
  readonly type: string
  readonly lastModified: number
  slice(start?: number, end?: number, contentType?: string): BlobSource
  stream(): ReadableStream<Uint8Array>
  arrayBuffer(): Promise<ArrayBuffer>
  blob(): Promise<Blob>
}

/** The file an upload progress frame describes. */
export interface BlobProgressContext {
  source: BlobSource
  /** 0-based index within the call; always 0 for a single source. */
  index: number
  /** Number of sources in the call; always 1 for a single source. */
  count: number
}

/** Aggregate progress for a multi-source upload. */
export interface BatchProgress {
  /** Completed bytes / total bytes across the batch, in [0, 1]. */
  overall: number
  files: BatchFileProgress[]
}

export interface BatchFileProgress extends LocalBlobProgress {
  source: BlobSource
  index: number
  done: boolean
  error?: { code: string; message: string }
}

/** A native-dialog filter, e.g. displayName "Images", pattern "*.png;*.jpg". */
export interface LocalBlobFilter {
  displayName: string
  pattern: string
}

export interface BlobPickOptions {
  /** Native dialog title. */
  title?: string
  /** Native dialog filters (ignored by the browser picker). */
  filters?: LocalBlobFilter[]
  /** Allow several files. `pickAndUpload` returns an array when true. */
  multiple?: boolean
  /** Browser `input.accept` value, e.g. "image/*,.pdf". */
  accept?: string
}

/** Options for the namespace-level upload API. */
export interface BlobUploadOptions {
  /** Destination key. Defaults to a sanitised form of the source name. */
  key?: string
  /** Destination key per source in a multi-source upload. */
  keyFor?: (source: BlobSource, index: number) => string
  /** Overrides the detected content type. */
  contentType?: string
  overwrite?: boolean
  /** Cancels every in-flight transfer in the call. */
  signal?: AbortSignal
  /** Per-file progress. */
  onProgress?: (progress: LocalBlobProgress, file: BlobProgressContext) => void
  /** Aggregate progress; only called for multi-source uploads. */
  onBatchProgress?: (progress: BatchProgress) => void
  /**
   * Inspect or transform each source before upload. Returning the same source
   * keeps the native zero-copy path; returning a new Blob/File switches that
   * file to the HTTP chunked path. Throwing rejects that file.
   */
  prepare?: PrepareBlobSource
  /** Maximum simultaneous transfers for a multi-source upload (default 3). */
  concurrency?: number
  /** Preferred block size in bytes for the HTTP path; the server may override. */
  blockSize?: number
  /** Sources at or below this size use the single-shot HTTP upload. */
  threshold?: number
  /** Per-chunk retry count for the HTTP path. */
  retries?: number
  /** Force the resumable HTTP path even for small sources. */
  forceStaged?: boolean
}

export type PrepareBlobSource = (
  source: BlobSource,
  index: number,
) => BlobSource | Blob | Promise<BlobSource | Blob>

export interface PickAndUploadOptions extends BlobUploadOptions, BlobPickOptions {}

export interface BlobUploadResult {
  source: BlobSource
  name: string
  key: string
  /** Set when the file uploaded successfully. */
  document?: Document<BlobMeta>
  /** Set when this file failed; other files in the batch still complete. */
  error?: { code: string; message: string }
}

export interface LocalBlobSaveOptions {
  ns: string
  key: string
  /** Native dialog title. */
  title?: string
  onProgress?: (progress: LocalBlobProgress) => void
  /** Cancels the transfer and removes the partial file. */
  signal?: AbortSignal
}

export interface LocalBlobSavedFile {
  name: string
  bytes: number
}

/** One file selected by the host's native picker. */
export interface LocalBlobPickResult {
  token: string
  name: string
  size: number
  content_type: string
  /** Milliseconds since the epoch, matching `File.lastModified`. */
  last_modified?: number
}

/** One native upload operation. The SDK drives the batch, not the host. */
export interface LocalBlobHostUploadOptions {
  token: string
  ns: string
  key: string
  contentType?: string
  overwrite?: boolean
  onProgress?: (progress: LocalBlobProgress) => void
  signal?: AbortSignal
}

/**
 * Native-dialog blob transfer, implemented by the host (e.g. Wails).
 *
 * Picking and uploading are separate: `pick` returns opaque references whose
 * bytes stay in the host until the SDK asks for them. `upload` copies one
 * reference into the store. The SDK owns batching, cancellation and progress
 * aggregation, so a host never needs a batch API.
 */
export interface LocalBlobCapability {
  /** Open a native picker. Returns an empty array if the user cancels. */
  pick(options: BlobPickOptions): Promise<LocalBlobPickResult[]>
  /** Copy one picked reference into the blob store. */
  upload(
    options: LocalBlobHostUploadOptions,
  ): Promise<Document<BlobMeta> | undefined>
  /** Open a native save dialog and write the blob to the chosen path. */
  pickAndSave(
    options: LocalBlobSaveOptions,
  ): Promise<LocalBlobSavedFile | undefined>
  /** Forget a picked reference. Idempotent. */
  release(token: string): Promise<void> | void
  /**
   * URL the host serves the picked bytes from. Defaults to
   * `/_hestia/local/<token>`; hosts that mount the handler elsewhere override
   * this.
   */
  url?(token: string): string
}

export interface UploadOptions {
  key?: string
  contentType?: string
  overwrite?: boolean
  /** Preferred block size in bytes; the server may override it. */
  blockSize?: number
  /** Files at or below this size use the direct single-shot upload. */
  threshold?: number
  /** Initial max in-flight chunk concurrency (default 4, AIMD-adjustable). */
  concurrency?: number
  /** Per-chunk retry count (default 3). */
  retries?: number
  onProgress?: (info: UploadProgressInfo) => void
  /** Aborts/cancels the upload (best-effort server session abort). */
  signal?: AbortSignal
  /** Force the resumable/staged protocol even for small files. */
  forceStaged?: boolean
}

/**
 * Serialisable subset of UploadOptions worth keeping across a restart. Call-
 * backs and AbortSignals are dropped; `key` is carried by the snapshot itself.
 */
export interface UploadOptionsSnapshot {
  contentType?: string
  overwrite?: boolean
  threshold?: number
  concurrency?: number
  retries?: number
  forceStaged?: boolean
}

/**
 * Serializable snapshot of an in-flight upload, used by the persistence
 * layer so an interrupted upload can be restored and resumed later. The
 * `file` reference is only preserved by structured-clone capable adapters
 * (e.g. IndexedDBPersistence); JSON-based adapters drop it, in which case
 * the caller must supply the same File again when resuming.
 */
export interface UploadJobSnapshot {
  id: string
  key: string
  name: string
  size: number
  type: string
  file?: File
  sessionId: string | null
  blockSize: number
  blockHashes: string[]
  fingerprint: string
  uploadedBytes: number
  status: UploadStatus
  error: string | null
  /**
   * Caller options captured when the upload began. Restoring them keeps a
   * resumed upload faithful — notably `overwrite`, which decides whether an
   * existing key may be replaced when the session has to start over.
   */
  options?: UploadOptionsSnapshot
}

export interface UploadJobsState {
  jobs: Record<string, UploadJobSnapshot>
}

/** Minimal persistence abstraction the upload engine writes snapshots to. */
export interface UploadPersistence {
  save(snapshot: UploadJobSnapshot): Promise<void> | void
  load(): Promise<UploadJobSnapshot[]> | UploadJobSnapshot[]
  remove(id: string): Promise<void> | void
}

export interface UploadQueueOptions {
  /** Maximum concurrently running uploads (default 3). */
  maxConcurrent?: number
  persistence?: UploadPersistence
  /**
   * Called for a persisted snapshot that cannot be restored because it has no
   * File and the supplied file provider returned undefined. The snapshot stays
   * in persistence so a later provider can still recover it.
   */
  onUnrestorable?: (snapshot: UploadJobSnapshot) => void
}
