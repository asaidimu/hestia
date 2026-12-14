import type { QueryDSL, QueryFilter } from "@asaidimu/query";
import type { SimplePersistence } from "@asaidimu/utils-persistence";
import { ReactiveDataStore } from "@asaidimu/utils-store";
import { type Transport } from "../../core/client";
import { createPagedController } from "../../core/pager";
import { strippedData } from "../../core/document";
import type { Document, Page, PagedData, StoreEvent } from "../../core/types";
import type { DocumentStore } from "../../core/types";
import type {
    BatchFileProgress,
    BatchProgress,
    BlobDocument,
    BlobMeta,
    BlobPickOptions,
    BlobProgressContext,
    BlobSlice,
    BlobSource,
    BlobUploadOptions,
    BlobUploadResult,
    CompactResult,
    CreateNamespaceRequest,
    ListBlobsRequest,
    LocalBlobCapability,
    LocalBlobProgress,
    LocalBlobSaveOptions,
    LocalBlobSavedFile,
    NamespaceInfo,
    NamespaceStats,
    NamespaceVerifyReport,
    PickAndUploadOptions,
    UploadBeginResult,
    UploadFile,
    UploadJobSnapshot,
    UploadJobsState,
    UploadOptions,
    UploadOptionsSnapshot,
    UploadPersistence,
    UploadProgressResult,
    UploadQueueOptions,
    UploadStatus,
} from "./types";
import {
    asSourceArray,
    defaultBlobKey,
    isLocalBlobReference,
    localBlobReference,
    pickWebSources,
    releaseBlobSource,
    saveBlobToDisk,
    toBlobSource,
} from "./source";

// Re-export sha256Hex so existing consumers of `./store` keep working.
import { sha256Hex } from "../../utils/crypto";

// ── Tunables (mirror examples/staging client) ────────────────────────────────
const DEFAULT_BLOCK_SIZE = 8 << 20; // 8 MiB (GOOD_BLOCK_SIZE)
const DEFAULT_DIRECT_THRESHOLD = 16 << 20; // 16 MiB
const DEFAULT_CONCURRENCY = 4;
const DEFAULT_RETRIES = 3;
const MAX_CONCURRENCY = 6;
const MIN_CONCURRENCY = 1;
const AIMD_SUCCESS_STREAK = 3;
const AIMD_BACKOFF_COOLDOWN_MS = 2500;
const EWMA_ALPHA = 0.3;
const RETRY_DELAY_MS = 1500;
const INITIAL_THROUGHPUT_BPS = 256 * 1024;
const RENDER_THROTTLE_MS = 80;

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function isBlobValue(value: unknown): value is Blob {
  return typeof Blob !== "undefined" && value instanceof Blob;
}

/** Materialise one chunk as a Blob for the transport payload. */
async function sliceAsBlob(slice: BlobSlice): Promise<Blob> {
  if (isBlobValue(slice)) return slice;
  return new Blob([await slice.arrayBuffer()], { type: slice.type });
}

/** Slice a source, tolerating runtimes that omit `slice` from `File` types. */
function sliceUploadFile(file: UploadFile, start: number, end: number): BlobSlice {
  const slicer = file.slice;
  if (typeof slicer !== "function") {
    const err = new Error(
      `${file.name || "file"} cannot be sliced for a resumable upload`,
    ) as Error & { code: string };
    err.code = "SLICE_UNAVAILABLE";
    throw err;
  }
  return slicer.call(file, start, end);
}

function isLegacyUploadProps(
  value: unknown,
): value is { file: BlobSource | Blob; options?: BlobUploadOptions } {
  return (
    !!value &&
    typeof value === "object" &&
    !Array.isArray(value) &&
    "file" in value &&
    !isBlobValue(value)
  );
}

function errorInfo(err: unknown): { code: string; message: string } {
  const candidate = err as { code?: unknown; message?: unknown } | null;
  return {
    code: typeof candidate?.code === "string" ? candidate.code : "BLOB_UPLOAD_FAILED",
    message:
      typeof candidate?.message === "string" ? candidate.message : String(err),
  };
}

function cancelledError(): Error {
  const err = new Error("blob upload cancelled") as Error & { code: string };
  err.code = "CANCELLED";
  return err;
}

/**
 * The storage engine refuses blobs with no chunks, so an empty file cannot be
 * stored. Fail before dispatching instead of surfacing a server-side internal
 * error (see #blob-20261029-005).
 */
function emptyBlobError(): Error {
  const err = new Error(
    "zero-byte blobs are not supported by the storage engine",
  ) as Error & { code: string };
  err.code = "ZERO_BYTE_BLOB_INVALID";
  return err;
}

function genId(): string {
  if (typeof crypto !== "undefined" && "randomUUID" in crypto) {
    return crypto.randomUUID();
  }
  return "upload_" + Date.now() + "_" + Math.random().toString(36).slice(2);
}

/** Capture the serialisable upload options for a persisted snapshot. */
function snapshotOptions(options: UploadOptions): UploadOptionsSnapshot {
  const snap: UploadOptionsSnapshot = {};
  if (options.contentType !== undefined) snap.contentType = options.contentType;
  if (options.overwrite !== undefined) snap.overwrite = options.overwrite;
  if (options.threshold !== undefined) snap.threshold = options.threshold;
  if (options.concurrency !== undefined) snap.concurrency = options.concurrency;
  if (options.retries !== undefined) snap.retries = options.retries;
  if (options.forceStaged !== undefined) snap.forceStaged = options.forceStaged;
  return snap;
}

// getMissingRanges turns the server's received ranges into the gaps that
// still need uploading (same contract as the prototype client).
export function getMissingRanges(
  ranges: { start: number; end: number }[],
  fileSize: number,
): { start: number; end: number }[] {
  const missing: { start: number; end: number }[] = [];
  let expected = 0;
  for (const r of ranges) {
    if (r.start > expected) missing.push({ start: expected, end: r.start });
    if (r.end > expected) expected = r.end;
  }
  if (expected < fileSize) missing.push({ start: expected, end: fileSize });
  return missing;
}

// createChunkCursor walks missing ranges, yielding blockSize-aligned slices
// (faithful port of the prototype's chunk cursor).
function createChunkCursor(
  missingRanges: { start: number; end: number }[],
  blockSize: number,
): {
  hasMore: () => boolean;
  next: () => { start: number; end: number } | null;
} {
  let ri = 0;
  let pos = missingRanges.length ? missingRanges[0]!.start : 0;
  function advance() {
    while (ri < missingRanges.length && pos >= missingRanges[ri]!.end) {
      ri++;
      if (ri < missingRanges.length) pos = missingRanges[ri]!.start;
    }
  }
  return {
    hasMore() {
      advance();
      return ri < missingRanges.length;
    },
    next() {
      advance();
      if (ri >= missingRanges.length) return null;
      const end = Math.min(pos + blockSize, missingRanges[ri]!.end);
      const range = { start: pos, end };
      pos = end;
      return range;
    },
  };
}

// AimdController adjusts the in-flight chunk window AIMD-style and keeps an
// EWMA throughput estimate (faithful port of the prototype's net controller).
export class AimdController {
  maxConcurrency: number;
  consecutiveSuccesses = 0;
  lastBackoff = 0;
  throughputEstimate: number;

  constructor(maxConcurrency: number, initialThroughput = INITIAL_THROUGHPUT_BPS) {
    this.maxConcurrency = maxConcurrency;
    this.throughputEstimate = initialThroughput;
  }

  estThroughput(): number {
    return this.throughputEstimate;
  }

  recordThroughput(bps: number): void {
    this.throughputEstimate =
      this.throughputEstimate * (1 - EWMA_ALPHA) + bps * EWMA_ALPHA;
  }

  recordSuccess(): void {
    this.consecutiveSuccesses++;
    if (this.consecutiveSuccesses >= AIMD_SUCCESS_STREAK) {
      this.consecutiveSuccesses = 0;
      this.maxConcurrency = Math.min(MAX_CONCURRENCY, this.maxConcurrency + 1);
    }
  }

