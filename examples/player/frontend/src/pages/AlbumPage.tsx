import { useMemo } from "react";
import { Link, useParams } from "react-router";
import { EmptyState, PageSkeleton } from "../components/States";
import { PageHeader } from "../components/PageHeader";
import { PlayButton } from "../components/PlayButton";
import { TrackListHeader, TrackRow } from "../components/TrackRow";
import { TrackSelectionBar } from "../components/TrackSelectionBar";
import { formatTotal, plural } from "../lib/format";
import { useCatalog } from "../state/catalog";
import { usePlayerEngine } from "../state/PlayerProvider";
import { useSelection } from "../state/useSelection";
import { useMediaActions, useTracksPlayback } from "../state/useMedia";

export function AlbumPage() {
  const { id = "" } = useParams();
  const catalog = useCatalog();
  const actions = useMediaActions();
  const engine = usePlayerEngine();

  const album = catalog.albumById.get(id);
  const tracks = useMemo(
    () =>
      album
        ? catalog.tracks
            .filter((track) => track.albumId === album.id)
            .sort((a, b) => a.trackNumber - b.trackNumber)
        : [],
    [catalog.tracks, album],
  );
  const order = useMemo(() => tracks.map((track) => track.id), [tracks]);
  const selection = useSelection(order);
  const { current, playing, loading } = useTracksPlayback(tracks);

  if (catalog.loading) return <PageSkeleton />;
  if (!album) return <EmptyState title="Album not found">It may have been removed.</EmptyState>;

  const artist = catalog.artistById.get(album.artistId);
  const totalSec = tracks.reduce((sum, track) => sum + track.durationSec, 0);

  return (
    <div className="page page-flush">
      <PageHeader kind="Album" title={album.title} seed={album.id} blob={album.cover}>
        {artist && <Link to={`/artist/${artist.id}`}>{artist.name}</Link>}
        <span>{album.year}</span>
        <span>{plural(tracks.length, "song")}</span>
        {totalSec > 0 && <span>{formatTotal(totalSec)}</span>}
      </PageHeader>

      <div className="page-actions">
        <PlayButton
          size="lg"
          playing={playing}
          loading={loading}
          onClick={() => (current ? engine.togglePlay() : actions.playTracks(tracks))}
          label={playing || loading ? "Pause album" : "Play album"}
          disabled={tracks.length === 0}
        />
      </div>

      {tracks.length === 0 ? (
        <EmptyState title="No songs yet">Upload tracks to this album in the Studio.</EmptyState>
      ) : (
        <div className="rows">
          <TrackListHeader selection={selection} />
          {tracks.map((track, index) => (
            <TrackRow
              key={track.id}
              position={index + 1}
              track={track}
              queue={tracks}
              selection={selection}
            />
          ))}
        </div>
      )}

      <TrackSelectionBar
        selection={selection}
        total={tracks.length}
        resolve={(selectionId) => catalog.trackById.get(selectionId)}
      />
    </div>
  );
}
