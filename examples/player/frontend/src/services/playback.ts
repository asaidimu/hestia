import type { MediaKind, PlaybackState } from "../domain/types";
import { toItem, type Filter, type Item } from "../lib/entity";
import type { Backend } from "./hestia";

function mediaFilter(userId: string, kind: MediaKind, mediaId: string): Filter<PlaybackState> {
  return {
    operator: "and",
    conditions: [
      { field: "userId", operator: "eq", value: userId },
      { field: "mediaKind", operator: "eq", value: kind },
      { field: "mediaId", operator: "eq", value: mediaId },
    ],
  };
}

export function userFilter(userId: string): Filter<PlaybackState> {
  return { field: "userId", operator: "eq", value: userId };
}

export type ProgressSaver = (
  kind: MediaKind,
  mediaId: string,
  positionSec: number,
  durationSec: number,
  completed: boolean,
) => Promise<void>;

/**
 * Saves resume points as one document per user and media item. Saves for the
 * same item run one after another so two quick saves cannot both decide the
 * document is missing and create duplicates. Failures are swallowed: losing a
 * resume point must never interrupt playback.
 */
export function createProgressSaver(
  backend: Backend,
  onSaved: (saved: Item<PlaybackState>) => void,
): ProgressSaver {
  const chains = new Map<string, Promise<void>>();

  return (kind, mediaId, positionSec, durationSec, completed) => {
    const chainKey = `${kind}:${mediaId}`;
    const previous = chains.get(chainKey) ?? Promise.resolve();

    const next = previous
      .then(async () => {
        const store = backend.stores.playbackState;
        const data: PlaybackState = {
          userId: backend.userId,
          mediaKind: kind,
          mediaId,
          positionSec: Math.round(positionSec),
          durationSec: Math.round(durationSec),
          completed,
          updatedAt: new Date().toISOString(),
        };
        const found = await store.find({
          filters: mediaFilter(backend.userId, kind, mediaId),
          pagination: { type: "offset", offset: 0, limit: 1 },
        });
        const existing = found.data[0];
        const saved = existing
          ? await store.update({ id: existing._id_, data })
          : await store.create({ data });
        if (saved) onSaved(toItem(saved));
      })
      .catch(() => {});

    chains.set(chainKey, next);
    return next;
  };
}
