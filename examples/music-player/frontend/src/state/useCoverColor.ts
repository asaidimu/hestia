import { useEffect, useState } from "react";
import type { BlobRef } from "../domain/types";
import { dominantColor, fallbackGlow, toGlow } from "../lib/color";
import type { QueueItem } from "./player";
import { useBackend } from "./backend";
import { useCatalog } from "./catalog";

/**
 * A CSS colour drawn from the artwork, for tinting headers and the ambient
 * glow. Returns an id-based colour immediately, then swaps in the sampled one.
 */
export function useCoverColor(blob: BlobRef | undefined, seed: string): string {
  const backend = useBackend();
  const fallback = fallbackGlow(seed);
  const url = blob ? backend.api.blobs.blob(blob.namespace, blob.key) : null;
  const [sampled, setSampled] = useState<{ url: string; color: string } | null>(null);

  useEffect(() => {
    if (!url) return;
    let cancelled = false;
    void dominantColor(url).then((rgb) => {
      if (!cancelled && rgb) setSampled({ url, color: toGlow(rgb) });
    });
    return () => {
      cancelled = true;
    };
  }, [url]);

  return sampled && sampled.url === url ? sampled.color : fallback;
}

/** The id that seeds an item's fallback cover, matching the one used on its album or show page. */
export function useCoverSeed(item: QueueItem | null): string {
  const catalog = useCatalog();
  if (!item) return "idle";
  if (item.kind === "episode") {
    return catalog.episodeById.get(item.mediaId)?.showId ?? item.mediaId;
  }
  return catalog.trackById.get(item.mediaId)?.albumId ?? item.mediaId;
}
