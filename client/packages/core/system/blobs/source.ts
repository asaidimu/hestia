import { SystemError } from "@asaidimu/utils-error"
import type {
    BlobPickOptions,
    BlobSource,
    LocalBlobCapability,
    LocalBlobPickResult,
} from "./types"

/** Default mount point for host-held file tokens. */
export const LOCAL_BLOB_URL_PREFIX = "/_hestia/local/"

/**
 * In-memory reads above this size are refused. `stream()` and `slice()` are the
 * safe paths; a multi-gigabyte `blob()` would otherwise pull the whole file
 * into the webview.
 */
export const DEFAULT_LOCAL_BLOB_MAX_BYTES = 512 * 1024 * 1024

const LOCAL_BLOB_BRAND = Symbol.for("@asaidimu/hestia.LocalBlobReference")
const WEB_BLOB_BRAND = Symbol.for("@asaidimu/hestia.WebBlobSource")

// Bun's `File`/`Blob` declarations omit `slice`, but it exists at runtime.
interface SlicableBlob {
    slice(start?: number, end?: number, contentType?: string): Blob
}

function sliceBlob(blob: Blob, start?: number, end?: number, contentType?: string): Blob {
    const slicer = (blob as unknown as SlicableBlob).slice
    if (typeof slicer !== "function") {
        throw new SystemError({
            code: "SLICE_UNAVAILABLE",
            message: "this Blob implementation does not support slice()",
        })
    }
    return slicer.call(blob, start, end, contentType)
}

function browserDocument(): any {
    return (globalThis as any).document
}

/** A `File`/`Blob` adapted to the structural source surface. */
export class WebBlobSource implements BlobSource {
    readonly [WEB_BLOB_BRAND] = true

    constructor(
        private readonly file: Blob,
        readonly name: string = (file as File).name ?? "blob",
        readonly lastModified: number = (file as File).lastModified ?? Date.now(),
    ) {}

    get size(): number {
        return this.file.size
    }

    get type(): string {
        return this.file.type
    }

    slice(start?: number, end?: number, contentType?: string): WebBlobSource {
        return new WebBlobSource(
            sliceBlob(this.file, start, end, contentType),
            this.name,
            this.lastModified,
        )
    }

    stream(): ReadableStream<Uint8Array> {
        return this.file.stream() as ReadableStream<Uint8Array>
    }

    arrayBuffer(): Promise<ArrayBuffer> {
        return this.file.arrayBuffer()
    }

    blob(): Promise<Blob> {
        return Promise.resolve(this.file)
    }

    /** The wrapped browser object, used by `previewUrl`. */
    raw(): Blob {
        return this.file
    }
}

/**
 * A file the host holds after a native pick. Bytes are fetched from the token
 * URL only when the caller reads them, and slices are served with HTTP Range.
 */
export class LocalBlobReference implements BlobSource {
    readonly [LOCAL_BLOB_BRAND] = true

    constructor(
        private readonly capability: LocalBlobCapability,
        readonly token: string,
        readonly name: string,
        private readonly wholeSize: number,
        readonly type: string,
        readonly lastModified: number,
        private readonly start: number = 0,
        private readonly end: number = wholeSize,
    ) {}

    get size(): number {
        return Math.max(0, this.end - this.start)
    }

    /** True when this reference covers the entire picked file. */
    get isWholeFile(): boolean {
        return this.start === 0 && this.end === this.wholeSize
    }

    /** URL the host serves the bytes from. */
    get url(): string {
        const base =
            this.capability.url?.(this.token) ??
            `${LOCAL_BLOB_URL_PREFIX}${encodeURIComponent(this.token)}`
        return base
    }

    slice(start?: number, end?: number, contentType?: string): LocalBlobReference {
        const relStart = start ?? 0
        const relEnd = end ?? this.size
        const absStart = this.start + Math.max(0, Math.min(relStart, this.size))
        const absEnd = this.start + Math.max(absStart - this.start, Math.min(relEnd, this.size))
        return new LocalBlobReference(
            this.capability,
            this.token,
            this.name,
            this.wholeSize,
            contentType ?? this.type,
            this.lastModified,
            absStart,
            absEnd,
        )
    }

