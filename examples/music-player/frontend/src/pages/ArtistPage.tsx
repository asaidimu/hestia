import { useMemo } from "react";
import { useParams } from "react-router";
import { EmptyState, PageSkeleton } from "../components/States";
import { MediaCard, Shelf } from "../components/MediaCard";
import { PageHeader } from "../components/PageHeader";
import { PlayButton } from "../components/PlayButton";
import { TrackListHeader, TrackRow } from "../components/TrackRow";
import { TrackSelectionBar } from "../components/TrackSelectionBar";
import { plural } from "../lib/format";
import { useCatalog } from "../state/catalog";
import { usePlayerEngine } from "../state/PlayerProvider";
import { useSelection } from "../state/useSelection";
import { useMediaActions, useTracksPlayback } from "../state/useMedia";

export function ArtistPage() {
  const { id = "" } = useParams();
  const catalog = useCatalog();
  const actions = useMediaActions();
  const engine = usePlayerEngine();

  const artist = catalog.artistById.get(id);
  const albums = useMemo(
    () => catalog.albums.filter((album) => album.artistId === id),
    [catalog.albums, id],
  );
  const tracks = useMemo(
    () => catalog.tracks.filter((track) => track.artistId === id),
    [catalog.tracks, id],
  );
  const order = useMemo(() => tracks.map((track) => track.id), [tracks]);
  const selection = useSelection(order);
  const { current, playing, loading } = useTracksPlayback(tracks);

  if (catalog.loading) return <PageSkeleton />;
  if (!artist) return <EmptyState title="Artist not found">They may have been removed.</EmptyState>;

  return (
    <div className="page page-flush">
      <PageHeader kind="Artist" title={artist.name} seed={artist.id} blob={artist.image} coverKind="artist" round>
        <span>{plural(albums.length, "album")}</span>
        <span>{plural(tracks.length, "song")}</span>
      </PageHeader>

      <div className="page-actions">
        <PlayButton
          size="lg"
          playing={playing}
          loading={loading}
          onClick={() => (current ? engine.togglePlay() : actions.playTracks(tracks))}
          label={playing || loading ? "Pause" : "Play all songs"}
          disabled={tracks.length === 0}
        />
      </div>

      {artist.bio && <p className="page-blurb">{artist.bio}</p>}

      {tracks.length > 0 && (
        <section className="shelf">
          <h2 className="shelf-title">Songs</h2>
          <div className="rows">
            <TrackListHeader showAlbum selection={selection} />
            {tracks.map((track, index) => (
              <TrackRow
                key={track.id}
                position={index + 1}
                track={track}
                queue={tracks}
                showAlbum
                showCover
                selection={selection}
              />
            ))}
          </div>
        </section>
      )}

      {albums.length > 0 && (
        <Shelf title="Albums">
          {albums.map((album) => (
            <MediaCard
              key={album.id}
              to={`/album/${album.id}`}
              title={album.title}
              subtitle={String(album.year)}
              seed={album.id}
              blob={album.cover}
            />
          ))}
        </Shelf>
      )}

      <TrackSelectionBar
        selection={selection}
        total={tracks.length}
        resolve={(selectionId) => catalog.trackById.get(selectionId)}
      />
    </div>
  );
}