  recordFailure(): void {
    const now = Date.now();
    if (now - this.lastBackoff < AIMD_BACKOFF_COOLDOWN_MS) return;
    this.lastBackoff = now;
    this.consecutiveSuccesses = 0;
    this.maxConcurrency = Math.max(MIN_CONCURRENCY, Math.floor(this.maxConcurrency / 2));
  }
}

/**
 * UploadJobStore adapts a `SimplePersistence<UploadJobsState>` into the
 * engine's `UploadPersistence` interface. Snapshots are stored keyed by
 * upload id; the backing store is optional and defaults to memory-only
 * (uploads are not resumed across sessions when omitted).
 */
export class UploadJobStore implements UploadPersistence {
  private state: UploadJobsState = { jobs: {} };
  private readonly instanceId = genId();
  private readonly ready: Promise<void>;

  constructor(private readonly backing?: SimplePersistence<UploadJobsState>) {
    this.ready = this.hydrate();
  }

  private async hydrate(): Promise<void> {
    if (!this.backing) return;
    const existing = await this.backing.get();
    if (existing) this.state = existing;
  }

  async save(snapshot: UploadJobSnapshot): Promise<void> {
    await this.ready;
    this.state = { jobs: { ...this.state.jobs, [snapshot.id]: snapshot } };
    await this.backing?.set(this.instanceId, this.state);
  }

  async load(): Promise<UploadJobSnapshot[]> {
    await this.ready;
    if (this.backing) {
      const existing = await this.backing.get();
      if (existing) this.state = existing;
    }
    return Object.values(this.state.jobs);
  }

  async remove(id: string): Promise<void> {
    await this.ready;
    const jobs = { ...this.state.jobs };
    delete jobs[id];
    this.state = { jobs };
    await this.backing?.set(this.instanceId, this.state);
  }
}

/** The staged-upload transport methods ResumableUpload drives. */
export interface UploadTransport {
  beginUpload(props: {
    key: string;
    size: number;
    contentType?: string;
    blockSize?: number;
    overwrite?: boolean;
  }): Promise<UploadBeginResult>;
  uploadChunk(props: {
    sessionId: string;
    offset: number;
    data: Blob;
    sha256?: string;
    signal?: AbortSignal;
  }): Promise<number>;
  completeUpload(props: { sessionId: string; overwrite?: boolean }): Promise<Document<BlobMeta> | undefined>;
  progress(sessionId: string): Promise<UploadProgressResult>;
  abort(sessionId: string): Promise<void>;
}

type ChunkResult = { success: boolean; aborted: boolean; error?: unknown };
type PoolResult = { paused: boolean; cancelled: boolean };

/**
 * ResumableUpload drives one staged blob upload end-to-end: streaming
 * pre-hash, session begin, missing-range resume, AIMD-bounded worker pool,
 * and completion. It is a faithful port of the prototype's job object.
 *
 * Lifecycle is explicit: construct in "queued", call `start()` to begin;
 * `pause()`/`resume()`/`cancel()`/`retry()` control it from there.
 *
 * `done` resolves when the *current attempt* reaches a terminal state
 * (completed → document, cancelled → undefined, error → rejection). It is a
 * getter over the live attempt, so after `retry()`/`resume()` from an error,
 * re-awaiting `done` yields the outcome of the new attempt instead of the
 * stale rejected promise.
 */
export class ResumableUpload {
  readonly id: string;
  status: UploadStatus = "queued";
  blockSize = 0;
  sessionId: string | null = null;
  uploaded = 0;
  hashed = 0;
  hashTotal = 0;
  bytesPerSecond = 0;
  etaSeconds = 0;
  fingerprint = "";
  error: Error | null = null;

  /** Internal hook (set by UploadQueue) fired on every status change. */
  onStatusChange?: (status: UploadStatus) => void;

  /**
   * Promise for the current attempt. Re-read after `retry()`/`resume()` to
   * await the restarted attempt rather than the settled one from before.
   */
  get done(): Promise<Document<BlobMeta> | undefined> {
    return this.attempt;
  }

  readonly total: number;
  private readonly key: string;
  private readonly file: UploadFile;
  private readonly options: UploadOptions;
  private readonly transport: UploadTransport;
  private readonly persistence?: UploadPersistence;
  private readonly aimd: AimdController;

  private blockHashes: string[] = [];
  private pauseRequested = false;
  private cancelRequested = false;
  private abortControllers = new Set<AbortController>();
  private running = false;
  private lastProgressTime = 0;
  private lastProgressBytes = 0;
  private speedSamples: number[] = [];
  private lastReportAt = 0;
  private attempt!: Promise<Document<BlobMeta> | undefined>;
  private resolveDone!: (doc: Document<BlobMeta> | undefined) => void;
  private rejectDone!: (err: Error) => void;

  constructor(
    transport: UploadTransport,
    file: UploadFile,
    key: string,
    options: UploadOptions,
    persistence?: UploadPersistence,
    resumeFrom?: UploadJobSnapshot,
  ) {
    this.transport = transport;
    this.file = file;
    this.key = key;
    this.options = options;
    this.persistence = persistence;
    this.id = resumeFrom?.id ?? genId();
    this.total = resumeFrom?.size ?? file.size;
    this.blockSize = resumeFrom?.blockSize ?? 0;
    this.sessionId = resumeFrom?.sessionId ?? null;
    this.blockHashes = resumeFrom?.blockHashes ?? [];
    this.fingerprint = resumeFrom?.fingerprint ?? "";
    this.uploaded = resumeFrom?.uploadedBytes ?? 0;
    this.status = resumeFrom ? "paused" : "queued";
    this.aimd = new AimdController(Math.max(1, options.concurrency ?? DEFAULT_CONCURRENCY));
    this.newAttempt();
    if (options.signal) {
      if (options.signal.aborted) {
        queueMicrotask(() => void this.cancel());
      } else {
        options.signal.addEventListener("abort", () => void this.cancel(), { once: true });
      }
    }
  }

  private newAttempt(): void {
    this.attempt = new Promise<Document<BlobMeta> | undefined>((res, rej) => {
      this.resolveDone = res;
      this.rejectDone = rej;
    });
  }

  start(): void {
    if (this.status !== "queued") return;
    this.pauseRequested = false;
    this.cancelRequested = false;
    void this.run();
  }

  resume(): void {
    if (this.status !== "paused" && this.status !== "error") return;
    if (this.status === "error") this.newAttempt();
    this.error = null;
    this.pauseRequested = false;
    this.cancelRequested = false;
    void this.run();
  }

  retry(): void {
    this.resume();
  }

  pause(): void {
    if (this.status === "completed" || this.status === "cancelled") return;
    this.pauseRequested = true;
    for (const ac of this.abortControllers) ac.abort();
    if (!this.running) {
      this.setStatus("paused");
      this.report();
      void this.persist();
    }
  }

  async cancel(): Promise<void> {
    if (this.status === "completed" || this.status === "cancelled") return;
    this.cancelRequested = true;
    for (const ac of this.abortControllers) ac.abort();
    if (this.sessionId) {
      try {
        await this.transport.abort(this.sessionId);
      } catch {
        // best-effort cleanup
      }
    }
    await this.persistence?.remove(this.id);
    if (!this.running) {
      this.setStatus("cancelled");
      this.report();
      this.resolveDone(undefined);
    }
    // If running, the run() loop observes cancelRequested and finalizes.
  }

  // ── Orchestrator (port of the prototype's runJob) ─────────────────────────

