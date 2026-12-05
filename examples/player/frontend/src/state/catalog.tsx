import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import type {
  Album,
  Artist,
  Episode,
  Like,
  PlaybackState,
  PlayStat,
  Playlist,
  Show,
  Subscription,
  Track,
} from "../domain/types";
import { fetchAll, messageOf, newestFirst, type Item } from "../lib/entity";
import { userFilter } from "../services/playback";
import { useBackend } from "./backend";

interface CatalogData {
  artists: Item<Artist>[];
  albums: Item<Album>[];
  tracks: Item<Track>[];
  shows: Item<Show>[];
  episodes: Item<Episode>[];
  /** The signed-in user's own playlists. */
  playlists: Item<Playlist>[];
  /** The signed-in user's podcast subscriptions. */
  subscriptions: Item<Subscription>[];
  /** The signed-in user's resume points. */
  progress: Item<PlaybackState>[];
  /** The signed-in user's liked tracks. */
  likes: Item<Like>[];
  /** The signed-in user's play counts. */
  playStats: Item<PlayStat>[];
  /** Which optional collections exist on the server. */
  features: { likes: boolean; stats: boolean };
}

export interface Catalog extends CatalogData {
  /** True until the first load finishes. */
  loading: boolean;
  error: string | null;
  artistById: ReadonlyMap<string, Item<Artist>>;
  albumById: ReadonlyMap<string, Item<Album>>;
  trackById: ReadonlyMap<string, Item<Track>>;
  showById: ReadonlyMap<string, Item<Show>>;
  episodeById: ReadonlyMap<string, Item<Episode>>;
  playlistById: ReadonlyMap<string, Item<Playlist>>;
  /** Resume points keyed `episode:<id>` or `track:<id>`. */
  progressByMedia: ReadonlyMap<string, Item<PlaybackState>>;
  /** Play counts keyed `track:<id>` or `episode:<id>`. */
  statsByMedia: ReadonlyMap<string, Item<PlayStat>>;
  likedTrackIds: ReadonlySet<string>;
  likeByTrack: ReadonlyMap<string, Item<Like>>;
  reload(): Promise<void>;
  upsertProgress(saved: Item<PlaybackState>): void;
  upsertStat(saved: Item<PlayStat>): void;
  /** Apply likes that were just created, and the ids of likes that were just deleted. */
  patchLikes(added: Item<Like>[], removedIds: string[]): void;
}

const EMPTY: CatalogData = {
  artists: [],
  albums: [],
  tracks: [],
  shows: [],
  episodes: [],
  playlists: [],
  subscriptions: [],
  progress: [],
  likes: [],
  playStats: [],
  features: { likes: true, stats: true },
};

const CatalogContext = createContext<Catalog | null>(null);

function indexById<T extends Record<string, any>>(items: Item<T>[]): Map<string, Item<T>> {
  return new Map(items.map((item) => [item.id, item]));
}

/**
 * Load a collection that may not exist yet on an older server. A failure here
 * means "feature unavailable", not "library broken".
 */
async function optional<T extends Record<string, any>>(
  load: Promise<Item<T>[]>,
): Promise<{ items: Item<T>[]; available: boolean }> {
  try {
    return { items: await load, available: true };
  } catch {
    return { items: [], available: false };
  }
}

/**
 * Loads every collection once and indexes it by id. That suits a catalogue of
 * up to a few thousand items. Beyond that, move the heavy lists (tracks,
 * episodes) to `collection.page()` and keep only small lookups here.
 */
export function CatalogProvider({ children }: { children: ReactNode }) {
  const backend = useBackend();
  const [data, setData] = useState<CatalogData>(EMPTY);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const reload = useCallback(async () => {
    const { stores, userId } = backend;
    try {
      const [
        artists,
        albums,
        tracks,
        shows,
        episodes,
        playlists,
        subscriptions,
        progress,
        likes,
        playStats,
      ] = await Promise.all([
        fetchAll(stores.artists),
        fetchAll(stores.albums),
        fetchAll(stores.tracks),
        fetchAll(stores.shows),
        fetchAll(stores.episodes),
        fetchAll(stores.playlists, { field: "ownerId", operator: "eq", value: userId }),
        fetchAll(stores.subscriptions, { field: "userId", operator: "eq", value: userId }),
        fetchAll(stores.playbackState, userFilter(userId)),
        optional(fetchAll(stores.likes, { field: "userId", operator: "eq", value: userId })),
        optional(fetchAll(stores.playStats, { field: "userId", operator: "eq", value: userId })),
      ]);
      setData({
        artists: [...artists].sort((a, b) => a.name.localeCompare(b.name)),
        albums: newestFirst(albums),
        tracks: newestFirst(tracks),
        shows: newestFirst(shows),
        episodes: [...episodes].sort((a, b) => b.publishedAt.localeCompare(a.publishedAt)),
        playlists: newestFirst(playlists),
        subscriptions,
        progress,
        likes: likes.items,
        playStats: playStats.items,
        features: { likes: likes.available, stats: playStats.available },
      });
      setError(null);
    } catch (e) {
      setError(messageOf(e));
    } finally {
      setLoading(false);
    }
  }, [backend]);

  useEffect(() => {
    void reload();
  }, [reload]);

  const upsertProgress = useCallback((saved: Item<PlaybackState>) => {
    setData((previous) => ({
      ...previous,
      progress: [...previous.progress.filter((p) => p.id !== saved.id), saved],
    }));
  }, []);

  const upsertStat = useCallback((saved: Item<PlayStat>) => {
    setData((previous) => ({
      ...previous,
      playStats: [...previous.playStats.filter((s) => s.id !== saved.id), saved],
    }));
  }, []);

  const patchLikes = useCallback((added: Item<Like>[], removedIds: string[]) => {
    setData((previous) => {
      const removed = new Set(removedIds);
      return {
        ...previous,
        likes: [...previous.likes.filter((like) => !removed.has(like.id)), ...added],
      };
    });
  }, []);

  const value = useMemo<Catalog>(
    () => ({
      ...data,
      loading,
      error,
      artistById: indexById(data.artists),
      albumById: indexById(data.albums),
      trackById: indexById(data.tracks),
      showById: indexById(data.shows),
      episodeById: indexById(data.episodes),
      playlistById: indexById(data.playlists),
      progressByMedia: new Map(data.progress.map((p) => [`${p.mediaKind}:${p.mediaId}`, p])),
      statsByMedia: new Map(data.playStats.map((s) => [`${s.mediaKind}:${s.mediaId}`, s])),
      likedTrackIds: new Set(data.likes.map((like) => like.trackId)),
      likeByTrack: new Map(data.likes.map((like) => [like.trackId, like])),
      reload,
      upsertProgress,
      upsertStat,
      patchLikes,
    }),
    [data, loading, error, reload, upsertProgress, upsertStat, patchLikes],
  );

  return <CatalogContext.Provider value={value}>{children}</CatalogContext.Provider>;
}

export function useCatalog(): Catalog {
  const catalog = useContext(CatalogContext);
  if (!catalog) throw new Error("useCatalog must be used inside CatalogProvider");
  return catalog;
}
