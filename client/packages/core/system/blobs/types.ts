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
}

export type BlobDocument = Document<BlobMeta>

export interface ListBlobsRequest {
  prefix?: string
  limit?: number
}

export interface CreateNamespaceRequest {
  display_name?: string
  ns: string
  custom?: Record<string, string>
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

/** Progress reported by a local (native-host) blob transfer. */
export interface LocalBlobProgress {
  /** Bytes transferred so far. */
  sent: number
  /** Total bytes, or 0 when the host cannot know it up front. */
  total: number
  /** `sent / total` in [0, 1]; 0 when the total is unknown. */
  percent: number
  /** File this frame belongs to (multi-file transfers). */
  name?: string
  /** 0-based index within a multi-file transfer. */
  index?: number
  /** Number of files in the transfer, when more than one. */
  count?: number
  /**
   * Aggregate progress across every file in a multi-file transfer, in [0, 1].
   * Equals `percent` for a single file.
   */
  overallPercent?: number
}

/** A native-dialog filter, e.g. displayName "Images", pattern "*.png;*.jpg". */
export interface LocalBlobFilter {
  displayName: string
  pattern: string
}

export interface LocalBlobPickOptions {
  /** Native dialog title. */
  title?: string
  /** Native dialog filters. */
  filters?: LocalBlobFilter[]
}

export interface LocalBlobUploadOptions extends LocalBlobPickOptions {
  /** Destination namespace. */
  ns: string
  /** Destination key. Defaults to the picked file's name when omitted. */
  key?: string
  /** Overrides the detected content type. */
  contentType?: string
  overwrite?: boolean
  onProgress?: (progress: LocalBlobProgress) => void
  /** Cancels the transfer; the host aborts the copy. */
  signal?: AbortSignal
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

/** One file selected by a multi-file native picker. */
export interface LocalBlobUploadItem {
  token: string
  name: string
  size: number
  contentType: string
}

export interface LocalBlobUploadManyOptions extends LocalBlobPickOptions {
  /** Destination namespace. */
  ns: string
  /**
   * Destination key for each file. Defaults to the file name. Supply this to
   * avoid collisions when two picked files share a name.
   */
  keyFor?: (file: LocalBlobUploadItem, index: number) => string
  /** Overrides every detected content type when set. */
  contentType?: string
  overwrite?: boolean
  onProgress?: (progress: LocalBlobProgress) => void
  /** Cancels every in-flight upload in the batch. */
  signal?: AbortSignal
}

export interface LocalBlobUploadResult {
  name: string
  key: string
  /** Set when the file uploaded successfully. */
  document?: Document<BlobMeta>
  /** Set when this file failed; other files in the batch still complete. */
  error?: { code: string; message: string }
}

export interface LocalBlobBatchResult {
  files: LocalBlobUploadResult[]
  /** True when the user dismissed the picker; aborting via `signal` rejects. */
  cancelled: boolean
}

/**
 * Native-dialog blob transfer, implemented by the host (e.g. Wails).
 *
 * Bytes never cross into JavaScript: the host opens the file the user picked
 * (or the destination they chose), copies it itself, and reports progress and
 * cancellation over its own channel. The SDK depends only on this interface,
 * so hosts can implement it without adding a runtime dependency to the SDK.
 */
export interface LocalBlobCapability {
  /**
   * Open a native picker and copy the selected file into the blob store.
   * Resolves to the stored blob metadata, or `undefined` if the user cancels.
   */
  pickAndUpload(
    options: LocalBlobUploadOptions,
  ): Promise<Document<BlobMeta> | undefined>
  /**
   * Open a native picker with multi-selection and upload every selected file.
   * Failures are reported per file rather than aborting the whole batch.
   */
  pickAndUploadMany(
    options: LocalBlobUploadManyOptions,
  ): Promise<LocalBlobBatchResult>
  /**
   * Open a native save dialog and write the blob to the chosen path.
   * Resolves to the saved file, or `undefined` if the user cancels.
   */
  pickAndSave(
    options: LocalBlobSaveOptions,
  ): Promise<LocalBlobSavedFile | undefined>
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
}
