import { useMemo } from "react";
import type { Like } from "../domain/types";
import { runBatch, summarizeBatch } from "../lib/batch";
import { messageOf, toItem, type Item } from "../lib/entity";
import { useToast } from "../ui/toast";
import { useBackend } from "./backend";
import { useCatalog } from "./catalog";

export interface LikeActions {
  /** Whether likes can be used at all (the collection exists on the server). */
  available: boolean;
  isLiked(trackId: string): boolean;
  /** Like or unlike many tracks at once. Resolves with how many changed. */
  setLiked(
    trackIds: readonly string[],
    liked: boolean,
    onProgress?: (done: number, total: number) => void,
  ): Promise<number>;
  toggle(trackId: string): Promise<void>;
}

/** Likes for the signed-in listener, with optimistic bulk updates. */
export function useLikes(): LikeActions {
  const backend = useBackend();
  const catalog = useCatalog();
  const toast = useToast();

  return useMemo<LikeActions>(() => {
    const available = catalog.features.likes;
    const store = backend.stores.likes;

    async function setLiked(
      trackIds: readonly string[],
      liked: boolean,
      onProgress?: (done: number, total: number) => void,
    ): Promise<number> {
      if (!available) {
        toast.notify("Likes need setup: open Studio, then Backend setup.");
        return 0;
      }
      const unique = [...new Set(trackIds)];

      if (liked) {
        const todo = unique.filter((id) => !catalog.likedTrackIds.has(id));
        if (todo.length === 0) return 0;
        const created: Item<Like>[] = [];
        const result = await runBatch(
          todo,
          async (trackId) => {
            const doc = await store.create({
              data: { userId: backend.userId, trackId, likedAt: new Date().toISOString() },
            });
            if (doc) created.push(toItem(doc));
          },
          { onProgress },
        );
        catalog.patchLikes(created, []);
        toast.notify(summarizeBatch(result, "Liked", "song"));
        return result.succeeded.length;
      }

      const existing = unique
        .map((id) => catalog.likeByTrack.get(id))
        .filter((like) => like !== undefined);
      if (existing.length === 0) return 0;
      const removed: string[] = [];
      const result = await runBatch(
        existing,
        async (like) => {
          await store.delete(like.id);
          removed.push(like.id);
        },
        { onProgress },
      );
      catalog.patchLikes([], removed);
      toast.notify(summarizeBatch(result, "Removed", "like"));
      return result.succeeded.length;
    }

    return {
      available,
      isLiked: (trackId) => catalog.likedTrackIds.has(trackId),
      setLiked,
      toggle: async (trackId) => {
        try {
          await setLiked([trackId], !catalog.likedTrackIds.has(trackId));
        } catch (error) {
          toast.notify(messageOf(error));
        }
      },
    };
  }, [backend, catalog, toast]);
}
