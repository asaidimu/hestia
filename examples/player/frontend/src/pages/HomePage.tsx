import { Link } from "react-router";
import { Disc3 } from "lucide-react";
import { greeting } from "../lib/format";
import { AlbumHero } from "../components/Hero";
import { MediaCard, Shelf } from "../components/MediaCard";
import { EmptyState, PageSkeleton } from "../components/States";
import { useCatalog } from "../state/catalog";
import { useMediaActions } from "../state/useMedia";

export function HomePage() {
  const catalog = useCatalog();
  const actions = useMediaActions();

  if (catalog.loading) return <PageSkeleton />;

  const continueListening = catalog.progress
    .filter((p) => p.mediaKind === "episode" && !p.completed && p.positionSec > 5)
    .sort((a, b) => b.updatedAt.localeCompare(a.updatedAt))
    .map((p) => catalog.episodeById.get(p.mediaId))
    .filter((episode) => episode !== undefined)
    .slice(0, 12);

  const isEmpty = catalog.tracks.length === 0 && catalog.episodes.length === 0;

  // Built from the listener's own play counts.
  const playedTracks = catalog.playStats
    .filter((stat) => stat.mediaKind === "track")
    .map((stat) => ({ stat, track: catalog.trackById.get(stat.mediaId) }))
    .filter((entry): entry is { stat: typeof entry.stat; track: NonNullable<typeof entry.track> } => entry.track !== undefined);
  const recentlyPlayed = [...playedTracks]
    .sort((a, b) => b.stat.lastPlayedAt.localeCompare(a.stat.lastPlayedAt))
    .slice(0, 12);
  const topTracks = [...playedTracks]
    .sort((a, b) => b.stat.playCount - a.stat.playCount || b.stat.lastPlayedAt.localeCompare(a.stat.lastPlayedAt))
    .slice(0, 12);

  return (
    <div className="page">
      <h1 className="page-greeting">{greeting()}</h1>

      {catalog.albums[0] && <AlbumHero album={catalog.albums[0]} />}

      {isEmpty && (
        <EmptyState title="Your catalogue is empty" icon={<Disc3 size={32} />}>
          Add music or a podcast in the <Link to="/studio">Studio</Link> and it will show up here.
        </EmptyState>
      )}

      {continueListening.length > 0 && (
        <Shelf title="Continue listening">
          {continueListening.map((episode) => {
            const show = catalog.showById.get(episode.showId);
            const saved = catalog.progressByMedia.get(`episode:${episode.id}`);
            return (
              <MediaCard
                key={episode.id}
                to={`/show/${episode.showId}`}
                title={episode.title}
                subtitle={show?.title}
                seed={episode.showId}
                blob={show?.cover}
                kind="podcast"
                progress={saved && episode.durationSec > 0 ? saved.positionSec / episode.durationSec : 0}
                onPlay={() => actions.playEpisodes([episode])}
              />
            );
          })}
        </Shelf>
      )}


      {recentlyPlayed.length > 0 && (
        <Shelf title="Recently played">
          {recentlyPlayed.map(({ track }, index) => (
            <MediaCard
              key={track.id}
              to={`/album/${track.albumId}`}
              title={track.title}
              subtitle={catalog.artistById.get(track.artistId)?.name}
              seed={track.albumId}
              blob={catalog.albumById.get(track.albumId)?.cover}
              onPlay={() =>
                actions.playTracks(
                  recentlyPlayed.map((entry) => entry.track),
                  index,
                )
              }
            />
          ))}
        </Shelf>
      )}

      {topTracks.length > 0 && (
        <Shelf title="Your most played">
          {topTracks.map(({ track, stat }, index) => (
            <MediaCard
              key={track.id}
              to={`/album/${track.albumId}`}
              title={track.title}
              subtitle={`${stat.playCount} ${stat.playCount === 1 ? "play" : "plays"}`}
              seed={track.albumId}
              blob={catalog.albumById.get(track.albumId)?.cover}
              onPlay={() =>
                actions.playTracks(
                  topTracks.map((entry) => entry.track),
                  index,
                )
              }
            />
          ))}
        </Shelf>
      )}

      {catalog.albums.length > 0 && (
        <Shelf title="Albums">
          {catalog.albums.map((album) => {
            const artist = catalog.artistById.get(album.artistId);
            const tracks = catalog.tracks
              .filter((track) => track.albumId === album.id)
              .sort((a, b) => a.trackNumber - b.trackNumber);
            return (
              <MediaCard
                key={album.id}
                to={`/album/${album.id}`}
                title={album.title}
                subtitle={`${album.year}, ${artist?.name ?? "Unknown artist"}`}
                seed={album.id}
                blob={album.cover}
                onPlay={tracks.length > 0 ? () => actions.playTracks(tracks) : undefined}
              />
            );
          })}
        </Shelf>
      )}

      {catalog.shows.length > 0 && (
        <Shelf title="Podcasts">
          {catalog.shows.map((show) => {
            const latest = catalog.episodes.find((episode) => episode.showId === show.id);
            return (
              <MediaCard
                key={show.id}
                to={`/show/${show.id}`}
                title={show.title}
                subtitle={show.author}
                seed={show.id}
                blob={show.cover}
                kind="podcast"
                onPlay={latest ? () => actions.playEpisodes([latest]) : undefined}
              />
            );
          })}
        </Shelf>
      )}

      {catalog.artists.length > 0 && (
        <Shelf title="Artists">
          {catalog.artists.map((artist) => (
            <MediaCard
              key={artist.id}
              to={`/artist/${artist.id}`}
              title={artist.name}
              subtitle="Artist"
              seed={artist.id}
              blob={artist.image}
              kind="artist"
              round
            />
          ))}
        </Shelf>
      )}
    </div>
  );
}
