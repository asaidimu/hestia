import { describe, expect, it, vi, beforeAll, afterAll, beforeEach, afterEach } from "vitest"
import { makeClient, uniqueId } from "../../tests/helpers"
import { HttpTransport } from "../../core/client"
import {
  AimdController,
  BlobNamespace,
  getMissingRanges,
  HestiaBlobClient,
  ResumableUpload,
  UploadJobStore,
  UploadQueue,
  type UploadTransport,
} from "./store"
import { sha256Hex } from "../../utils/crypto";
import {
  LocalBlobReference,
  previewUrl,
  releaseBlobSource,
} from "./source";
import type { Document } from "../../core/types"
import type { SimplePersistence } from "@asaidimu/utils-persistence"
import type {
  BlobMeta,
  UploadBeginResult,
  UploadJobSnapshot,
  UploadPersistence,
  UploadProgressResult,
} from "./types"

async function sha256HexTest(data: ArrayBuffer | Uint8Array): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", data as any)
  return Array.from(new Uint8Array(digest))
    .map((b) => b.toString(16).padStart(2, "0"))
    .join("")
}

function fakeDoc(size: number): Document<BlobMeta> {
  return {
    _id_: "abc",
    _metadata_: { checksum: "", created: "2026-01-01T00:00:00Z", updated: "2026-01-01T00:00:00Z", version: 1 },
    key: "abc",
    namespace_id: "ns",
    content_type: "application/octet-stream",
    size,
    created_at: "2026-01-01T00:00:00Z",
  }
}

/**
 * In-memory transport that tracks received ranges per session. Chunk calls can
 * be gated (block until released), hung (only released by abort), or failed on
 * demand to exercise retry and state-machine paths deterministically.
 */
class FakeTransport implements UploadTransport {
  receivedBySession = new Map<string, { offset: number; size: number }[]>()
  sessionCounter = 0
  beginCalls = 0
  beginProps: Array<{ key: string; size: number; contentType?: string; blockSize?: number; overwrite?: boolean }> = []
  completeCalls = 0
  abortCalls = 0
  chunkGate?: Promise<void>
  hangFirstChunk = false
  failChunkOnce = false
  failCompleteOnce = false

  constructor(
    public fileSize: number,
    public blockSize = 8,
  ) {}

  private session(sessionId: string): { offset: number; size: number }[] {
    let list = this.receivedBySession.get(sessionId)
    if (!list) {
      list = []
      this.receivedBySession.set(sessionId, list)
    }
    return list
  }

  private merged(list: { offset: number; size: number }[]): { start: number; end: number }[] {
    const out: { start: number; end: number }[] = []
    for (const c of [...list].sort((a, b) => a.offset - b.offset)) {
      const r = { start: c.offset, end: c.offset + c.size }
      const last = out[out.length - 1]
      if (last && r.start <= last.end) last.end = Math.max(last.end, r.end)
      else out.push(r)
    }
    return out
  }

  private totalFor(sessionId: string): number {
    return this.merged(this.session(sessionId)).reduce((s, r) => s + (r.end - r.start), 0)
  }

  async beginUpload(props: {
    key: string
    size: number
    contentType?: string
    blockSize?: number
    overwrite?: boolean
  }): Promise<UploadBeginResult> {
    this.beginCalls++
    this.beginProps.push({ ...props })
    this.sessionCounter++
    return {
      session_id: `s${this.sessionCounter}`,
      key: props.key,
      offset: 0,
      block_size: this.blockSize,
    }
  }

  async uploadChunk(props: {
    sessionId: string
    offset: number
    data: Blob
    sha256?: string
    signal?: AbortSignal
  }): Promise<number> {
    if (this.hangFirstChunk) {
      this.hangFirstChunk = false
      return new Promise<number>((_, reject) => {
        if (props.signal?.aborted) {
          reject(new DOMException("Aborted", "AbortError"))
          return
        }
        props.signal?.addEventListener(
          "abort",
          () => reject(new DOMException("Aborted", "AbortError")),
          { once: true },
        )
      })
    }
    if (this.chunkGate) await this.chunkGate
    if (this.failChunkOnce) {
      this.failChunkOnce = false
      throw new Error("chunk boom")
    }
    const list = this.session(props.sessionId)
    list.push({ offset: props.offset, size: props.data.size })
    return this.totalFor(props.sessionId)
  }

  async completeUpload(_props: { sessionId: string; overwrite?: boolean }): Promise<Document<BlobMeta> | undefined> {
    this.completeCalls++
    if (this.failCompleteOnce) {
      this.failCompleteOnce = false
      throw new Error("complete boom")
    }
    return fakeDoc(this.fileSize)
  }

  async progress(sessionId: string): Promise<UploadProgressResult> {
    const list = this.session(sessionId)
    return {
      total: this.totalFor(sessionId),
      ranges: this.merged(list),
      block_size: this.blockSize,
      expected_size: this.fileSize,
    }
  }

  async abort(_sessionId: string): Promise<void> {
    this.abortCalls++
  }
}

function memPersistence<T>(): SimplePersistence<T> {
  let state: T | null = null
  return {
    set: vi.fn(async (_id: string, s: T) => {
      state = s
      return true
    }),
    get: vi.fn(async () => state),
    subscribe: () => () => {},
    clear: vi.fn(async () => {
      state = null
      return true
    }),
    stats: () => ({ version: "1.0.0", id: "mem" }),
  }
}

function deferred<T = void>(): { promise: Promise<T>; resolve: (v: T) => void } {
  let resolve!: (v: T) => void
  const promise = new Promise<T>((r) => {
    resolve = r
  })
  return { promise, resolve }
}

function testFile(): File {
  return new File([new Uint8Array(20)], "big.bin")
}

