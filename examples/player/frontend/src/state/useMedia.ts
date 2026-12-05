import { useMemo } from "react";
import type { Episode, MediaKind, Track } from "../domain/types";
import type { Item } from "../lib/entity";
import { episodeToQueueItem, trackToQueueItem } from "../lib/queue";
import { useCatalog } from "./catalog";
import { usePlayerEngine, usePlayerSelector } from "./PlayerProvider";

/** An unfinished episode further in than this resumes where it stopped. */
const RESUME_AFTER_SEC = 5;

export interface MediaActions {
  playTracks(tracks: readonly Item<Track>[], startIndex?: number): void;
  enqueueTrack(track: Item<Track>): void;
  playNextTrack(track: Item<Track>): void;
  playEpisodes(episodes: readonly Item<Episode>[], startIndex?: number): void;
  enqueueEpisode(episode: Item<Episode>): void;
  playNextEpisode(episode: Item<Episode>): void;
  /** Where an episode should start: its saved position, or 0. */
  resumePositionFor(episodeId: string): number;
}

export function useMediaActions(): MediaActions {
  const player = usePlayerEngine();
  const catalog = useCatalog();

  return useMemo<MediaActions>(() => {
    const resumePositionFor = (episodeId: string): number => {
      const saved = catalog.progressByMedia.get(`episode:${episodeId}`);
      return saved && !saved.completed && saved.positionSec > RESUME_AFTER_SEC
        ? saved.positionSec
        : 0;
    };

    return {
      playTracks: (tracks, startIndex = 0) =>
        player.playQueue(
          tracks.map((track) => trackToQueueItem(track, catalog)),
          startIndex,
        ),
      enqueueTrack: (track) => player.enqueue(trackToQueueItem(track, catalog)),
      playNextTrack: (track) => player.playNext(trackToQueueItem(track, catalog)),
      playEpisodes: (episodes, startIndex = 0) => {
        const start = episodes[startIndex];
        if (!start) return;
        player.playQueue(
          episodes.map((episode) => episodeToQueueItem(episode, catalog)),
          startIndex,
          resumePositionFor(start.id),
        );
      },
      enqueueEpisode: (episode) => player.enqueue(episodeToQueueItem(episode, catalog)),
      playNextEpisode: (episode) => player.playNext(episodeToQueueItem(episode, catalog)),
      resumePositionFor,
    };
  }, [player, catalog]);
}

/**
 * Whether a media item is the one loaded in the player, and whether it is
 * playing or about to. Subscribes to a single small code, so each row
 * re-renders only when its own status changes.
 */
export function useNowPlaying(
  kind: MediaKind,
  mediaId: string,
): { current: boolean; playing: boolean; loading: boolean } {
  const code = usePlayerSelector((state) => {
    const item = state.queue[state.index];
    if (!item || item.kind !== kind || item.mediaId !== mediaId) return 0;
    if (state.status === "playing") return 2;
    if (state.status === "loading" && state.willPlay) return 3;
    return 1;
  });
  return { current: code > 0, playing: code === 2, loading: code === 3 };
}

/** Whether the loaded item is one of `tracks`, and whether it is playing or about to. */
export function useTracksPlayback(tracks: readonly { id: string }[]): {
  current: boolean;
  playing: boolean;
  loading: boolean;
} {
  const code = usePlayerSelector((state) => {
    const item = state.queue[state.index];
    if (!item || item.kind !== "track" || !tracks.some((track) => track.id === item.mediaId)) return 0;
    if (state.status === "playing") return 2;
    if (state.status === "loading" && state.willPlay) return 3;
    return 1;
  });
  return { current: code > 0, playing: code === 2, loading: code === 3 };
}