  private async run(): Promise<void> {
    if (this.running || this.status === "completed" || this.status === "cancelled") return;
    this.running = true;
    try {
      if (this.blockSize === 0) {
        this.blockSize = this.chooseBlockSize();
        await this.persist();
      }

      if (!this.sessionId) {
        const begun = await this.transport.beginUpload({
          key: this.key,
          size: this.total,
          contentType: this.options.contentType || this.file.type,
          blockSize: this.blockSize,
          overwrite: this.options.overwrite,
        });
        this.sessionId = begun.session_id;
        if (this.blockHashes.length === 0 && begun.block_size > 0) {
          this.blockSize = begun.block_size;
        }
        await this.persist();
      }
      if (this.pauseRequested) {
        this.setStatus("paused");
        await this.persist();
        return;
      }

      if (this.blockHashes.length === 0 && this.blockSize > 0) {
        this.setStatus("hashing");
        await this.hashBlocks();
      }
      if (this.pauseRequested) {
        this.setStatus("paused");
        await this.persist();
        return;
      }
      if (this.cancelRequested) {
        this.finishCancelled();
        return;
      }

      this.setStatus("uploading");
      while (!this.cancelRequested) {
        if (this.pauseRequested) break;
        if (!this.sessionId) throw new Error("upload session missing");
        const prog = await this.transport.progress(this.sessionId);
        this.uploaded = prog.total;
        this.report();
        if (this.uploaded >= this.total) break;

        const missing = getMissingRanges(prog.ranges ?? [], this.total);
        if (missing.length === 0) break;

        const result = await this.runUploadPool(missing);
        if (result.cancelled) break;
        if (result.paused) {
          this.setStatus("paused");
          this.report();
          await this.persist();
          return;
        }
      }

      if (this.cancelRequested) {
        this.finishCancelled();
        return;
      }

      if (!this.sessionId) throw new Error("upload session missing");
      this.setStatus("completing");
      this.report();
      const doc = await this.transport.completeUpload({
        sessionId: this.sessionId,
        overwrite: this.options.overwrite,
      });
      this.uploaded = this.total;
      this.setStatus("completed");
      this.report();
      await this.persistence?.remove(this.id);
      this.resolveDone(doc);
    } catch (err) {
      if (this.cancelRequested) {
        this.finishCancelled();
        return;
      }
      if (this.pauseRequested) {
        this.setStatus("paused");
        await this.persist();
        return;
      }
      this.error = err instanceof Error ? err : new Error(String(err));
      this.setStatus("error");
      this.report();
      await this.persist();
      this.rejectDone(this.error);
    } finally {
      this.running = false;
    }
  }

  // @note #blob-20261029-020 todo : done resolves undefined on cancel, and failures can surface as unhandled rejections
  // @priority medium
  // @tags #blobs #client #ergonomics
  // @author claude
  // @see #blob-20261029-019
  //
  // finishCancelled() resolves done with undefined, so Promise<Document | undefined> mixes "cancelled" with success, and callers must test for undefined with nothing telling them it means cancellation (an aborted AbortSignal would normally reject with AbortError). Conversely run() calls rejectDone on failure while UploadQueue.enqueue() never attaches a handler, so when nobody reads done a failed upload raises an unhandledrejection; after retry() the earlier rejected promise is replaced and stays unhandled.
  // Fix: reject with AbortError on cancel, and attach a no-op catch inside the class (callers that await done still see the rejection). Related signature issue: #blob-20261029-019.

  private finishCancelled(): void {
    this.setStatus("cancelled");
    this.report();
    void this.persistence?.remove(this.id);
    this.resolveDone(undefined);
  }

  private chooseBlockSize(): number {
    const preferred = this.options.blockSize ?? DEFAULT_BLOCK_SIZE;
    if (this.total <= 0) return 0;
    return Math.min(preferred, this.total);
  }

  // ── Streaming pre-hash (one block in memory at a time) ────────────────────

  private async hashBlocks(): Promise<void> {
    const blockSize = this.blockSize;
    const totalBlocks = Math.ceil(this.total / blockSize);
    this.blockHashes = new Array<string>(totalBlocks);
    this.hashTotal = this.total;
    this.hashed = 0;
    let lastYield = performance.now();

    for (let i = 0; i < totalBlocks; i++) {
      if (this.cancelRequested) throw new Error("Pre-hashing cancelled");
      while (this.pauseRequested && !this.cancelRequested) await sleep(200);
      if (this.cancelRequested) throw new Error("Pre-hashing cancelled");

      const start = i * blockSize;
      const end = Math.min(start + blockSize, this.total);
      const slice = sliceUploadFile(this.file, start, end);
      const buf = await slice.arrayBuffer();
      this.blockHashes[i] = await sha256Hex(buf);
      this.hashed = end;
      this.report();

      const now = performance.now();
      if (now - lastYield > 12) {
        await sleep(0);
        lastYield = now;
      }
    }

    const concatenated = this.blockHashes.join("");
    this.fingerprint = await sha256Hex(new TextEncoder().encode(concatenated));
    await this.persist();
  }

  // ── Upload pool (port of the prototype's runUploadPool) ───────────────────

  private runUploadPool(missing: { start: number; end: number }[]): Promise<PoolResult> {
    return new Promise((resolve) => {
      const cursor = createChunkCursor(missing, this.blockSize);
      let finished = false;
      let permanentFailure: Error | null = null;
      let sawPause = false;
      let activeWorkers = 0;

      const finishIfDone = () => {
        if (finished || activeWorkers > 0) return;
        finished = true;
        if (permanentFailure) {
          void this.failPool(permanentFailure);
          resolve({ paused: false, cancelled: false });
        } else {
          resolve({ paused: sawPause && !this.cancelRequested, cancelled: this.cancelRequested });
        }
      };

      const spawn = () => {
        activeWorkers++;
        void (async () => {
          while (true) {
            if (this.cancelRequested) break;
            if (this.pauseRequested) {
              sawPause = true;
              break;
            }
            if (permanentFailure) break;
            if (activeWorkers > this.aimd.maxConcurrency) break;
            const range = cursor.next();
            if (!range) break;
            const result = await this.uploadOneChunk(range);
            if (!result.success) {
              if (!result.aborted) {
                const detail = result.error instanceof Error ? `: ${result.error.message}` : "";
                permanentFailure = new Error(`Chunk failed at ${range.start}${detail}`);
              } else if (this.pauseRequested) sawPause = true;
              break;
            }
          }
        })().finally(() => {
          activeWorkers--;
          if (
            !this.cancelRequested &&
            !this.pauseRequested &&
            !permanentFailure &&
            activeWorkers < this.aimd.maxConcurrency &&
            cursor.hasMore()
          ) {
            spawn();
          }
          finishIfDone();
        });
      };

      const initialWorkers = Math.max(1, this.aimd.maxConcurrency);
      let spawned = 0;
      for (let i = 0; i < initialWorkers && cursor.hasMore(); i++) {
        spawn();
        spawned++;
      }
      if (spawned === 0) finishIfDone();
    });
  }

  private failPool(err: Error): void {
    if (this.status === "completed" || this.status === "cancelled") return;
    this.error = err;
    this.setStatus("error");
    this.report();
    void this.persist();
    this.rejectDone(this.error);
  }

  private async uploadOneChunk(range: { start: number; end: number }): Promise<ChunkResult> {
    const chunk = await sliceAsBlob(sliceUploadFile(this.file, range.start, range.end));
    if (this.cancelRequested || this.pauseRequested) return { success: false, aborted: true };

    const blockIndex = Math.floor(range.start / this.blockSize);
    const chunkHash = this.blockHashes[blockIndex];
    const maxRetries = Math.max(0, this.options.retries ?? DEFAULT_RETRIES);
    const chunkBytes = range.end - range.start;
    let lastError: unknown;

    for (let attempt = 1; attempt <= maxRetries + 1; attempt++) {
      if (this.cancelRequested || this.pauseRequested) return { success: false, aborted: true };

      const ac = new AbortController();
      this.abortControllers.add(ac);
      const estBps = Math.max(this.aimd.estThroughput(), 32 * 1024);
      const timeoutMs = Math.max(6000, (chunkBytes / estBps) * 1000 * 3);
      const timeoutId = setTimeout(() => ac.abort(), timeoutMs);

      const t0 = performance.now();
      try {
        if (!this.sessionId) throw new Error("upload session missing");
        const total = await this.transport.uploadChunk({
          sessionId: this.sessionId,
          offset: range.start,
          data: chunk,
          sha256: chunkHash,
          signal: ac.signal,
        });
        clearTimeout(timeoutId);
        this.abortControllers.delete(ac);
        const elapsed = (performance.now() - t0) / 1000;
        this.aimd.recordSuccess();
        this.onChunkUploaded(chunkBytes, elapsed, total);
        return { success: true, aborted: false };
      } catch (err) {
        clearTimeout(timeoutId);
        this.abortControllers.delete(ac);
        if (this.cancelRequested) return { success: false, aborted: true };
        if (this.pauseRequested && err instanceof DOMException && err.name === "AbortError") {
          return { success: false, aborted: true };
        }
        lastError = err;
        this.aimd.recordFailure();
        if (attempt <= maxRetries) {
          await sleep(RETRY_DELAY_MS * Math.pow(2, attempt - 1));
        }
      }
    }
    return { success: false, aborted: false, error: lastError };
  }