describe("BlobNamespace — E2E", () => {
  const container = makeClient()
  const nsName = uniqueId("e2e-blobs")
  const blobKey = uniqueId("blob")
  let ns: BlobNamespace

  beforeAll(async () => {
    await container.blobs.createNamespace({ ns: nsName, display_name: "E2E blobs" })
    ns = container.blobs.namespace(nsName)
  })

  afterAll(async () => {
    await container.blobs.deleteNamespace(nsName).catch(() => {})
  })

  describe("upload", () => {
    it("uploads a small file directly", async () => {
      const file = new File(["hello"], "hello.txt", { type: "text/plain" })
      const result = await ns.upload(file, { key: blobKey })
      expect(result!.key).toBe(blobKey)
      expect(result!._id_).toBeTruthy()
      expect(result!.content_type).toBe("text/plain")
      expect(result!.size).toBe(5)
    })

    it("defaults the key from the file name", async () => {
      const name = `${uniqueId("auto")}.txt`
      const result = await ns.upload(new File(["x"], name, { type: "text/plain" }))
      expect(result!.key).toBe(name)
    })
  })

  describe("staged upload protocol", () => {
    it("runs begin → chunk → progress → complete", async () => {
      const stagedKey = uniqueId("staged")
      const bytes = new Uint8Array(20).fill(0xab)
      const begun = await ns.beginUpload({ key: stagedKey, size: 20, contentType: "application/octet-stream", blockSize: 8 })
      expect(begun.session_id).toBeTruthy()
      expect(begun.key).toBe(stagedKey)

      const chunk = new Blob([bytes])
      const chunkHash = await sha256HexTest(bytes)
      const total = await ns.uploadChunk({ sessionId: begun.session_id, offset: 0, data: chunk, sha256: chunkHash })
      expect(total).toBe(20)

      const prog = await ns.progress(begun.session_id)
      expect(prog.total).toBe(20)
      expect(prog.ranges).toEqual([{ start: 0, end: 20 }])

      const doc = await ns.completeUpload({ sessionId: begun.session_id })
      expect(doc?.key).toBe(stagedKey)
      expect(doc!.size).toBe(20)
    })

    it("aborts a staged session", async () => {
      const begun = await ns.beginUpload({ key: uniqueId("abort-blob"), size: 1, contentType: "text/plain" })
      await ns.abort(begun.session_id)
    })
  })

  describe("resumable upload flow", () => {
    it("uploads a small file through the resumable engine", async () => {
      const key = uniqueId("resumable")
      const file = new File([new Uint8Array(20).fill(0xcd)], "big.bin", { type: "application/octet-stream" })

      const onProgress = vi.fn()
      const doc = await ns.upload(file, { key, forceStaged: true, blockSize: 8, onProgress })
      expect(doc?.key).toBe(key)
      expect(doc!.size).toBe(20)

      expect(onProgress).toHaveBeenCalled()
      const last = onProgress.mock.calls[onProgress.mock.calls.length - 1]![0]
      expect(last.sent).toBe(20)
      expect(last.total).toBe(20)
    })
  })

  describe("read", () => {
    it("fetches metadata by key via head endpoint", async () => {
      const result = await ns.read(blobKey)
      expect(result?.key).toBe(blobKey)
      expect(result?.namespace_id).toBe(nsName)
      expect(result?._id_).toBeTruthy()
      expect(result?._metadata_).toBeDefined()
    })

    it("returns undefined on not found", async () => {
      const result = await ns.read("missing-blob")
      expect(result).toBeUndefined()
    })
  })

  describe("find", () => {
    it("lists blobs in the namespace", async () => {
      const result = await ns.find()
      expect(result.data.some((b) => b.key === blobKey)).toBe(true)
    })
  })

  describe("update", () => {
    it("updates blob metadata", async () => {
      const result = await ns.update({ id: blobKey, data: { content_type: "application/octet-stream" } })
      expect(result?.key).toBe(blobKey)
    })

    it("throws when options.key is missing", async () => {
      await expect(ns.update({ id: "", data: { content_type: "text/plain" } })).rejects.toThrow("id is required")
    })
  })

  describe("download", () => {
    it("downloads the blob body", async () => {
      const result = await ns.download(blobKey)
      expect(result).toBeDefined()
      expect(result.type).toBe("text/plain")
      const text = await result.text()
      expect(text).toBe("hello")
    })
  })

  describe("delete", () => {
    it("deletes a blob by key", async () => {
      await ns.delete(blobKey)
      const result = await ns.read(blobKey)
      expect(result).toBeUndefined()
    })
  })

  describe("slashed keys", () => {
    const slashedKey = "such/keys/are/allowed.txt"

    it("round-trips upload/head/download/delete with slashes in the key", async () => {
      const file = new File(["slashed"], "allowed.txt", { type: "text/plain" })
      const created = await ns.upload(file, { key: slashedKey })
      expect(created!.key).toBe(slashedKey)

      const meta = await ns.read(slashedKey)
      expect(meta).toBeDefined()
      expect(meta!.key).toBe(slashedKey)
      expect(meta!._id_).toBeTruthy()

      const dl = await ns.download(slashedKey)
      expect(await dl.text()).toBe("slashed")

      await ns.delete(slashedKey)
      expect(await ns.read(slashedKey)).toBeUndefined()
    })
  })
})

describe("getMissingRanges", () => {
  it("fills gaps between received ranges", () => {
    expect(
      getMissingRanges(
        [
          { start: 0, end: 8 },
          { start: 16, end: 20 },
        ],
        24,
      ),
    ).toEqual([
      { start: 8, end: 16 },
      { start: 20, end: 24 },
    ])
  })

  it("returns the whole file when nothing is received", () => {
    expect(getMissingRanges([], 20)).toEqual([{ start: 0, end: 20 }])
  })

  it("returns nothing when the file is fully received", () => {
    expect(getMissingRanges([{ start: 0, end: 20 }], 20)).toEqual([])
  })
})