    stream(): ReadableStream<Uint8Array> {
        let reader: any
        const started = this.fetchResponse().then((res) => {
            if (!res.body) {
                throw new SystemError({
                    code: "BLOB_READ_FAILED",
                    message: "the host returned no body for the picked file",
                })
            }
            reader = res.body.getReader()
        })

        return new ReadableStream<Uint8Array>({
            async pull(controller) {
                try {
                    await started
                    const { done, value } = await reader!.read()
                    if (done) controller.close()
                    else if (value) controller.enqueue(value)
                } catch (err) {
                    controller.error(err)
                }
            },
            cancel(reason) {
                void started.then(() => reader?.cancel(reason)).catch(() => {})
            },
        })
    }

    async arrayBuffer(maxBytes = DEFAULT_LOCAL_BLOB_MAX_BYTES): Promise<ArrayBuffer> {
        this.assertInMemoryRead(maxBytes)
        const res = await this.fetchResponse()
        return res.arrayBuffer()
    }

    async blob(maxBytes = DEFAULT_LOCAL_BLOB_MAX_BYTES): Promise<Blob> {
        this.assertInMemoryRead(maxBytes)
        const buf = await this.arrayBuffer(maxBytes)
        return new Blob([buf], { type: this.type })
    }

    /** Forget the token on the host. Idempotent. */
    async release(): Promise<void> {
        await this.capability.release(this.token)
    }

    private assertInMemoryRead(maxBytes: number): void {
        if (this.size > maxBytes) {
            throw new SystemError({
                code: "BLOB_TOO_LARGE_FOR_MEMORY",
                message: `refusing to read ${this.size} bytes into memory (limit ${maxBytes}); use stream() or slice()`,
            })
        }
    }

    private fetchResponse(): Promise<Response> {
        const headers: Record<string, string> = {}
        if (!this.isWholeFile) {
            headers["Range"] = `bytes=${this.start}-${Math.max(this.start, this.end - 1)}`
        }
        return fetch(this.url, {
            headers,
            cache: "no-store",
            credentials: "same-origin",
        }).then((res) => {
            if (!res.ok && res.status !== 206) {
                throw new SystemError({
                    code: res.status === 410 ? "PICK_EXPIRED" : "BLOB_READ_FAILED",
                    message: `could not read the picked file (HTTP ${res.status})`,
                })
            }
            return res
        })
    }
}

export interface PreviewHandle {
    url: string
    revoke(): void
}

/**
 * A URL suitable for `<audio>`, `<video>`, `<img>` or `<a download>`. Native
 * references return their token URL (served with Range by the host); web
 * sources return an object URL that the caller must revoke.
 */
export function previewUrl(source: BlobSource | Blob): PreviewHandle {
    if (isLocalBlobReference(source)) {
        return { url: source.url, revoke() {} }
    }
    let raw: Blob
    if (source instanceof WebBlobSource) {
        raw = source.raw()
    } else if (typeof Blob !== "undefined" && source instanceof Blob) {
        raw = source
    } else {
        throw new SystemError({
            code: "PREVIEW_UNAVAILABLE",
            message: "previewUrl needs a browser Blob, a File, or a native local reference",
        })
    }
    if (typeof URL === "undefined" || typeof URL.createObjectURL !== "function") {
        throw new SystemError({
            code: "PREVIEW_UNAVAILABLE",
            message: "URL.createObjectURL is unavailable in this environment",
        })
    }
    const url = URL.createObjectURL(raw)
    return { url, revoke: () => URL.revokeObjectURL(url) }
}

/** True for a host-held reference (brand-based, so bundling does not matter). */
export function isLocalBlobReference(value: unknown): value is LocalBlobReference {
    return !!value && (value as Record<symbol, unknown>)[LOCAL_BLOB_BRAND] === true
}

