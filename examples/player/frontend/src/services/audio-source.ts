import type { HestiaClient } from "@asaidimu/hestia";
import type { BlobRef } from "../domain/types";

/**
 * How a stored {@link BlobRef} becomes something an `<audio>` element can play.
 *
 * - `"url"`: hand the blob route straight to `<audio>`. The browser streams
 *   and seeks with HTTP range requests, so this only seeks if the server
 *   answers `Range` with `206 Partial Content`.
 * - `"download"`: read the whole blob through the SDK and play it from an
 *   object URL. Seeking always works, but playback starts only after the full
 *   file has downloaded and the file is held in memory.
 * - `"auto"`: probe the server once. Stream when it supports ranges, otherwise
 *   fall back to `"download"`.
 */
export type AudioMode = "auto" | "download" | "url";

export interface AudioSourceResolver {
  /** Resolve a blob to a playable URL. Safe to call repeatedly. */
  resolve(ref: BlobRef): Promise<string>;
  /** Free the object URL for one blob, if any. */
  release(ref: BlobRef): void;
  /** Free every object URL this resolver created. */
  dispose(): void;
}

/**
 * Downloaded files kept in memory at once. The most recently resolved one is
 * the one playing, so a small cap only ever evicts audio that is no longer
 * needed; it stops a long listening session from holding every file it played.
 */
const MAX_CACHED_DOWNLOADS = 4;

function cacheKey(ref: BlobRef): string {
  return `${ref.namespace}/${ref.key}`;
}

/**
 * Whether a `<audio>` element can load this URL directly.
 *
 * On Linux, WebKitGTK delegates media playback to GStreamer, which only knows
 * the standard schemes (http/https/blob/file). Wails serves the app from a
 * custom scheme (`wails://`), which `fetch` and `<img>` can read but GStreamer
 * cannot open: the media element fails with `MEDIA_ERR_SRC_NOT_SUPPORTED`
 * ("This operation is not supported"). See wailsapp/wails#4412.
 *
 * Relative URLs are resolved against the current document, so a browser dev
 * server (`http:`) still streams normally.
 */
function isDirectlyPlayable(url: string): boolean {
  try {
    const { protocol } = new URL(url, window.location.href);
    return (
      protocol === "http:" ||
      protocol === "https:" ||
      protocol === "blob:" ||
      protocol === "file:"
    );
  } catch {
    return true;
  }
}

/**
 * Ask the server for the first byte of a file. Returns `true` for a proper
 * `206`, `false` if the server ignored `Range` and sent the whole file, and
 * `null` when the answer is inconclusive (network error, 401, 404), so the
 * caller can try again later instead of caching a wrong answer.
 */
async function probeRangeSupport(url: string): Promise<boolean | null> {
  try {
    const response = await fetch(url, { headers: { Range: "bytes=0-0" } });
    // Do not download the whole file just to learn a header.
    void response.body?.cancel().catch(() => {});
    if (response.status === 206) {
      return /^bytes\s/i.test(response.headers.get("Content-Range") ?? "");
    }
    return response.status === 200 ? false : null;
  } catch {
    return null;
  }
}

export function createAudioSourceResolver(
  api: HestiaClient,
  mode: AudioMode,
): AudioSourceResolver {
  // In-flight and settled downloads, so concurrent resolves share one request.
  const objectUrls = new Map<string, Promise<string>>();
  let rangeSupport: boolean | undefined;

  function revoke(pending: Promise<string>): void {
    void pending.then((url) => URL.revokeObjectURL(url)).catch(() => {});
  }

  function download(ref: BlobRef): Promise<string> {
    const id = cacheKey(ref);
    const cached = objectUrls.get(id);
    if (cached) {
      // Refresh recency so the playing file is never the one evicted.
      objectUrls.delete(id);
      objectUrls.set(id, cached);
      return cached;
    }

    const pending = api.blobs
      .namespace(ref.namespace)
      .download(ref.key)
      .then((blob) => URL.createObjectURL(blob))
      .catch((error: unknown) => {
        // Do not cache failures; allow a later retry.
        objectUrls.delete(id);
        throw error;
      });

    objectUrls.set(id, pending);
    while (objectUrls.size > MAX_CACHED_DOWNLOADS) {
      const oldest = objectUrls.keys().next().value;
      if (oldest === undefined) break;
      const evicted = objectUrls.get(oldest);
      objectUrls.delete(oldest);
      if (evicted) revoke(evicted);
    }
    return pending;
  }

  async function streamable(url: string): Promise<boolean> {
    if (rangeSupport !== undefined) return rangeSupport;
    const answer = await probeRangeSupport(url);
    if (answer === null) return true; // inconclusive: try streaming, probe again next time
    rangeSupport = answer;
    return answer;
  }

  return {
    async resolve(ref) {
      if (mode === "download") return download(ref);

      // Prefer the host's streaming URL. On desktop this is a token-protected
      // loopback HTTP endpoint because the app's custom scheme (wails://) is
      // not understood by the platform media backend (GStreamer). It supports
      // Range, so large files stream and seek without entering JavaScript.
      const url = await api.blobs
        .namespace(ref.namespace)
        .streamUrl(ref.key);

      // A host with no streaming endpoint may still expose a custom scheme
      // that fetch can read but the media backend cannot. Play a blob URL
      // rather than handing over an unplayable URL.
      if (!isDirectlyPlayable(url)) return download(ref);
      if (mode === "url") return url;
      return (await streamable(url)) ? url : download(ref);
    },

    release(ref) {
      const id = cacheKey(ref);
      const pending = objectUrls.get(id);
      if (!pending) return;
      objectUrls.delete(id);
      revoke(pending);
    },

    dispose() {
      for (const pending of objectUrls.values()) revoke(pending);
      objectUrls.clear();
    },
  };
}