describe("AimdController", () => {
  it("grows concurrency after a success streak", () => {
    const c = new AimdController(4)
    c.recordSuccess()
    c.recordSuccess()
    c.recordSuccess()
    expect(c.maxConcurrency).toBe(5)
  })

  it("caps concurrency at the maximum", () => {
    const c = new AimdController(6)
    for (let i = 0; i < 12; i++) c.recordSuccess()
    expect(c.maxConcurrency).toBe(6)
  })

  it("halves concurrency on failure", () => {
    const c = new AimdController(6)
    c.recordFailure()
    expect(c.maxConcurrency).toBe(3)
  })

  it("does not drop below the minimum concurrency", () => {
    const c = new AimdController(1)
    c.recordFailure()
    expect(c.maxConcurrency).toBe(1)
  })

  it("gates rapid consecutive failures behind a cooldown", () => {
    const c = new AimdController(6)
    c.recordFailure()
    c.recordFailure()
    c.recordFailure()
    expect(c.maxConcurrency).toBe(3)
  })

  it("tracks an EWMA throughput estimate", () => {
    const c = new AimdController(4)
    c.recordThroughput(1024 * 1024)
    expect(c.estThroughput()).toBeGreaterThan(256 * 1024)
    c.recordThroughput(32 * 1024)
    expect(c.estThroughput()).toBeLessThan(1024 * 1024)
  })
})

describe("ResumableUpload engine", () => {
  it("streams pre-hash and reports hash->upload phase transition with correct fingerprint", async () => {
    const bytes = new Uint8Array(20).fill(0xab)
    const f = new File([bytes], "big.bin")
    const t = new FakeTransport(20, 8)
    const phases: string[] = []
    const progress: any[] = []

    const upload = new ResumableUpload(t, f, "abc", {
      key: "abc",
      forceStaged: true,
      blockSize: 8,
      concurrency: 1,
      onProgress: (p) => {
        phases.push(p.phase)
        progress.push(p)
      },
    })
    upload.start()

    const doc = await upload.done
    expect(doc?._id_).toBe("abc")

    expect(phases).toContain("hash")
    expect(phases).toContain("upload")
    const hashPhase = progress.find((p) => p.phase === "hash")
    expect(hashPhase).toBeDefined()
    expect(progress.filter((p) => p.phase === "hash").some((p) => p.hashed === 20)).toBe(true)
    expect(hashPhase.hashTotal).toBe(20)
    expect(hashPhase.percent).toBeLessThanOrEqual(1)

    const blockHashes: string[] = []
    for (let i = 0; i < 3; i++) {
      const start = i * 8
      const end = Math.min(start + 8, 20)
      const buf = await new Blob([bytes.slice(start, end)]).arrayBuffer()
      blockHashes.push(await sha256HexTest(buf))
    }
    const expected = await sha256HexTest(new TextEncoder().encode(blockHashes.join("")))
    const withFingerprint = progress.find((p) => p.fingerprint)
    expect(withFingerprint?.fingerprint).toBe(expected)
    expect(withFingerprint?.fingerprint).toMatch(/^[0-9a-f]{64}$/)
  })

  it("uploads all missing blocks with offsets and sha256 then completes", async () => {
    const t = new FakeTransport(20, 8)
    const upload = new ResumableUpload(t, testFile(), "abc", {
      key: "abc",
      forceStaged: true,
      blockSize: 8,
      concurrency: 1,
    })
    upload.start()
    const doc = await upload.done

    expect(doc?._id_).toBe("abc")
    expect(upload.status).toBe("completed")
    expect(t.beginCalls).toBe(1)
    expect(t.completeCalls).toBe(1)
    expect(t.receivedBySession.get("s1")!.map((c) => c.offset)).toEqual([0, 8, 16])
    expect(upload.uploaded).toBe(20)
  })

  it("skips blocks already received on resume", async () => {
    const t = new FakeTransport(20, 8)
    t.receivedBySession.set("s1", [{ offset: 0, size: 8 }])

    const upload = new ResumableUpload(t, testFile(), "abc", {
      key: "abc",
      forceStaged: true,
      blockSize: 8,
      concurrency: 1,
    })
    upload.start()
    await upload.done

    expect(t.receivedBySession.get("s1")!.map((c) => c.offset)).toEqual([0, 8, 16])
    expect(upload.uploaded).toBe(20)
  })

  it("retries a failed chunk and recovers", async () => {
    const t = new FakeTransport(20, 8)
    t.failChunkOnce = true
    const upload = new ResumableUpload(t, testFile(), "abc", {
      key: "abc",
      forceStaged: true,
      blockSize: 8,
      concurrency: 1,
      retries: 2,
    })
    upload.start()
    const doc = await upload.done

    expect(doc?._id_).toBe("abc")
    expect(upload.status).toBe("completed")
    expect(t.receivedBySession.get("s1")!.map((c) => c.offset)).toEqual([0, 8, 16])
  }, 8000)

  it("retries a failed completion", async () => {
    const t = new FakeTransport(20, 8)
    t.failCompleteOnce = true
    const upload = new ResumableUpload(t, testFile(), "abc", {
      key: "abc",
      forceStaged: true,
      blockSize: 8,
      concurrency: 1,
    })
    upload.start()
    const err = await upload.done.catch((e) => e)
    expect(err).toBeInstanceOf(Error)
    expect(upload.status).toBe("error")

    upload.retry()
    await vi.waitFor(() => expect(upload.status).toBe("completed"))
    expect(t.completeCalls).toBe(2)
  })

  it("done reflects a retried attempt after an error", async () => {
    const t = new FakeTransport(20, 8)
    t.failCompleteOnce = true
    const upload = new ResumableUpload(t, testFile(), "abc", {
      key: "abc",
      forceStaged: true,
      blockSize: 8,
      concurrency: 1,
    })
    upload.start()
    const first = await upload.done.catch((e) => e)
    expect(first).toBeInstanceOf(Error)
    expect(upload.status).toBe("error")

    upload.retry()
    const doc = await upload.done
    expect(doc?._id_).toBe("abc")
    expect(upload.status).toBe("completed")
  })

  it("pauses mid-upload then resumes to completion", async () => {
    const t = new FakeTransport(20, 8)
    t.hangFirstChunk = true
    const upload = new ResumableUpload(t, testFile(), "abc", {
      key: "abc",
      forceStaged: true,
      blockSize: 8,
      concurrency: 1,
    })
    upload.start()
    await vi.waitFor(() => expect(upload.status).toBe("uploading"))

    upload.pause()
    await vi.waitFor(() => expect(upload.status).toBe("paused"))
    expect(upload.sessionId).toBe("s1")

    upload.resume()
    const doc = await upload.done
    expect(doc?._id_).toBe("abc")
    expect(upload.status).toBe("completed")
  })

  it("cancels mid-upload and aborts the server session", async () => {
    const t = new FakeTransport(20, 8)
    t.hangFirstChunk = true
    const upload = new ResumableUpload(t, testFile(), "abc", {
      key: "abc",
      forceStaged: true,
      blockSize: 8,
      concurrency: 1,
    })
    upload.start()
    await vi.waitFor(() => expect(upload.status).toBe("uploading"))

    await upload.cancel()
    await vi.waitFor(() => expect(upload.status).toBe("cancelled"))
    expect(t.abortCalls).toBe(1)

    const doc = await upload.done
    expect(doc).toBeUndefined()
  })

  it("cancels immediately when constructed with an already-aborted signal", async () => {
    const t = new FakeTransport(20, 8)
    const ac = new AbortController()
    ac.abort()
    const upload = new ResumableUpload(t, testFile(), "abc", {
      key: "abc",
      forceStaged: true,
      signal: ac.signal,
    })
    const doc = await upload.done
    expect(doc).toBeUndefined()
    expect(upload.status).toBe("cancelled")
  })
})

