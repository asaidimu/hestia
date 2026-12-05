import { useMemo } from "react";
import type { Playlist } from "../domain/types";
import { messageOf, toItem, type Item } from "../lib/entity";
import { useToast } from "../ui/toast";
import { useBackend } from "./backend";
import { useCatalog } from "./catalog";

export interface PlaylistActions {
  create(name: string, trackIds?: string[]): Promise<Item<Playlist> | undefined>;
  addTrack(playlist: Item<Playlist>, trackId: string): Promise<void>;
  /** Append many tracks with a single update. */
  addTracks(playlist: Item<Playlist>, trackIds: readonly string[]): Promise<void>;
  /** Remove the entries at these positions with a single update. */
  removePositions(playlist: Item<Playlist>, positions: readonly number[]): Promise<void>;
  removeTrackAt(playlist: Item<Playlist>, position: number): Promise<void>;
  rename(playlist: Item<Playlist>, name: string): Promise<void>;
  remove(playlist: Item<Playlist>): Promise<void>;
}

/** Playlist edits for the signed-in user. Failures surface as toasts. */
export function usePlaylistActions(): PlaylistActions {
  const backend = useBackend();
  const catalog = useCatalog();
  const toast = useToast();

  return useMemo<PlaylistActions>(() => {
    const store = backend.stores.playlists;

    async function guarded<T>(work: () => Promise<T>): Promise<T | undefined> {
      try {
        return await work();
      } catch (error) {
        toast.notify(messageOf(error));
        return undefined;
      }
    }

    return {
      create: async (name, trackIds = []) =>
        guarded(async () => {
          const doc = await store.create({
            data: { name, ownerId: backend.userId, isPublic: false, trackIds },
          });
          await catalog.reload();
          return doc ? toItem(doc) : undefined;
        }),

      addTrack: async (playlist, trackId) => {
        await guarded(async () => {
          await store.update({
            id: playlist.id,
            data: { trackIds: [...playlist.trackIds, trackId] },
          });
          await catalog.reload();
          toast.notify(`Added to ${playlist.name}`);
        });
      },

      addTracks: async (playlist, trackIds) => {
        if (trackIds.length === 0) return;
        await guarded(async () => {
          await store.update({
            id: playlist.id,
            data: { trackIds: [...playlist.trackIds, ...trackIds] },
          });
          await catalog.reload();
          toast.notify(
            trackIds.length === 1
              ? `Added to ${playlist.name}`
              : `Added ${trackIds.length} songs to ${playlist.name}`,
          );
        });
      },

      removePositions: async (playlist, positions) => {
        if (positions.length === 0) return;
        const drop = new Set(positions);
        await guarded(async () => {
          await store.update({
            id: playlist.id,
            data: { trackIds: playlist.trackIds.filter((_, index) => !drop.has(index)) },
          });
          await catalog.reload();
          toast.notify(
            positions.length === 1 ? "Removed from playlist" : `Removed ${positions.length} songs`,
          );
        });
      },

      removeTrackAt: async (playlist, position) => {
        await guarded(async () => {
          await store.update({
            id: playlist.id,
            data: { trackIds: playlist.trackIds.filter((_, index) => index !== position) },
          });
          await catalog.reload();
        });
      },

      rename: async (playlist, name) => {
        await guarded(async () => {
          await store.update({ id: playlist.id, data: { name } });
          await catalog.reload();
        });
      },

      remove: async (playlist) => {
        await guarded(async () => {
          await store.delete(playlist.id);
          await catalog.reload();
          toast.notify(`Deleted ${playlist.name}`);
        });
      },
    };
  }, [backend, catalog, toast]);
}