/** True for a source that already implements the structural surface. */
export function isBlobSource(value: unknown): value is BlobSource {
    if (isLocalBlobReference(value) || (value as any)?.[WEB_BLOB_BRAND] === true) {
        return true
    }
    const candidate = value as Partial<BlobSource> | null
    return (
        !!candidate &&
        typeof candidate.name === "string" &&
        typeof candidate.size === "number" &&
        typeof candidate.type === "string" &&
        typeof candidate.lastModified === "number" &&
        typeof candidate.slice === "function" &&
        typeof candidate.stream === "function" &&
        typeof candidate.arrayBuffer === "function" &&
        typeof candidate.blob === "function"
    )
}

/** Wrap a browser `File`/`Blob`, or pass an existing source through. */
export function toBlobSource(value: BlobSource | Blob): BlobSource {
    if (isBlobSource(value)) return value
    if (typeof Blob !== "undefined" && value instanceof Blob) {
        return new WebBlobSource(value)
    }
    throw new SystemError({
        code: "INVALID_BLOB_SOURCE",
        message: "expected a BlobSource, File or Blob",
    })
}

/** Materialise a source as a Blob (used by the HTTP direct-upload path). */
export async function toBlob(value: BlobSource | Blob): Promise<Blob> {
    if (typeof Blob !== "undefined" && value instanceof Blob) return value
    return (value as BlobSource).blob()
}

/** Turn a source or array of sources into an array. */
export function asSourceArray(source: BlobSource | BlobSource[]): BlobSource[] {
    return Array.isArray(source) ? source : [source]
}

/**
 * Default destination key: the final path segment, with characters that are
 * unsafe in a blob key replaced by `_`.
 */
export function defaultBlobKey(name: string): string {
    const base = name.split(/[\\/]/).pop() || name
    const cleaned = base.replace(/[^\p{L}\p{N}._\- ]+/gu, "_").trim()
    return cleaned || "blob"
}

/** Release a source if it is host-held. Never throws. */
export async function releaseBlobSource(source: BlobSource | undefined): Promise<void> {
    if (!source || !isLocalBlobReference(source)) return
    try {
        await source.release()
    } catch {
        // Best effort: the token also has a TTL on the host.
    }
}

/**
 * Open a browser file picker. Resolves to an empty array when the user cancels.
 * Native hosts implement `LocalBlobCapability.pick` instead.
 */
export function pickWebSources(options: BlobPickOptions = {}): Promise<BlobSource[]> {
    const doc = browserDocument()
    if (!doc || typeof doc.createElement !== "function") {
        throw new SystemError({
            code: "PICKER_UNAVAILABLE",
            message: "no browser file picker is available in this environment",
        })
    }

    return new Promise<BlobSource[]>((resolve) => {
        const input = doc.createElement("input")
        input.type = "file"
        input.multiple = !!options.multiple
        if (options.accept) input.accept = options.accept
        input.style.display = "none"

        let settled = false
        const finish = (sources: BlobSource[]) => {
            if (settled) return
            settled = true
            input.remove()
            resolve(sources)
        }

        input.onchange = () => {
            const files = Array.from(input.files ?? []) as File[]
            finish(files.map((file) => new WebBlobSource(file)))
        }
        input.addEventListener("cancel", () => finish([]))
        doc.body.appendChild(input)
        input.click()
    })
}

/** Save a Blob through the browser's download flow. */
export function saveBlobToDisk(blob: Blob, name: string): void {
    const doc = browserDocument()
    if (!doc || typeof URL === "undefined" || typeof URL.createObjectURL !== "function") {
        throw new SystemError({
            code: "SAVE_UNAVAILABLE",
            message: "this environment cannot save a Blob to disk",
        })
    }
    const url = URL.createObjectURL(blob)
    const anchor = doc.createElement("a")
    anchor.href = url
    anchor.download = name
    anchor.style.display = "none"
    doc.body.appendChild(anchor)
    anchor.click()
    anchor.remove()
    setTimeout(() => URL.revokeObjectURL(url), 0)
}

/** Build a host-held reference from a pick result. */
export function localBlobReference(
    capability: LocalBlobCapability,
    picked: LocalBlobPickResult,
): LocalBlobReference {
    return new LocalBlobReference(
        capability,
        picked.token,
        picked.name,
        picked.size,
        picked.content_type,
        picked.last_modified ?? Date.now(),
    )
}
