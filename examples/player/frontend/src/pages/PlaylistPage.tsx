import { useMemo } from "react";
import { useNavigate, useParams } from "react-router";
import { Pencil, Trash2 } from "lucide-react";
import { EmptyState, PageSkeleton } from "../components/States";
import { PageHeader } from "../components/PageHeader";
import { PlayButton } from "../components/PlayButton";
import { TrackListHeader, TrackRow } from "../components/TrackRow";
import { TrackSelectionBar } from "../components/TrackSelectionBar";
import { formatTotal, plural } from "../lib/format";
import { useCatalog } from "../state/catalog";
import { usePlayerEngine } from "../state/PlayerProvider";
import { usePlaylistActions } from "../state/usePlaylists";
import { useSelection } from "../state/useSelection";
import { useMediaActions, useTracksPlayback } from "../state/useMedia";
import { useDialogs } from "../ui/dialogs";

export function PlaylistPage() {
  const { id = "" } = useParams();
  const catalog = useCatalog();
  const actions = useMediaActions();
  const playlists = usePlaylistActions();
  const dialogs = useDialogs();
  const engine = usePlayerEngine();
  const navigate = useNavigate();

  const playlist = catalog.playlistById.get(id);

  // A track can appear twice, so rows are identified by their position in the playlist.
  const entries = useMemo(
    () =>
      (playlist?.trackIds ?? []).flatMap((trackId, position) => {
        const track = catalog.trackById.get(trackId);
        return track ? [{ track, position }] : [];
      }),
    [playlist, catalog.trackById],
  );
  const tracks = useMemo(() => entries.map((entry) => entry.track), [entries]);
  const order = useMemo(() => entries.map((entry) => String(entry.position)), [entries]);
  const selection = useSelection(order);
  const { current, playing, loading } = useTracksPlayback(tracks);

  if (catalog.loading) return <PageSkeleton />;
  if (!playlist) {
    return <EmptyState title="Playlist not found">It may have been deleted.</EmptyState>;
  }

  const totalSec = tracks.reduce((sum, track) => sum + track.durationSec, 0);

  async function rename() {
    const name = await dialogs.prompt({
      title: "Rename playlist",
      label: "Name",
      initial: playlist?.name,
    });
    if (name && playlist) await playlists.rename(playlist, name);
  }

  async function remove() {
    if (!playlist) return;
    const confirmed = await dialogs.confirm({
      title: "Delete playlist",
      message: `“${playlist.name}” will be deleted. The songs stay in your catalogue.`,
      confirmLabel: "Delete",
      danger: true,
    });
    if (!confirmed) return;
    await playlists.remove(playlist);
    navigate("/library?tab=playlists");
  }

  return (
    <div className="page page-flush">
      <PageHeader kind="Playlist" title={playlist.name} seed={playlist.id} coverKind="playlist">
        <span>{plural(tracks.length, "song")}</span>
        {totalSec > 0 && <span>{formatTotal(totalSec)}</span>}
      </PageHeader>

      <div className="page-actions">
        <PlayButton
          size="lg"
          playing={playing}
          loading={loading}
          onClick={() => (current ? engine.togglePlay() : actions.playTracks(tracks))}
          label={playing || loading ? "Pause playlist" : "Play playlist"}
          disabled={tracks.length === 0}
        />
        <button className="icon-btn" onClick={() => void rename()} aria-label="Rename playlist">
          <Pencil size={20} />
        </button>
        <button className="icon-btn" onClick={() => void remove()} aria-label="Delete playlist">
          <Trash2 size={20} />
        </button>
      </div>

      {tracks.length === 0 ? (
        <EmptyState title="This playlist is empty">
          Use the ⋯ menu on any song and choose Add to playlist, or select several songs and use the bar.
        </EmptyState>
      ) : (
        <div className="rows">
          <TrackListHeader showAlbum selection={selection} />
          {entries.map(({ track, position }, index) => (
            <TrackRow
              key={`${track.id}-${position}`}
              position={index + 1}
              track={track}
              queue={tracks}
              showAlbum
              showCover
              selection={selection}
              selectionKey={String(position)}
              onRemove={() => void playlists.removeTrackAt(playlist, position)}
            />
          ))}
        </div>
      )}

      <TrackSelectionBar
        selection={selection}
        total={entries.length}
        resolve={(selectionId) => catalog.trackById.get(playlist.trackIds[Number(selectionId)] ?? "")}
        onRemove={(selectionIds) => playlists.removePositions(playlist, selectionIds.map(Number))}
        removeLabel="Remove from playlist"
      />
    </div>
  );
}