  private onChunkUploaded(bytes: number, elapsedSec: number, serverTotal: number): void {
    if (elapsedSec > 0.05) {
      this.aimd.recordThroughput(bytes / elapsedSec);
    }
    this.uploaded = serverTotal;

    const now = Date.now();
    if (!this.lastProgressTime) {
      this.lastProgressTime = now;
      this.lastProgressBytes = serverTotal;
    } else if (now - this.lastProgressTime > 1000) {
      const deltaBytes = serverTotal - this.lastProgressBytes;
      const deltaSec = (now - this.lastProgressTime) / 1000;
      if (deltaSec > 0) {
        const speed = deltaBytes / deltaSec;
        this.speedSamples.push(speed);
        if (this.speedSamples.length > 5) this.speedSamples.shift();
      }
      this.lastProgressTime = now;
      this.lastProgressBytes = serverTotal;
    }

    const avg =
      this.speedSamples.length > 0
        ? this.speedSamples.reduce((a, b) => a + b, 0) / this.speedSamples.length
        : 0;
    this.bytesPerSecond = avg;
    const remaining = this.total - this.uploaded;
    this.etaSeconds = avg > 0 && remaining > 0 ? remaining / avg : 0;
    this.report();
  }

  // ── Progress reporting & persistence ──────────────────────────────────────

  private report(): void {
    const now = performance.now();
    const force = this.status !== "uploading";
    if (!force && now - this.lastReportAt < RENDER_THROTTLE_MS) return;
    this.lastReportAt = now;

    const phase = this.status === "hashing" ? "hash" : "upload";
    const percent =
      phase === "hash"
        ? this.hashTotal > 0
          ? this.hashed / this.hashTotal
          : 0
        : this.total > 0
          ? this.uploaded / this.total
          : 1;
    this.options.onProgress?.({
      phase,
      hashed: this.hashed,
      hashTotal: this.hashTotal,
      uploaded: this.uploaded,
      total: this.total,
      percent: Math.min(1, percent),
      bytesPerSecond: this.bytesPerSecond,
      etaSeconds: this.etaSeconds,
      fingerprint: this.fingerprint || undefined,
    });
  }

  private snapshot(): UploadJobSnapshot {
    return {
      id: this.id,
      key: this.key,
      name: this.file.name,
      size: this.total,
      type: this.file.type,
      file: isBlobValue(this.file) ? (this.file as unknown as File) : undefined,
      sessionId: this.sessionId,
      blockSize: this.blockSize,
      blockHashes: this.blockHashes,
      fingerprint: this.fingerprint,
      uploadedBytes: this.uploaded,
      status: this.status,
      error: this.error ? this.error.message : null,
      options: snapshotOptions(this.options),
    };
  }

  private async persist(): Promise<void> {
    if (!this.persistence) return;
    try {
      await this.persistence.save(this.snapshot());
    } catch {
      // best-effort
    }
  }

  private setStatus(s: UploadStatus): void {
    if (this.status === s) return;
    this.status = s;
    this.onStatusChange?.(s);
  }
}

/**
 * UploadQueue schedules multiple ResumableUploads with a concurrency cap,
 * mirroring the prototype's job queue (MAX_CONCURRENT_JOBS = 3).
 */
export class UploadQueue {
  private jobs = new Map<string, ResumableUpload>();
  private queue: string[] = [];
  private active = 0;
  private runningJobs = new WeakSet<ResumableUpload>();
  private readonly maxConcurrent: number;
  private readonly persistence?: UploadPersistence;
  private readonly onUnrestorable?: (snapshot: UploadJobSnapshot) => void;
  private readonly transport: UploadTransport;
  // private readonly _ns: string;

  constructor(
    transport: UploadTransport,
    _ns: string,
    options: UploadQueueOptions = {},
  ) {
    this.transport = transport;
    // this._ns = ns;
    this.maxConcurrent = Math.max(1, options.maxConcurrent ?? 3);
    this.persistence = options.persistence;
    this.onUnrestorable = options.onUnrestorable;
  }

  enqueue(file: UploadFile, options: UploadOptions): ResumableUpload {
    const key = options.key as string;
    if (!key) throw new Error("options.key is required for blob upload");
    const upload = new ResumableUpload(this.transport, file, key, options, this.persistence);
    this.wire(upload);
    this.jobs.set(upload.id, upload);
    this.queue.push(upload.id);
    this.pump();
    return upload;
  }

  /**
   * Install the queue's concurrency bookkeeping on an upload. Shared by
   * enqueue() and restore paths so a resumed restored job occupies a slot
   * exactly like a freshly enqueued one.
   */
  private wire(upload: ResumableUpload): void {
    upload.onStatusChange = (s) => {
      if (s === "queued") return;
      const running = s === "hashing" || s === "uploading" || s === "completing";
      const suspended = s === "paused" || s === "completed" || s === "error" || s === "cancelled";
      if (running && !this.runningJobs.has(upload)) {
        this.runningJobs.add(upload);
        this.active++;
        this.pump();
      } else if (suspended && this.runningJobs.has(upload)) {
        this.runningJobs.delete(upload);
        this.active = Math.max(0, this.active - 1);
        this.pump();
      }
      if (s === "cancelled" || s === "completed") {
        const idx = this.queue.indexOf(upload.id);
        if (idx !== -1) this.queue.splice(idx, 1);
      }
    };
  }

  private pump(): void {
    while (this.active < this.maxConcurrent && this.queue.length > 0) {
      const id = this.queue.shift();
      if (!id) continue;
      const upload = this.jobs.get(id);
      if (!upload || this.runningJobs.has(upload)) continue;
      const resumable = upload.status === "paused" || upload.status === "error";
      if (upload.status !== "queued" && !resumable) continue;
      this.runningJobs.add(upload);
      this.active++;
      if (resumable) upload.resume();
      else upload.start();
    }
  }

  // @note #blob-20261029-017 issue : UploadQueue.restore() is a stub that always returns an empty array
  // @status resolved
  // @priority medium
  // @tags #blobs #client #ergonomics
  // @author claude
  // @see #blob-20261029-016
  //
  // restore() read the persistence, discarded the result and returned []. Only
  // restoreAsync() worked, and restored jobs were added to jobs without the
  // onStatusChange hook that enqueue() installs, so resuming one bypassed the
  // maxConcurrent accounting. Snapshots with no File and no provider result
  // were skipped silently and stayed in persistence forever.
  //
  // Resolved 2026-12-14: restore() now works for synchronous persistence and
  // throws a clear error telling callers to use restoreAsync() when load()
  // returns a Promise. Both paths share adopt() and wire(), so a restored job
  // is registered paused with the same status hook as enqueue(). Snapshots
  // that cannot be rebuilt are reported through the new
  // UploadQueueOptions.onUnrestorable callback and left in persistence so a
  // later provider can recover them. Covered by the "restore" tests in
  // blobs.test.ts.

  /**
   * Reconstruct uploads from persisted snapshots, paused and ready to resume.
   *
   * Requires a synchronous `persistence.load()`; Promise-based adapters must
   * use {@link restoreAsync}. Each restored job gets the same status wiring as
   * an enqueued one so resuming it honours the queue's concurrency cap.
   */
  restore(fileProvider?: (snapshot: UploadJobSnapshot) => File | undefined): ResumableUpload[] {
    if (!this.persistence) return [];
    const snapshots = this.persistence.load();
    if (snapshots instanceof Promise) {
      throw new Error(
        "UploadQueue.restore() requires a synchronous persistence.load(); use restoreAsync() for Promise-based adapters",
      );
    }
    return this.adopt(snapshots, fileProvider);
  }

