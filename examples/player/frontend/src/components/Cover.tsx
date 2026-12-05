import { useState } from "react";
import { Disc3, ListMusic, Mic2, User } from "lucide-react";
import type { BlobRef } from "../domain/types";
import { coverBackground } from "../lib/gradient";
import { useBackend } from "../state/backend";

export type CoverKind = "music" | "podcast" | "artist" | "playlist";

interface CoverProps {
  blob?: BlobRef;
  /** Stable id used to pick the fallback gradient. */
  seed: string;
  kind?: CoverKind;
  round?: boolean;
  /** Size class such as `cover-sm`; by default the cover fills its container. */
  className?: string;
}

const ICONS = { music: Disc3, podcast: Mic2, artist: User, playlist: ListMusic } as const;

export function Cover({ blob, seed, kind = "music", round, className }: CoverProps) {
  const backend = useBackend();
  const [failedKey, setFailedKey] = useState<string | null>(null);

  const blobKey = blob ? `${blob.namespace}/${blob.key}` : null;
  const url = blob && blobKey !== failedKey ? backend.api.blobs.blob(blob.namespace, blob.key) : null;
  const Icon = ICONS[kind];
  const classes = ["cover", round ? "cover-round" : "", className ?? ""].filter(Boolean).join(" ");

  return (
    <div className={classes} style={{ background: coverBackground(seed) }}>
      {url ? (
        <img src={url} alt="" loading="lazy" onError={() => setFailedKey(blobKey)} />
      ) : (
        <Icon aria-hidden="true" />
      )}
    </div>
  );
}