describe("UploadQueue engine", () => {
  it("runs at most maxConcurrent uploads at once", async () => {
    const t = new FakeTransport(8, 8)
    const gate = deferred()
    t.chunkGate = gate.promise

    const q = new UploadQueue(t, "ns", { maxConcurrent: 2 })
    const u1 = q.enqueue(new File([new Uint8Array(8)], "a.bin"), { key: "a", forceStaged: true, blockSize: 8 })
    const u2 = q.enqueue(new File([new Uint8Array(8)], "b.bin"), { key: "b", forceStaged: true, blockSize: 8 })
    const u3 = q.enqueue(new File([new Uint8Array(8)], "c.bin"), { key: "c", forceStaged: true, blockSize: 8 })

    await vi.waitFor(() => {
      expect([u1, u2, u3].filter((u) => u.status === "uploading")).toHaveLength(2)
    })
    expect(u3.status).toBe("queued")

    gate.resolve()
    await Promise.all([u1.done, u2.done, u3.done])
    expect(u1.status).toBe("completed")
    expect(u2.status).toBe("completed")
    expect(u3.status).toBe("completed")
  })

  it("supports pauseAll/resumeAll/clearCompleted", async () => {
    const t = new FakeTransport(8, 8)
    const q = new UploadQueue(t, "ns", { maxConcurrent: 1 })
    const u1 = q.enqueue(new File([new Uint8Array(8)], "a.bin"), { key: "a", forceStaged: true, blockSize: 8 })
    const u2 = q.enqueue(new File([new Uint8Array(8)], "b.bin"), { key: "b", forceStaged: true, blockSize: 8 })

    await Promise.all([u1.done, u2.done])
    expect(u1.status).toBe("completed")
    expect(u2.status).toBe("completed")

    const summary = q.summary()
    expect(summary.done).toBe(2)
    expect(summary.active).toBe(0)

    q.clearCompleted()
    expect(q.all()).toHaveLength(0)
  })

  it("throws when options.key is missing", () => {
    const q = new UploadQueue(new FakeTransport(8, 8), "ns")
    expect(() => q.enqueue(new File([], "x.bin"), {})).toThrow("options.key is required")
  })

  it("restores paused uploads from persistence and resumes them", async () => {
    const backing = memPersistence<{ jobs: Record<string, UploadJobSnapshot> }>()
    const persistence = new UploadJobStore(backing)
    const t = new FakeTransport(20, 8)
    t.hangFirstChunk = true

    const u = new ResumableUpload(t, testFile(), "abc", {
      key: "abc",
      forceStaged: true,
      blockSize: 8,
      concurrency: 1,
    }, persistence)
    u.start()
    await vi.waitFor(() => expect(u.status).toBe("uploading"))
    u.pause()
    await vi.waitFor(() => expect(u.status).toBe("paused"))

    const snapshots = await persistence.load()
    expect(snapshots).toHaveLength(1)
    expect(snapshots[0]!.status).toBe("paused")
    expect(snapshots[0]!.sessionId).toBe("s1")
    expect(snapshots[0]!.blockHashes).toHaveLength(3)

    const q2 = new UploadQueue(t, "ns", { persistence })
    const restored = await q2.restoreAsync()
    expect(restored).toHaveLength(1)
    expect(restored[0]!.status).toBe("paused")

    restored[0]!.resume()
    const doc = await restored[0]!.done
    expect(doc?._id_).toBe("abc")
    expect(restored[0]!.status).toBe("completed")

    expect(await persistence.load()).toHaveLength(0)
  })

  it("restores serialised upload options for a renewed session", async () => {
    const backing = memPersistence<{ jobs: Record<string, UploadJobSnapshot> }>()
    const persistence = new UploadJobStore(backing)
    const t = new FakeTransport(20, 8)

    // The old session was reaped, so resuming must begin a new one — with
    // the overwrite/type decisions made when the upload started.
    await persistence.save({
      id: "u-opt",
      key: "photo.png",
      name: "big.bin",
      size: 20,
      type: "application/octet-stream",
      sessionId: null,
      blockSize: 8,
      blockHashes: [],
      fingerprint: "",
      uploadedBytes: 0,
      status: "paused",
      error: null,
      options: { overwrite: true, contentType: "image/png", forceStaged: true },
    })

    const q = new UploadQueue(t, "ns", { persistence })
    const [restored] = await q.restoreAsync(() => testFile())
    expect(restored).toBeDefined()
    restored!.resume()
    await restored!.done

    expect(t.beginProps).toHaveLength(1)
    expect(t.beginProps[0]!.overwrite).toBe(true)
    expect(t.beginProps[0]!.contentType).toBe("image/png")
  })
  it("restore() rebuilds paused jobs for synchronous persistence", () => {
    const snapshot: UploadJobSnapshot = {
      id: "u-sync",
      key: "sync.bin",
      name: "sync.bin",
      size: 8,
      type: "application/octet-stream",
      sessionId: null,
      blockSize: 8,
      blockHashes: [],
      fingerprint: "",
      uploadedBytes: 0,
      status: "paused",
      error: null,
      options: { forceStaged: true },
    }
    const persistence: UploadPersistence = {
      save: vi.fn(),
      remove: vi.fn(),
      load: () => [snapshot],
    }
    const q = new UploadQueue(new FakeTransport(8, 8), "ns", { persistence })
    const restored = q.restore(() => new File([new Uint8Array(8)], "sync.bin"))

    expect(restored).toHaveLength(1)
    expect(restored[0]!.id).toBe("u-sync")
    expect(restored[0]!.status).toBe("paused")
    expect(q.all()).toHaveLength(1)
    expect(restored[0]!.onStatusChange).toBeTypeOf("function")
  })

  it("queues restored jobs through the concurrency cap", async () => {
    const snapshot = (id: string, key: string): UploadJobSnapshot => ({
      id,
      key,
      name: key,
      size: 8,
      type: "application/octet-stream",
      sessionId: null,
      blockSize: 8,
      blockHashes: [],
      fingerprint: "",
      uploadedBytes: 0,
      status: "paused",
      error: null,
      options: { forceStaged: true },
    })
    const gate = deferred()
    const t = new FakeTransport(8, 8)
    t.chunkGate = gate.promise
    const q = new UploadQueue(t, "ns", {
      maxConcurrent: 1,
      persistence: {
        save: vi.fn(),
        remove: vi.fn(),
        load: () => [snapshot("u-a", "a.bin"), snapshot("u-b", "b.bin")],
      },
    })
    const restored = q.restore(() => new File([new Uint8Array(8)], "x.bin"))
    expect(restored).toHaveLength(2)

    q.resume("u-a")
    q.resume("u-b")
    await vi.waitFor(() => {
      expect(restored.filter((u) => u.status === "uploading")).toHaveLength(1)
    })
    expect(restored[1]!.status).toBe("paused")

    gate.resolve()
    await Promise.all(restored.map((u) => u.done))
    expect(restored.every((u) => u.status === "completed")).toBe(true)
  })

  it("restore() points Promise-based adapters at restoreAsync", () => {
    const persistence: UploadPersistence = {
      save: vi.fn(),
      remove: vi.fn(),
      load: async () => [],
    }
    const q = new UploadQueue(new FakeTransport(8, 8), "ns", { persistence })
    expect(() => q.restore()).toThrow(/restoreAsync/)
  })

  it("reports snapshots that cannot be restored", async () => {
    const snapshot: UploadJobSnapshot = {
      id: "u-missing",
      key: "missing.bin",
      name: "missing.bin",
      size: 8,
      type: "application/octet-stream",
      sessionId: null,
      blockSize: 0,
      blockHashes: [],
      fingerprint: "",
      uploadedBytes: 0,
      status: "paused",
      error: null,
    }
    const skipped: UploadJobSnapshot[] = []
    const q = new UploadQueue(new FakeTransport(8, 8), "ns", {
      persistence: {
        save: vi.fn(),
        remove: vi.fn(),
        load: async () => [snapshot],
      },
      onUnrestorable: (snap) => skipped.push(snap),
    })

    expect(await q.restoreAsync()).toHaveLength(0)
    expect(skipped).toHaveLength(1)
    expect(skipped[0]!.id).toBe("u-missing")
  })
})