  // @note #blob-20261029-016 issue : Restored uploads lose overwrite and other options, and can be discarded at completion
  // @status resolved
  // @priority high
  // @tags #blobs #client #data-loss
  // @author claude
  // @see #blob-20261029-002
  // @see #blob-20261029-017
  //
  // restoreAsync rebuilt each job with options { key, contentType: snap.type, overwrite: false }. UploadJobSnapshot persisted neither overwrite, nor a caller's contentType override, nor anything else from UploadOptions. An upload started with overwrite: true and then resumed completed with overwrite: false; if the key existed the server answered ALREADY_EXISTS, which used to abort the session and discard everything uploaded (#blob-20261029-002).
  // Resolved: snapshots now carry an UploadOptionsSnapshot (contentType, overwrite, threshold, concurrency, retries, forceStaged), and restoreAsync(fileProvider?, optionOverrides?) restores it with per-job overrides. Older snapshots still fall back to { contentType: snap.type, overwrite: false }. Covered by "restores serialised upload options for a renewed session" in blobs.test.ts.

  /**
   * Rebuild queued uploads from persisted snapshots. Serialisable options
   * captured at begin (overwrite, content type, thresholds) are restored so a
   * resumed upload behaves like the original one; `optionOverrides` can layer
   * caller decisions per job (for example forcing overwrite on retry).
   */
  async restoreAsync(
    fileProvider?: (snapshot: UploadJobSnapshot) => File | undefined,
    optionOverrides?: (
      snapshot: UploadJobSnapshot,
    ) => Partial<UploadOptions> | undefined,
  ): Promise<ResumableUpload[]> {
    if (!this.persistence) return [];
    const snapshots = await this.persistence.load();
    return this.adopt(snapshots, fileProvider, optionOverrides);
  }

  /** Shared snapshot → paused job reconstruction for restore/restoreAsync. */
  private adopt(
    snapshots: UploadJobSnapshot[],
    fileProvider?: (snapshot: UploadJobSnapshot) => File | undefined,
    optionOverrides?: (
      snapshot: UploadJobSnapshot,
    ) => Partial<UploadOptions> | undefined,
  ): ResumableUpload[] {
    const restored: ResumableUpload[] = [];
    for (const snap of snapshots) {
      const file = snap.file ?? fileProvider?.(snap);
      if (!file) {
        this.onUnrestorable?.(snap);
        continue;
      }
      const saved = snap.options ?? {};
      const options: UploadOptions = {
        ...saved,
        ...optionOverrides?.(snap),
        key: snap.key,
        // Snapshots written before options were persisted have only the
        // file type; keep it so a renewed session is not started typeless.
        contentType: saved.contentType ?? snap.type,
        overwrite: saved.overwrite ?? false,
      };
      const upload = new ResumableUpload(
        this.transport,
        file,
        snap.key,
        options,
        this.persistence,
        snap,
      );
      this.wire(upload);
      this.jobs.set(upload.id, upload);
      restored.push(upload);
    }
    return restored;
  }

  pause(id: string): void {
    const upload = this.jobs.get(id);
    if (!upload) return;
    if (upload.status === "queued") {
      const idx = this.queue.indexOf(id);
      if (idx !== -1) this.queue.splice(idx, 1);
    }
    upload.pause();
  }

  resume(id: string): void {
    const upload = this.jobs.get(id);
    if (!upload) return;
    if (upload.status !== "paused" && upload.status !== "error") return;
    if (!this.queue.includes(id)) this.queue.push(id);
    this.pump();
  }

  retry(id: string): void {
    this.resume(id);
  }

  async cancel(id: string): Promise<void> {
    const upload = this.jobs.get(id);
    if (!upload) return;
    const idx = this.queue.indexOf(id);
    if (idx !== -1) this.queue.splice(idx, 1);
    await upload.cancel();
  }

  pauseAll(): void {
    for (const [id, upload] of this.jobs) {
      if (upload.status === "queued") {
        const idx = this.queue.indexOf(id);
        if (idx !== -1) this.queue.splice(idx, 1);
      }
      if (upload.status === "uploading" || upload.status === "hashing" || upload.status === "queued") {
        upload.pause();
      }
    }
  }

  resumeAll(): void {
    for (const upload of this.jobs.values()) {
      if (upload.status === "paused" || upload.status === "error") this.resume(upload.id);
    }
  }

  clearCompleted(): void {
    for (const [id, upload] of Array.from(this.jobs)) {
      if (upload.status === "completed" || upload.status === "cancelled") {
        this.jobs.delete(id);
      }
    }
  }

  all(): ResumableUpload[] {
    return Array.from(this.jobs.values());
  }

  summary(): {
    active: number;
    paused: number;
    done: number;
    cancelled: number;
    failed: number;
    totalBytes: number;
    uploadedBytes: number;
    bytesPerSecond: number;
    etaSeconds: number;
  } {
    const active = this.all().filter((j) =>
      ["uploading", "hashing", "queued", "completing"].includes(j.status),
    );
    const paused = this.all().filter((j) => j.status === "paused");
    const done = this.all().filter((j) => j.status === "completed");
    const cancelled = this.all().filter((j) => j.status === "cancelled");
    const failed = this.all().filter((j) => j.status === "error");

    let totalBytes = 0;
    let uploadedBytes = 0;
    let speedSum = 0;
    for (const j of active) {
      totalBytes += j.total;
      uploadedBytes += j.uploaded;
      speedSum += j.bytesPerSecond;
    }
    const remaining = Math.max(0, totalBytes - uploadedBytes);
    const etaSeconds = speedSum > 0 ? remaining / speedSum : 0;

    return {
      active: active.length,
      paused: paused.length,
      done: done.length,
      cancelled: cancelled.length,
      failed: failed.length,
      totalBytes,
      uploadedBytes,
      bytesPerSecond: speedSum,
      etaSeconds,
    };
  }
}

function asDoc(b: BlobMeta): BlobDocument {
  return {
    _id_: b.key,
    _metadata_: {
      checksum: "",
      created: b.created_at,
      updated: b.updated_at ?? b.created_at,
      version: 1,
    },
    ...b,
  };
}

function pageMeta<T extends Record<string, any>>(items: T[]): Page<T>["page"] {
  return {
    number: 1,
    size: items.length,
    count: items.length,
    total: items.length,
    pages: 1,
  };
}

// @note #blob-20261029-024 todo : BlobNamespace implements DocumentStore but several members throw
// @priority low
// @tags #blobs #client #ergonomics
// @author claude
//
// create, subscribe, notify and stream throw "not supported" at runtime, and update rejects filter. Generic UI code typed against DocumentStore compiles and then fails on first call, and the capability gap is not visible in the types. asDoc() also invents document metadata: _id_ is the bare key (not namespace-qualified), _metadata_.checksum is "" and version is always 1.
// Fix: narrow to a capability interface that blobs satisfy honestly, or implement subscribe through polling or server events; drop the fabricated metadata or mark it as synthetic.

export class BlobNamespace implements DocumentStore<BlobMeta, QueryDSL<BlobMeta>, string, QueryDSL<BlobMeta>, Record<string, unknown>, string, Record<string, any>, Record<string, unknown>, { key: string; contentType?: string }, Record<string, unknown>> {
  private pagerOptions = {};
  private pager: PagedData<BlobMeta>;
  private prefixFilter = "";
  private _queue?: UploadQueue;

  constructor(
    private client: Transport,
    private ns: string,
    private persistence?: UploadPersistence,
    private localBlobs?: LocalBlobCapability,
  ) {
    this.pager = createPagedController<BlobMeta>(
      `blobs_${ns}`,
      new ReactiveDataStore<any>({}),
      this.pagerOptions,
      (query) => this.find(query),
    );
  }

  name() {
    return this.ns;
  }

  setPrefix(prefix: string) {
    this.prefixFilter = prefix;
  }

  // @note #blob-20261029-021 todo : find()/list() fabricate paging metadata and mostly ignore the query
  // @priority medium
  // @tags #blobs #client #ergonomics
  // @author claude
  // @see #blob-20261029-007
  // @see #blob-20261029-023
  //
  // pageMeta() reports number 1, pages 1 and total = items.length for any result, so with a limit set the pager cannot tell that more exist. QueryDSL<BlobMeta> filters and sorts are ignored: only (query as any).prefix and limit are read, so list({ prefix }) does not type-check without a cast and a filter silently returns everything. setPrefix() is mutable instance state that overrides a prefix passed in the call, and because HestiaBlobClient.namespace() returns a new BlobNamespace each time (#blob-20261029-023) that state is easily lost.
  // Fix: accept ListBlobsRequest ({ prefix, limit, cursor }) in list(), fill paging from the server's cursor (#blob-20261029-007), and build the pager lazily.

