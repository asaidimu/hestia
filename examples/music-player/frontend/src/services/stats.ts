import type { MediaKind, PlayStat } from "../domain/types";
import { toItem, type Filter, type Item } from "../lib/entity";
import type { Backend } from "./hestia";

function statFilter(userId: string, kind: MediaKind, mediaId: string): Filter<PlayStat> {
  return {
    operator: "and",
    conditions: [
      { field: "userId", operator: "eq", value: userId },
      { field: "mediaKind", operator: "eq", value: kind },
      { field: "mediaId", operator: "eq", value: mediaId },
    ],
  };
}

export type PlayRecorder = (kind: MediaKind, mediaId: string) => Promise<void>;

/**
 * Counts one play for one listener. Recording for the same item is serialised
 * so two quick plays cannot both see "no document yet" and create duplicates,
 * and a failure is swallowed: losing a count must never disturb playback.
 */
export function createPlayRecorder(
  backend: Backend,
  onSaved: (saved: Item<PlayStat>) => void,
): PlayRecorder {
  const chains = new Map<string, Promise<void>>();

  return (kind, mediaId) => {
    const key = `${kind}:${mediaId}`;
    const previous = chains.get(key) ?? Promise.resolve();

    const next = previous
      .then(async () => {
        const store = backend.stores.playStats;
        const now = new Date().toISOString();
        const found = await store.find({
          filters: statFilter(backend.userId, kind, mediaId),
          pagination: { type: "offset", offset: 0, limit: 1 },
        });
        const existing = found.data[0];
        const saved = existing
          ? await store.update({
              id: existing._id_,
              data: { playCount: existing.playCount + 1, lastPlayedAt: now },
            })
          : await store.create({
              data: {
                userId: backend.userId,
                mediaKind: kind,
                mediaId,
                playCount: 1,
                firstPlayedAt: now,
                lastPlayedAt: now,
              },
            });
        if (saved) onSaved(toItem(saved));
      })
      .catch(() => {});

    chains.set(key, next);
    return next;
  };
}