describe("UploadJobStore", () => {
  it("round-trips snapshots through the backing persistence", async () => {
    const backing = memPersistence<{ jobs: Record<string, UploadJobSnapshot> }>()
    const store = new UploadJobStore(backing)

    await store.save({
      id: "u1",
      key: "a",
      name: "a.bin",
      size: 8,
      type: "application/octet-stream",
      sessionId: "s1",
      blockSize: 8,
      blockHashes: [],
      fingerprint: "",
      uploadedBytes: 0,
      status: "paused",
      error: null,
    })
    await store.save({
      id: "u2",
      key: "b",
      name: "b.bin",
      size: 8,
      type: "application/octet-stream",
      sessionId: null,
      blockSize: 0,
      blockHashes: [],
      fingerprint: "",
      uploadedBytes: 0,
      status: "queued",
      error: null,
    })

    expect(await store.load()).toHaveLength(2)
    await store.remove("u1")
    const rest = await store.load()
    expect(rest).toHaveLength(1)
    expect(rest[0]!.id).toBe("u2")
  })

  it("hydrates existing state from the backing store", async () => {
    const backing = memPersistence<{ jobs: Record<string, UploadJobSnapshot> }>()
    const snap: UploadJobSnapshot = {
      id: "u9",
      key: "x",
      name: "x.bin",
      size: 8,
      type: "application/octet-stream",
      sessionId: "s9",
      blockSize: 8,
      blockHashes: [],
      fingerprint: "",
      uploadedBytes: 0,
      status: "paused",
      error: null,
    }
    await backing.set("x", { jobs: { u9: snap } })

    const store = new UploadJobStore(backing)
    expect(await store.load()).toHaveLength(1)
    expect((await store.load())[0]!.id).toBe("u9")
  })

  it("behaves as memory-only when no backing store is given", async () => {
    const store = new UploadJobStore()
    expect(await store.load()).toEqual([])
    await store.save({
      id: "u1",
      key: "a",
      name: "a.bin",
      size: 8,
      type: "application/octet-stream",
      sessionId: null,
      blockSize: 8,
      blockHashes: [],
      fingerprint: "",
      uploadedBytes: 0,
      status: "paused",
      error: null,
    })
    expect(await store.load()).toHaveLength(1)
    await store.remove("u1")
    expect(await store.load()).toEqual([])
  })

  it("accepts any UploadPersistence implementation in the engine", async () => {
    let saveCount = 0
    let removeCount = 0
    const custom: UploadPersistence = {
      save: () => void saveCount++,
      load: () => [],
      remove: () => void removeCount++,
    }
    const t = new FakeTransport(8, 8)
    const u = new ResumableUpload(t, testFile(), "abc", {
      key: "abc",
      forceStaged: true,
      blockSize: 8,
      concurrency: 1,
    }, custom)
    u.start()
    await u.done

    expect(saveCount).toBeGreaterThan(0)
    expect(removeCount).toBe(1)
  })
})