  async find(query?: QueryDSL<BlobMeta>): Promise<Page<BlobMeta>> {
    const prefix = this.prefixFilter || (query as any)?.prefix || "";
    const limit =
      (query as any)?.limit ?? query?.pagination?.limit ?? 0;

    const req: ListBlobsRequest = {};
    if (prefix) req.prefix = prefix;
    if (limit) req.limit = limit;

    const res = await this.client.dispatch<{
      data: { blobs: BlobMeta[] };
    }>("system:blobs:blob:list", {
      arguments: { ns: this.ns },
      payload: req,
    });

    const items = res.data?.data?.blobs ?? [];
    return { data: items.map(asDoc), loading: false, page: pageMeta(items), error: undefined };
  }

  async read(key: string): Promise<Document<BlobMeta> | undefined> {
    try {
      const res = await this.client.dispatch<{ data: BlobMeta }>(
        "system:blobs:blob:head",
        { arguments: { ns: this.ns, key } },
      );
      if (!res.data?.data) return undefined;
      return asDoc(res.data.data);
    } catch (err: any) {
      if (err?.code === "NOT_FOUND") return undefined;
      throw err;
    }
  }

  async create(_props: { data: Partial<BlobMeta> }): Promise<Document<BlobMeta> | undefined> {
    throw new Error("Use upload() to create blobs");
  }

  // @note #blob-20261029-022 issue : update() cannot do what its type says
  // @priority medium
  // @tags #blobs #client
  // @author claude
  // @see #blob-20261029-026
  //
  // update takes Partial<BlobMeta> but sends { custom: strippedData(data) }, and strippedData removes only _id_ and _metadata_. So update({ data: { content_type: "text/plain" } }) sends {"custom":{"content_type":"text/plain"}}, writing a custom key named content_type instead of changing the type, and a correctly typed update({ data: { custom: { owner: "a" } } }) sends {"custom":{"custom":{"owner":"a"}}}, which the server (Custom map[string]string; UpdateMetadata persists only custom) rejects or mangles. Payload shapes were reproduced in a script; not run against a server. The existing test (blobs.test.ts) asserts the first shape as if it worked.
  // Fix: update({ id, custom }) with string-only values; the type drift behind this is in #blob-20261029-026.

  async update(props: { id?: string; data: Partial<BlobMeta>; filter?: QueryFilter<BlobMeta> }): Promise<Document<BlobMeta> | undefined> {
    if (props.filter) throw new Error("filter-based update not supported for blobs");
    const key = props.id;
    if (!key) throw new Error("id is required for blob update");
    const res = await this.client.dispatch<{ data: BlobMeta }>(
      "system:blobs:blob:update",
      { arguments: { ns: this.ns, key }, payload: { custom: strippedData(props.data) } },
    );
    return asDoc(res.data!.data);
  }

  // @note #blob-20261029-025 todo : delete, rename, verify and namespace calls return nothing useful
  // @priority low
  // @tags #blobs #client #ergonomics
  // @author claude
  // @see #blob-20261029-012
  // @see #blob-20261029-009
  //
  // delete() is still Head + Delete on the server, so deleting an absent key fails with NOT_FOUND (not idempotent) and costs two lookups. rename(), verify(), createNamespace(public) and deleteNamespace(force) were wired to the structured server responses in 2026-12-14 (#blob-20261029-012/#009); only idempotent delete remains here.
  // Fix: idempotent delete (or an ignoreMissing option).

  async delete(key: string): Promise<void> {
    await this.client.dispatch("system:blobs:blob:delete", {
      arguments: { ns: this.ns, key },
    });
  }

  async rename(
    oldKey: string,
    newKey: string,
    options?: { overwrite?: boolean },
  ): Promise<BlobMeta> {
    const res = await this.client.dispatch<{ data: BlobMeta }>(
      "system:blobs:blob:rename",
      {
        arguments: { ns: this.ns, key: oldKey },
        payload: { new_key: newKey },
        modifiers: options?.overwrite ? { overwrite: "true" } : undefined,
      },
    );
    return res.data!.data;
  }

  async stats(): Promise<NamespaceStats> {
    const res = await this.client.dispatch<{ data: NamespaceStats }>(
      "system:blobs:namespace:stats",
      { arguments: { ns: this.ns } },
    );
    return res.data!.data;
  }

  async verify(): Promise<NamespaceVerifyReport> {
    const res = await this.client.dispatch<{ data: NamespaceVerifyReport }>(
      "system:blobs:namespace:verify",
      { arguments: { ns: this.ns } },
    )
    return res.data!.data
  }

  async compact(): Promise<CompactResult> {
    const res = await this.client.dispatch<{ data: CompactResult }>(
      "system:blobs:namespace:compact",
      { arguments: { ns: this.ns } },
    )
    return res.data!.data
  }

  async list(options?: QueryDSL<BlobMeta>): Promise<Page<BlobMeta>> {
    return this.find(options ?? {});
  }

  // @note #blob-20261029-019 todo : upload() requires options.key at runtime but types it as optional
  // @priority medium
  // @tags #blobs #client #ergonomics
  // @author claude
  // @see #blob-20261029-020
  //
  // Resolved by the source-based API: the key now defaults to a sanitised source name,
  // and a single upload() accepts one source or an array of sources.

  /**
   * Upload one source, or many. A native pick keeps the zero-copy host path
   * unless `prepare` returns new bytes; a `File`/`Blob` uses the HTTP uploader.
   *
   * Single input resolves to the stored document. Array input resolves to one
   * result per source; per-file failures are reported in the result instead of
   * rejecting the whole batch.
   */
  async upload(
    source: BlobSource | Blob,
    options?: BlobUploadOptions,
  ): Promise<Document<BlobMeta> | undefined>
  async upload(
    sources: Array<BlobSource | Blob>,
    options?: BlobUploadOptions,
  ): Promise<BlobUploadResult[]>
  /** @deprecated pass the source directly: upload(file, options) */
  async upload(props: {
    file: BlobSource | Blob
    options?: BlobUploadOptions
  }): Promise<Document<BlobMeta> | undefined>
  async upload(
    source:
      | BlobSource
      | Blob
      | Array<BlobSource | Blob>
      | { file: BlobSource | Blob; options?: BlobUploadOptions },
    options: BlobUploadOptions = {},
  ): Promise<Document<BlobMeta> | undefined | BlobUploadResult[]> {
    if (isLegacyUploadProps(source)) {
      return this.uploadSingle(source.file, { ...(source.options ?? {}), ...options })
    }
    if (Array.isArray(source)) {
      return this.uploadBatch(source, options)
    }
    return this.uploadSingle(source, options)
  }

  private async uploadSingle(
    input: BlobSource | Blob,
    options: BlobUploadOptions,
  ): Promise<Document<BlobMeta> | undefined> {
    const original = toBlobSource(input)
    let prepared = original
    try {
      prepared = await this.prepareSource(original, options, 0)
      if (prepared !== original) await releaseBlobSource(original)
      return await this.uploadPrepared(prepared, options, 0, 1)
    } finally {
      await releaseBlobSource(prepared)
      if (prepared !== original) await releaseBlobSource(original)
    }
  }

