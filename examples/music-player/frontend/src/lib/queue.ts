import type { Album, Artist, Episode, Show, Track } from "../domain/types";
import type { QueueItem } from "../state/player";
import type { Item } from "./entity";

export interface CatalogLookup {
  artistById: ReadonlyMap<string, Item<Artist>>;
  albumById: ReadonlyMap<string, Item<Album>>;
  showById: ReadonlyMap<string, Item<Show>>;
}

export function trackToQueueItem(track: Item<Track>, catalog: CatalogLookup): QueueItem {
  const artist = catalog.artistById.get(track.artistId);
  const album = catalog.albumById.get(track.albumId);
  return {
    key: `track:${track.id}`,
    kind: "track",
    mediaId: track.id,
    title: track.title,
    subtitle: artist?.name ?? "Unknown artist",
    cover: album?.cover ?? artist?.image,
    audio: track.audio,
    durationSec: track.durationSec,
  };
}

export function episodeToQueueItem(episode: Item<Episode>, catalog: CatalogLookup): QueueItem {
  const show = catalog.showById.get(episode.showId);
  return {
    key: `episode:${episode.id}`,
    kind: "episode",
    mediaId: episode.id,
    title: episode.title,
    subtitle: show?.title ?? "Unknown show",
    cover: show?.cover,
    audio: episode.audio,
    durationSec: episode.durationSec,
  };
}