describe("HestiaBlobClient — E2E", () => {
  const container = makeClient()

  describe("blob (download URL)", () => {
    it("composes download url", () => {
      const client = new HttpTransport("http://test.local", "/api")
      const blobs = new HestiaBlobClient(client, "/api")
      const url = blobs.blob("test-bucket", "b1")
      expect(url).toBe("http://test.local/api/system/blobs/blob/download/test-bucket/b1")
    })

    it("composes download url from custom baseUrl and prefix", () => {
      const customClient = new HttpTransport("http://other.local:9090", "/prefix")
      const customBlobs = new HestiaBlobClient(customClient, "/prefix")
      const url = customBlobs.blob("custom", "x")
      expect(url).toBe("http://other.local:9090/prefix/system/blobs/blob/download/custom/x")
    })
  })

  describe("namespace", () => {
    it("returns a BlobNamespace instance", () => {
      const ns = container.blobs.namespace("my-bucket")
      expect(ns).toBeInstanceOf(BlobNamespace)
      expect((ns as any).ns).toBe("my-bucket")
    })
  })

  describe("namespaces", () => {
    it("creates and deletes a namespace", async () => {
      const name = uniqueId("e2e-ns-lifecycle")
      const created = await container.blobs.createNamespace({ ns: name, display_name: "Lifecycle" })
      expect(created.id).toBe(name)
      expect(created.display_name).toBe("Lifecycle")

      const listed = await container.blobs.namespaces()
      expect(listed.some((n) => n.id === name)).toBe(true)

      await container.blobs.deleteNamespace(name)
      const after = await container.blobs.namespaces()
      expect(after.some((n) => n.id === name)).toBe(false)
    })
  })
})

describe("HttpTransport stream", () => {
  let client: HttpTransport

  beforeEach(() => {
    client = new HttpTransport("http://test.local", "/api")
    vi.clearAllMocks()
  })

  it("fires onError for network error", async () => {
    const mockFetch = vi.spyOn(globalThis, "fetch").mockRejectedValue(new Error("net error"))

    const handler = {
      onMessage: vi.fn(),
      onError: vi.fn(),
      onClose: vi.fn(),
    }

    await client.openStream("/test/stream", handler)
    expect(handler.onError).toHaveBeenCalled()
    expect(handler.onClose).not.toHaveBeenCalled()

    mockFetch.mockRestore()
  })

  it("fires onOpen when fetch succeeds", async () => {
    const stream = new ReadableStream({
      start(controller) {
        controller.enqueue(new TextEncoder().encode("data: hello\n\n"))
        controller.close()
      },
    })
    const mockResponse = new Response(stream, { status: 200 })
    const mockFetch = vi.spyOn(globalThis, "fetch").mockResolvedValue(mockResponse)

    const handler = {
      onMessage: vi.fn(),
      onError: vi.fn(),
      onOpen: vi.fn(),
      onClose: vi.fn(),
    }

    await client.openStream("/test/stream", handler)
    expect(handler.onOpen).toHaveBeenCalled()
    expect(handler.onMessage).toHaveBeenCalledWith("hello")
    expect(handler.onClose).toHaveBeenCalled()

    mockFetch.mockRestore()
  })

  it("sends transport default headers and same-origin credentials", async () => {
    const apiClient = new HttpTransport("http://test.local", "/api", undefined, {
      "X-Api-Key": "secret",
    })
    const stream = new ReadableStream({
      start(controller) {
        controller.close()
      },
    })
    const mockFetch = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValue(new Response(stream, { status: 200 }))

    await apiClient.openStream("/test/stream", { onMessage: vi.fn() })

    expect(mockFetch).toHaveBeenCalledWith(
      "http://test.local/api/test/stream",
      expect.objectContaining({
        method: "GET",
        credentials: "same-origin",
        headers: expect.objectContaining({
          Accept: "text/event-stream",
          "X-Api-Key": "secret",
        }),
      }),
    )

    mockFetch.mockRestore()
  })

  it("honours the credentials override for cross-origin streams", async () => {
    const stream = new ReadableStream({
      start(controller) {
        controller.close()
      },
    })
    const mockFetch = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValue(new Response(stream, { status: 200 }))

    await client.openStream("/test/stream", { onMessage: vi.fn() }, { credentials: "include" })

    expect(mockFetch).toHaveBeenCalledWith(
      "http://test.local/api/test/stream",
      expect.objectContaining({ credentials: "include" }),
    )

    mockFetch.mockRestore()
  })
})