  private async uploadBatch(
    inputs: Array<BlobSource | Blob>,
    options: BlobUploadOptions,
  ): Promise<BlobUploadResult[]> {
    const originals = inputs.map(toBlobSource)
    const count = originals.length
    const results: BlobUploadResult[] = originals.map((source) => ({
      source,
      name: source.name,
      key: "",
    }))
    const states: BatchFileProgress[] = originals.map((source, index) => ({
      source,
      index,
      sent: 0,
      total: source.size,
      percent: 0,
      done: false,
    }))
    const totalBytes = originals.reduce((sum, source) => sum + source.size, 0)

    const emitBatch = () => {
      if (!options.onBatchProgress) return
      const sent = states.reduce((sum, state) => sum + state.sent, 0)
      const done = states.every((state) => state.done)
      const progress: BatchProgress = {
        overall:
          totalBytes > 0
            ? Math.min(1, sent / totalBytes)
            : done
              ? 1
              : 0,
        files: states.map((state) => ({ ...state })),
      }
      options.onBatchProgress(progress)
    }

    const concurrency = Math.max(
      1,
      Math.min(options.concurrency ?? 3, count || 1),
    )
    let cursor = 0
    let cancelled = false

    const worker = async () => {
      while (!cancelled) {
        const index = cursor++
        if (index >= count) return
        const original = originals[index]!
        let prepared: BlobSource = original

        try {
          if (options.signal?.aborted) throw cancelledError()
          const key =
            options.keyFor?.(original, index) ?? defaultBlobKey(original.name)
          results[index]!.key = key
          prepared = await this.prepareSource(original, options, index)
          if (prepared !== original) {
            await releaseBlobSource(original)
          }
          results[index]!.name = prepared.name

          const perOptions: BlobUploadOptions = {
            ...options,
            key,
            onProgress: (progress, context) => {
              const state = states[context.index]!
              state.sent = progress.sent
              state.total = progress.total
              state.percent = progress.percent
              options.onProgress?.(progress, context)
              emitBatch()
            },
          }
          const doc = await this.uploadPrepared(
            prepared,
            perOptions,
            index,
            count,
          )
          results[index]!.document = doc
          states[index]!.sent = prepared.size
          states[index]!.total = prepared.size
          states[index]!.percent = 1
        } catch (err) {
          if (options.signal?.aborted) {
            cancelled = true
            throw cancelledError()
          }
          results[index]!.error = errorInfo(err)
          states[index]!.error = results[index]!.error
        } finally {
          states[index]!.done = true
          emitBatch()
          await releaseBlobSource(prepared)
          if (prepared !== original) await releaseBlobSource(original)
        }
      }
    }

    let rejectAbort: ((err: unknown) => void) | undefined
    const abortPromise = new Promise<never>((_, reject) => {
      rejectAbort = reject
    })
    const onAbort = () => {
      cancelled = true
      rejectAbort?.(cancelledError())
    }
    if (options.signal) {
      if (options.signal.aborted) onAbort()
      else options.signal.addEventListener("abort", onAbort, { once: true })
    }

    emitBatch()
    const workers = Array.from({ length: concurrency }, () => worker())
    try {
      await Promise.race([Promise.allSettled(workers), abortPromise])
    } catch (err) {
      await Promise.allSettled(workers)
      throw err
    } finally {
      options.signal?.removeEventListener("abort", onAbort)
    }

    return results
  }

  private async prepareSource(
    source: BlobSource,
    options: BlobUploadOptions,
    index: number,
  ): Promise<BlobSource> {
    if (!options.prepare) return source
    return toBlobSource(await options.prepare(source, index))
  }

  private async uploadPrepared(
    source: BlobSource,
    options: BlobUploadOptions,
    index: number,
    count: number,
  ): Promise<Document<BlobMeta> | undefined> {
    const key =
      options.key ??
      options.keyFor?.(source, index) ??
      defaultBlobKey(source.name)
    const emit = (progress: LocalBlobProgress) =>
      options.onProgress?.(progress, { source, index, count })
    const contentType = options.contentType || source.type

    if (source.size === 0) throw emptyBlobError()

    if (isLocalBlobReference(source) && source.isWholeFile) {
      if (!this.localBlobs) {
        throw new Error(
          "native blob transfer is unavailable; this host does not implement LocalBlobCapability",
        )
      }
      return this.localBlobs.upload({
        token: source.token,
        ns: this.ns,
        key,
        contentType: contentType || undefined,
        overwrite: options.overwrite,
        onProgress: emit,
        signal: options.signal,
      })
    }

    if (options.signal?.aborted) throw cancelledError()

    const uploadOptions: UploadOptions = {
      key,
      contentType: contentType || undefined,
      overwrite: options.overwrite,
      blockSize: options.blockSize,
      threshold: options.threshold,
      retries: options.retries,
      forceStaged: options.forceStaged,
      signal: options.signal,
      onProgress: (info) =>
        emit({
          sent: info.uploaded,
          total: info.total,
          percent: info.percent,
        }),
    }

    const threshold = options.threshold ?? DEFAULT_DIRECT_THRESHOLD
    if (!options.forceStaged && source.size <= threshold) {
      emit({ sent: 0, total: source.size, percent: 0 })
      const doc = await this.uploadDirect(source, key, uploadOptions)
      emit({ sent: source.size, total: source.size, percent: 1 })
      return doc
    }

    const upload = this.createUpload(source, uploadOptions)
    upload.start()
    return upload.done
  }

  /** Create a ResumableUpload controller without starting it. */
  createUpload(file: UploadFile, options: UploadOptions = {}): ResumableUpload {
    if (file.size === 0) throw emptyBlobError()
    const key = options.key ?? defaultBlobKey(file.name)
    return new ResumableUpload(
      this,
      file,
      key,
      { ...options, key },
      this.persistence,
    )
  }

  /** Namespace-scoped queue (created lazily). */
  queue(options?: UploadQueueOptions): UploadQueue {
    if (!this._queue) {
      this._queue = new UploadQueue(this, this.ns, options);
    }
    return this._queue;
  }

  // @note #blob-20261029-018 issue : onProgress, signal and retries are silently ignored for files at or below the direct threshold
  // @priority medium
  // @tags #blobs #client #ergonomics
  // @author claude
  // @see #blob-20261029-005
  // @see #blob-20261029-015
  //
  // upload() sends files up to the threshold (default 16 MiB) through uploadDirect, which honours only contentType and overwrite. onProgress is never called (not even once at 100%), signal cannot abort the request, and retries, concurrency and blockSize are ignored. Most uploads are small, so most callers get neither progress nor cancel.
  // Fix: pass signal to dispatch, report progress (or at least a final 100%), retry transient failures, and expose which path was used. Server-side constraints on this path: #blob-20261029-005 and #blob-20261029-015.

  private async uploadDirect(
    file: UploadFile,
    key: string,
    options?: UploadOptions,
  ): Promise<Document<BlobMeta> | undefined> {
    const headers: Record<string, string> = {};
    const ct = options?.contentType || file.type;
    if (ct) headers["Content-Type"] = ct;
    const payload = isBlobValue(file)
      ? file
      : new Blob([await file.arrayBuffer()], { type: ct || "" });

    const res = await this.client.dispatch<{ data: BlobMeta }>(
      "system:blobs:blob:upload",
      {
        arguments: { ns: this.ns, key },
        modifiers: options?.overwrite ? { overwrite: "true" } : undefined,
        payload,
        headers,
        bodyType: "blob",
        signal: options?.signal,
      },
    );
    return asDoc(res.data!.data);
  }

  async beginUpload(props: {
    key: string;
    size: number;
    contentType?: string;
    blockSize?: number;
    overwrite?: boolean;
  }): Promise<UploadBeginResult> {
    if (props.size === 0) throw emptyBlobError()
    const res = await this.client.dispatch<{ data: UploadBeginResult }>(
      "system:blobs:blob:begin",
      {
        arguments: { ns: this.ns },
        modifiers: props.overwrite ? { overwrite: "true" } : undefined,
        payload: {
          key: props.key,
          size: props.size,
          content_type: props.contentType,
          block_size: props.blockSize,
        },
      },
    );
    return res.data!.data;
  }

  async uploadChunk(props: {
    sessionId: string;
    offset: number;
    data: Blob;
    sha256?: string;
    signal?: AbortSignal;
  }): Promise<number> {
    const headers: Record<string, string> = {
      "X-Session-ID": props.sessionId,
      "X-Offset": String(props.offset),
    };
    if (props.sha256) headers["X-Chunk-SHA256"] = props.sha256;
    const res = await this.client.dispatch<{ data: { total: number } }>(
      "system:blobs:blob:chunk",
      { arguments: { ns: this.ns }, headers, payload: props.data, bodyType: "blob", signal: props.signal },
    );
    return res.data!.data.total;
  }

