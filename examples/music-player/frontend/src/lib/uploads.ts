import { releaseBlobSource, type BlobPickOptions, type HestiaClient } from "@asaidimu/hestia";
import type { BlobRef } from "../domain/types";

function extensionOf(fileName: string): string {
  const match = /\.([a-z0-9]{1,8})$/i.exec(fileName);
  return match ? `.${match[1].toLowerCase()}` : "";
}

/** A unique blob key such as `tracks/3f2c…-.mp3`. */
export function makeBlobKey(prefix: string, file: File): string {
  return `${prefix}/${crypto.randomUUID()}${extensionOf(file.name)}`;
}

export interface PickFilesOptions extends BlobPickOptions {
  /** Namespace whose host capability opens the picker. */
  namespace: string;
}

/**
 * Open the platform file picker and return ordinary `File` objects.
 *
 * On desktop (Wails) this uses the native dialog through the SDK's local-blob
 * capability; in a browser the SDK falls back to a hidden file input. The
 * picked sources are materialised into `File`s so the existing UI can preview
 * and probe them, then the host-held tokens are released.
 */
export async function pickFiles(api: HestiaClient, options: PickFilesOptions): Promise<File[]> {
  const { namespace, ...pickOptions } = options;
  const sources = await api.blobs.namespace(namespace).pick(pickOptions);
  const files: File[] = [];
  try {
    for (const source of sources) {
      const bytes = await source.arrayBuffer();
      files.push(
        new File([bytes], source.name, {
          type: source.type,
          lastModified: source.lastModified,
        }),
      );
    }
  } finally {
    await Promise.all(sources.map((source) => releaseBlobSource(source)));
  }
  return files;
}

/**
 * Upload one file to a blob namespace. Large files use the SDK's resumable,
 * chunked protocol automatically; `onProgress` receives a fraction in [0, 1].
 */
export async function uploadBlob(
  api: HestiaClient,
  namespace: string,
  prefix: string,
  file: File,
  onProgress?: (fraction: number) => void,
): Promise<BlobRef> {
  const key = makeBlobKey(prefix, file);
  await api.blobs.namespace(namespace).upload(file, {
    key,
    contentType: file.type || "application/octet-stream",
    overwrite: false,
    onProgress: (info) => onProgress?.(info.percent),
  });
  return { namespace, key };
}

/** Best-effort blob removal; a missing blob is not an error worth surfacing. */
export async function deleteBlob(api: HestiaClient, ref: BlobRef | undefined): Promise<void> {
  if (!ref) return;
  try {
    await api.blobs.namespace(ref.namespace).delete(ref.key);
  } catch {
    /* the document is already gone; an orphaned blob is harmless */
  }
}

/** Read an audio file's length in seconds from its metadata. Resolves 0 if unreadable. */
export function readAudioDuration(file: File): Promise<number> {
  return new Promise((resolve) => {
    const url = URL.createObjectURL(file);
    const probe = new Audio();
    let settled = false;

    const finish = (seconds: number) => {
      if (settled) return;
      settled = true;
      window.clearTimeout(timer);
      probe.removeAttribute("src");
      probe.load();
      URL.revokeObjectURL(url);
      resolve(Number.isFinite(seconds) ? Math.round(seconds) : 0);
    };

    const timer = window.setTimeout(() => finish(0), 10_000);
    probe.preload = "metadata";
    probe.addEventListener("loadedmetadata", () => finish(probe.duration), { once: true });
    probe.addEventListener("error", () => finish(0), { once: true });
    probe.src = url;
  });
}

/** "03 - My Song.mp3" becomes "My Song". */
export function titleFromFileName(fileName: string): string {
  return fileName
    .replace(/\.[a-z0-9]{1,8}$/i, "")
    .replace(/^\s*\d{1,3}\s*[-._)]\s*/, "")
    .replace(/[_]+/g, " ")
    .trim();
}