describe("sha256Hex (secure context + insecure fallback)", () => {
  const enc = new TextEncoder()
  const knownAbc = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
  const knownEmpty = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

  afterEach(() => {
    delete (globalThis as any).__HESTIA_ALLOW_INSECURE_CRYPTO__
  })

  it("hashes with crypto.subtle when available", async () => {
    // Normal path — subtle must exist in the test environment (Node/Bun/Vitest).
    expect(typeof crypto?.subtle?.digest).toBe("function")
    const h = await sha256Hex(enc.encode("abc"))
    expect(h).toBe(knownAbc)
    expect(await sha256Hex(enc.encode(""))).toBe(knownEmpty)
  })

  it("falls back to pure-JS when subtle is missing and the dev flag is set", async () => {
    const realSubtle = crypto.subtle
    try {
      // Simulate non-secure context
      Object.defineProperty(crypto, "subtle", { value: undefined, configurable: true })
      ;(globalThis as any).__HESTIA_ALLOW_INSECURE_CRYPTO__ = true

      const h = await sha256Hex(enc.encode("abc"))
      expect(h).toBe(knownAbc)
      expect(await sha256Hex(enc.encode(""))).toBe(knownEmpty)
    } finally {
      Object.defineProperty(crypto, "subtle", { value: realSubtle, configurable: true })
    }
  })

  it("throws a clear error when subtle is missing and the dev flag is not set", async () => {
    const realSubtle = crypto.subtle
    try {
      Object.defineProperty(crypto, "subtle", { value: undefined, configurable: true })
      // flag intentionally unset

      await expect(sha256Hex(enc.encode("abc"))).rejects.toThrow(/secure context|crypto\.subtle|__HESTIA_ALLOW_INSECURE_CRYPTO__/i)
    } finally {
      Object.defineProperty(crypto, "subtle", { value: realSubtle, configurable: true })
    }
  })
})

describe("zero-byte uploads", () => {
  function client(): HestiaBlobClient {
    return new HestiaBlobClient({ dispatch: vi.fn(), routeUrl: vi.fn() } as any, "/api")
  }

  it("rejects upload() before dispatching", async () => {
    const transport = { dispatch: vi.fn(), routeUrl: vi.fn() }
    const ns = new HestiaBlobClient(transport as any, "/api").namespace("test")
    const file = new File([], "empty.txt", { type: "text/plain" })
    await expect(ns.upload(file, { key: "empty.txt" })).rejects.toMatchObject({
      code: "ZERO_BYTE_BLOB_INVALID",
    })
    expect(transport.dispatch).not.toHaveBeenCalled()
  })

  it("rejects createUpload() synchronously", () => {
    const file = new File([], "empty.txt", { type: "text/plain" })
    expect(() => client().namespace("test").createUpload(file)).toThrowError(
      /zero-byte blobs/,
    )
  })
})