  async completeUpload(props: { sessionId: string; overwrite?: boolean }): Promise<Document<BlobMeta> | undefined> {
    const res = await this.client.dispatch<{ data: BlobMeta }>(
      "system:blobs:blob:complete",
      {
        arguments: { ns: this.ns },
        headers: { "X-Session-ID": props.sessionId },
        modifiers: props.overwrite ? { overwrite: "true" } : undefined,
      },
    );
    return asDoc(res.data!.data);
  }

  async progress(sessionId: string): Promise<UploadProgressResult> {
    const res = await this.client.dispatch<{ data: UploadProgressResult }>(
      "system:blobs:blob:progress",
      { arguments: { ns: this.ns }, modifiers: { session_id: sessionId } },
    );
    return res.data!.data;
  }

  async abort(sessionId: string): Promise<void> {
    await this.client.dispatch("system:blobs:blob:abort", {
      arguments: { ns: this.ns },
      headers: { "X-Session-ID": sessionId },
    });
  }

  async subscribe(_scope: string, _callback: (event: StoreEvent) => void): Promise<() => void> {
    throw new Error("Subscription not supported for blobs");
  }

  async notify(_event: StoreEvent): Promise<void> {
    throw new Error("Notify not supported for blobs");
  }

  stream(_options: Record<string, unknown>, _onStreamChange: () => void): {
    stream: () => AsyncIterable<Document<BlobMeta>>;
    cancel: () => void;
    status: () => "active" | "cancelled" | "completed";
  } {
    throw new Error("Stream not supported for blobs");
  }

  page(_options?: Record<string, unknown>): PagedData<BlobMeta> {
    return this.pager;
  }

  /**
   * A URL a native media element can stream from, with HTTP Range support.
   * Desktop hosts may return a loopback HTTP URL instead of the app's own
   * scheme; see HestiaBlobClient.streamUrl.
   */
  async streamUrl(key: string): Promise<string> {
    if (this.client.streamUrl) return this.client.streamUrl(this.ns, key);
    return this.client.routeUrl("system:blobs:blob:download", { ns: this.ns, key });
  }

  /** Download a blob body into JavaScript. */
  async download(key: string): Promise<Blob> {
    const res = await this.client.dispatch<Blob>(
      "system:blobs:blob:download",
      { arguments: { ns: this.ns, key }, responseType: "blob" },
    );
    return res.data!;
  }

  /**
   * Whether this host can hold picked files outside JavaScript. Local desktop
   * hosts (e.g. Wails in local mode) implement `LocalBlobCapability`; browsers
   * return false, but `pick` and `upload` still work through the browser file
   * picker and HTTP uploader.
   */
  canHoldLocally(): boolean {
    return !!this.localBlobs
  }

  /** @deprecated use canHoldLocally() */
  canPick(): boolean {
    return this.canHoldLocally();
  }

  /**
   * Open the platform file picker. A native host returns lazy local references
   * whose bytes stay in the host until read; a browser returns wrapped
   * `File`s. Resolves to an empty array when the user cancels.
   */
  async pick(options: BlobPickOptions = {}): Promise<BlobSource[]> {
    const capability = this.localBlobs;
    if (!capability) {
      return pickWebSources(options);
    }
    const picked = await capability.pick(options);
    return picked.map((file) => localBlobReference(capability, file));
  }

  /**
   * Pick and upload in one call. With `multiple: true` the result is one entry
   * per selected file; otherwise it is the stored document (or `undefined`
   * when the picker is dismissed).
   */
  async pickAndUpload(
    options: PickAndUploadOptions & { multiple: true },
  ): Promise<BlobUploadResult[]>
  async pickAndUpload(
    options?: PickAndUploadOptions,
  ): Promise<Document<BlobMeta> | undefined>
  async pickAndUpload(
    options?: PickAndUploadOptions,
  ): Promise<Document<BlobMeta> | undefined | BlobUploadResult[]> {
    const {
      title,
      filters,
      multiple,
      accept,
      ...uploadOptions
    } = options ?? {};
    const sources = await this.pick({ title, filters, multiple, accept });

    if (multiple) {
      return this.upload(sources, uploadOptions);
    }
    const source = sources[0];
    if (!source) return undefined;
    for (const extra of sources.slice(1)) {
      await releaseBlobSource(extra);
    }
    return this.upload(source, uploadOptions);
  }

  /**
   * Save a blob to disk. Native hosts hand the whole operation to the host;
   * browsers download the body and trigger the browser's save flow.
   */
  async pickAndSave(
    options: Omit<LocalBlobSaveOptions, "ns">,
  ): Promise<LocalBlobSavedFile | undefined> {
    if (this.localBlobs) {
      return this.localBlobs.pickAndSave({ ...options, ns: this.ns });
    }
    if (options.signal?.aborted) throw cancelledError();

    const blob = await this.download(options.key);
    const name =
      options.key.split(/[\\/]/).pop() ||
      defaultBlobKey(options.key);
    options.onProgress?.({
      sent: blob.size,
      total: blob.size,
      percent: 1,
    });
    saveBlobToDisk(blob, name);
    return { name, bytes: blob.size };
  }
}

// @note #blob-20261029-023 todo : Instance and naming semantics of HestiaBlobClient
// @priority low
// @tags #blobs #client #ergonomics
// @author claude
// @see #blob-20261029-021
//
// blob(ns, key) returns a URL string, not a blob or handle (url() would say so). apiPrefix is accepted and stored but never used. namespace() returns a new BlobNamespace on every call, so queue() called twice yields two independent queues and maxConcurrent is not global, and queue(options) silently ignores options after the first call on an instance; each BlobNamespace also builds a ReactiveDataStore and pager in its constructor even if page() is never used.
// Fix: cache namespaces by name (or document that they are cheap handles), reject conflicting queue options, and build the pager lazily. Effect on prefix state: #blob-20261029-021.

export class HestiaBlobClient {
  // private _apiPrefix: string;

  constructor(
    private client: Transport,
    _apiPrefix: string = "/api",
    private uploadPersistence?: UploadPersistence,
    private localBlobs?: LocalBlobCapability,
  ) {
    // this._apiPrefix = apiPrefix;
  }

  /** Whether the host can hold picked files outside JavaScript. */
  canHoldLocally(): boolean {
    return !!this.localBlobs
  }

  /** @deprecated use canHoldLocally() */
  canPick(): boolean {
    return this.canHoldLocally()
  }

  async namespaces(): Promise<NamespaceInfo[]> {
    const res = await this.client.dispatch<{
      data: { namespaces: NamespaceInfo[] };
    }>("system:blobs:namespace:list");
    return res.data?.data?.namespaces ?? [];
  }

  async createNamespace(data: CreateNamespaceRequest): Promise<NamespaceInfo> {
    const res = await this.client.dispatch<{ data: NamespaceInfo }>(
      "system:blobs:namespace:create",
      {
        arguments: { ns: data.ns },
        payload: {
          display_name: data.display_name,
          public: data.public,
          custom: data.custom,
        },
      },
    );
    return res.data!.data;
  }

  /**
   * Delete a namespace. A namespace holding blobs requires `force: true`;
   * without it the server answers NAMESPACE_NOT_EMPTY (HTTP 409).
   */
  async deleteNamespace(ns: string, options?: { force?: boolean }): Promise<void> {
    await this.client.dispatch("system:blobs:namespace:delete", {
      arguments: { ns },
      modifiers: options?.force ? { force: "true" } : undefined,
    });
  }

  blob(namespace: string, key: string) {
    return this.client.routeUrl("system:blobs:blob:download", { ns: namespace, key });
  }

  /**
   * A URL a native media element can stream from, with HTTP Range support.
   *
   * Browser transports return the normal download route. Desktop hosts that
   * cannot expose their app scheme to the platform media backend (Wails on
   * WebKitGTK/GStreamer) return a loopback HTTP URL instead, so large files
   * stream and seek without being downloaded into JavaScript first.
   */
  async streamUrl(namespace: string, key: string): Promise<string> {
    if (this.client.streamUrl) return this.client.streamUrl(namespace, key);
    return this.blob(namespace, key);
  }

  namespace(ns: string): BlobNamespace {
    return new BlobNamespace(this.client, ns, this.uploadPersistence, this.localBlobs);
  }
}