describe("structural blob source", () => {
  function stubTransport(): any {
    return { dispatch: vi.fn(), routeUrl: vi.fn() }
  }

  function capability(overrides: Record<string, any> = {}): any {
    return {
      pick: vi.fn().mockResolvedValue([]),
      upload: vi.fn().mockResolvedValue(fakeDoc(1)),
      pickAndSave: vi.fn(),
      release: vi.fn().mockResolvedValue(undefined),
      url: (token: string) => `/_hestia/local/${token}`,
      ...overrides,
    }
  }

  function picked(token: string, name: string, size = 1): any {
    return {
      token,
      name,
      size,
      content_type: "application/octet-stream",
      last_modified: 42,
    }
  }

  it("picks lazy references and uploads them through the host", async () => {
    const upload = vi.fn().mockResolvedValue(fakeDoc(3))
    const release = vi.fn().mockResolvedValue(undefined)
    const pick = vi.fn().mockResolvedValue([picked("t1", "a.bin", 3)])
    const client = new HestiaBlobClient(stubTransport(), "/api", undefined, {
      pick,
      upload,
      pickAndSave: vi.fn(),
      release,
    })
    const ns = client.namespace("avatars")
    expect(ns.canHoldLocally()).toBe(true)
    expect(ns.canPick()).toBe(true)

    const [source] = await ns.pick()
    expect(source!.name).toBe("a.bin")
    expect(source!.size).toBe(3)
    expect(source!.lastModified).toBe(42)
    expect((source as LocalBlobReference).url).toBe("/_hestia/local/t1")

    const doc = await ns.upload(source!, { key: "a.bin" })
    expect(doc?.size).toBe(3)
    expect(upload).toHaveBeenCalledWith(
      expect.objectContaining({ token: "t1", ns: "avatars", key: "a.bin" }),
    )
    expect(release).toHaveBeenCalledWith("t1")
  })

  it("switches a file to HTTP when prepare returns new bytes", async () => {
    const transport = stubTransport()
    transport.dispatch.mockResolvedValue({ data: { data: fakeDoc(5) } })
    const upload = vi.fn()
    const release = vi.fn().mockResolvedValue(undefined)
    const cap = capability({ upload, release })
    const client = new HestiaBlobClient(transport, "/api", undefined, cap)
    const ns = client.namespace("avatars")
    const source = new LocalBlobReference(
      cap,
      "t2",
      "a.bin",
      3,
      "text/plain",
      1,
    )

    const doc = await ns.upload(source, {
      key: "a.bin",
      prepare: async () => new Blob(["hello"], { type: "text/plain" }),
    })

    expect(doc?.size).toBe(5)
    expect(upload).not.toHaveBeenCalled()
    expect(transport.dispatch).toHaveBeenCalledWith(
      "system:blobs:blob:upload",
      expect.objectContaining({ payload: expect.any(Blob) }),
    )
    expect(release).toHaveBeenCalledWith("t2")
  })

  it("uploads an array with per-file results and batch progress", async () => {
    const upload = vi.fn().mockImplementation(async ({ token }: { token: string }) => {
      if (token === "bad") throw new Error("boom")
      return fakeDoc(1)
    })
    const release = vi.fn().mockResolvedValue(undefined)
    const pick = vi
      .fn()
      .mockResolvedValue([picked("a", "a.txt"), picked("bad", "bad.txt")])
    const client = new HestiaBlobClient(stubTransport(), "/api", undefined, {
      pick,
      upload,
      pickAndSave: vi.fn(),
      release,
    })
    const ns = client.namespace("avatars")
    const sources = await ns.pick({ multiple: true })
    const onBatchProgress = vi.fn()

    const results = await ns.upload(sources, { onBatchProgress })

    expect(results).toHaveLength(2)
    expect(results[0]!.document?.size).toBe(1)
    expect(results[1]!.error?.message).toContain("boom")
    expect(onBatchProgress).toHaveBeenCalled()
    expect(release).toHaveBeenCalledWith("a")
    expect(release).toHaveBeenCalledWith("bad")
  })

  it("pickAndUpload returns a document, an array, or undefined", async () => {
    const upload = vi.fn().mockResolvedValue(fakeDoc(1))
    const pick = vi
      .fn()
      .mockResolvedValueOnce([picked("s", "one.txt")])
      .mockResolvedValueOnce([picked("a", "a.txt"), picked("b", "b.txt")])
      .mockResolvedValueOnce([])
    const client = new HestiaBlobClient(stubTransport(), "/api", undefined, {
      pick,
      upload,
      pickAndSave: vi.fn(),
      release: vi.fn(),
    })
    const ns = client.namespace("avatars")

    const one = await ns.pickAndUpload({ key: "one.txt" })
    expect(Array.isArray(one)).toBe(false)
    expect((one as Document<BlobMeta>).size).toBe(1)

    const many = await ns.pickAndUpload({ multiple: true })
    expect(Array.isArray(many)).toBe(true)
    expect(many).toHaveLength(2)

    expect(await ns.pickAndUpload()).toBeUndefined()
  })

  it("reads a slice with a Range header", async () => {
    const fetchMock = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValue(new Response(new Uint8Array([5, 6]), { status: 206 }))
    const cap = capability()
    const ref = new LocalBlobReference(
      cap,
      "t",
      "big.bin",
      10,
      "application/octet-stream",
      0,
      2,
      4,
    )

    expect(ref.size).toBe(2)
    await ref.arrayBuffer()
    expect(fetchMock).toHaveBeenCalledWith(
      "/_hestia/local/t",
      expect.objectContaining({ headers: { Range: "bytes=2-3" } }),
    )

    fetchMock.mockRestore()
  })

  it("guards in-memory reads of huge local files", async () => {
    const ref = new LocalBlobReference(
      capability(),
      "t",
      "huge.bin",
      100,
      "application/octet-stream",
      0,
    )
    await expect(ref.blob(10)).rejects.toThrow(/use stream\(\) or slice\(\)/)
    await expect(ref.arrayBuffer(10)).rejects.toThrow(/use stream\(\) or slice\(\)/)
  })

  it("previews a native reference with its token URL", () => {
    const ref = new LocalBlobReference(
      capability(),
      "tok",
      "a.bin",
      1,
      "application/octet-stream",
      0,
    )
    const preview = previewUrl(ref)
    expect(preview.url).toBe("/_hestia/local/tok")
    preview.revoke()
  })

  it("releases references that are not uploaded", async () => {
    const release = vi.fn().mockResolvedValue(undefined)
    const client = new HestiaBlobClient(stubTransport(), "/api", undefined, {
      pick: vi.fn().mockResolvedValue([picked("x", "x.txt")]),
      upload: vi.fn(),
      pickAndSave: vi.fn(),
      release,
    })
    const ns = client.namespace("avatars")
    const [source] = await ns.pick()
    await releaseBlobSource(source)
    expect(release).toHaveBeenCalledWith("x")
  })

  it("rejects native transfer when the host has no capability", async () => {
    const transport = stubTransport()
    transport.dispatch.mockResolvedValue({ data: new Blob(["x"]) })
    const ns = new BlobNamespace(transport, "avatars")
    expect(ns.canHoldLocally()).toBe(false)
    expect(ns.canPick()).toBe(false)
    await expect(ns.pickAndSave({ key: "a.bin" })).rejects.toThrow(/cannot save a Blob to disk/)
  })
})

