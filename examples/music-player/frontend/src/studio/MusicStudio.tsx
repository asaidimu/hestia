import { useMemo, useState } from "react";
import { createPortal } from "react-dom";
import { Download, Pencil, Trash2, Upload } from "lucide-react";
import { Cover } from "../components/Cover";
import { SelectionBar } from "../components/SelectionBar";
import { EmptyState } from "../components/States";
import type { Album, Track } from "../domain/types";
import { runBatch, summarizeBatch } from "../lib/batch";
import { messageOf, type Item } from "../lib/entity";
import { formatClock, plural } from "../lib/format";
import { deleteBlob } from "../lib/uploads";
import { useBackend } from "../state/backend";
import { useCatalog } from "../state/catalog";
import { useSelection } from "../state/useSelection";
import { useYouTubeImports } from "../state/youtube-imports";
import { importStatusLabel, progressFraction } from "../services/youtube";
import { useDialogs } from "../ui/dialogs";
import { useToast } from "../ui/toast";
import { BulkEditTracksDialog } from "./BulkEditTracksDialog";
import { EditAlbumDialog, EditTrackDialog } from "./EditDialogs";
import { UploadTracksDialog } from "./UploadTracksDialog";
import { ImportYouTubeDialog } from "./ImportYouTubeDialog";

export function MusicStudio({ actionsSlot }: { actionsSlot: HTMLElement | null }) {
  const backend = useBackend();
  const catalog = useCatalog();
  const dialogs = useDialogs();
  const toast = useToast();
  const imports = useYouTubeImports();
  const activeImport = imports.active;
  const [uploading, setUploading] = useState(false);
  const [importingYT, setImportingYT] = useState(false);
  const [editingTrack, setEditingTrack] = useState<Item<Track> | null>(null);
  const [editingAlbum, setEditingAlbum] = useState<Item<Album> | null>(null);
  const [bulkEditing, setBulkEditing] = useState(false);
  const [busy, setBusy] = useState<string | null>(null);

  // Group tracks by album, in album order, so the table reads like a tracklist.
  const sortedTracks = useMemo(() => {
    const albumTitle = (track: Item<Track>) => catalog.albumById.get(track.albumId)?.title ?? "";
    return [...catalog.tracks].sort(
      (a, b) => albumTitle(a).localeCompare(albumTitle(b)) || a.trackNumber - b.trackNumber,
    );
  }, [catalog.tracks, catalog.albumById]);
  const order = useMemo(() => sortedTracks.map((track) => track.id), [sortedTracks]);
  const selection = useSelection(order);

  const selectedTracks = selection
    .selected()
    .map((id) => catalog.trackById.get(id))
    .filter((track) => track !== undefined);

  async function deleteTrack(track: Item<Track>) {
    const confirmed = await dialogs.confirm({
      title: "Delete track",
      message: `“${track.title}” and its audio file will be permanently deleted.`,
      confirmLabel: "Delete",
      danger: true,
    });
    if (!confirmed) return;
    try {
      await backend.stores.tracks.delete(track.id);
      await deleteBlob(backend.api, track.audio);
      await catalog.reload();
      toast.notify("Track deleted");
    } catch (e) {
      toast.notify(messageOf(e));
    }
  }

  async function deleteSelected() {
    const tracks = selectedTracks;
    if (tracks.length === 0) return;
    const confirmed = await dialogs.confirm({
      title: `Delete ${plural(tracks.length, "track")}`,
      message: `${plural(tracks.length, "track")} and their audio files will be permanently deleted. This can't be undone.`,
      confirmLabel: `Delete ${tracks.length}`,
      danger: true,
    });
    if (!confirmed) return;

    setBusy(`Deleting… 0/${tracks.length}`);
    try {
      const result = await runBatch(
        tracks,
        async (track) => {
          await backend.stores.tracks.delete(track.id);
          await deleteBlob(backend.api, track.audio);
        },
        { concurrency: 3, onProgress: (done, total) => setBusy(`Deleting… ${done}/${total}`) },
      );
      await catalog.reload();
      selection.clear();
      toast.notify(summarizeBatch(result, "Deleted", "track"));
    } catch (e) {
      toast.notify(messageOf(e));
    } finally {
      setBusy(null);
    }
  }

  async function deleteAlbum(album: Item<Album>) {
    const confirmed = await dialogs.confirm({
      title: "Delete album",
      message: `“${album.title}” will be deleted.`,
      confirmLabel: "Delete",
      danger: true,
    });
    if (!confirmed) return;
    try {
      await backend.stores.albums.delete(album.id);
      await deleteBlob(backend.api, album.cover);
      await catalog.reload();
      toast.notify("Album deleted");
    } catch (e) {
      toast.notify(messageOf(e));
    }
  }

  return (
    <div className="stack-lg">
      {actionsSlot &&
        createPortal(
          <>
            <button className="btn btn-primary" onClick={() => setUploading(true)}>
              <Upload size={18} />
              Upload tracks
            </button>
            {activeImport ? (
              <button
                className="btn btn-outline import-status"
                onClick={() => setImportingYT(true)}
                title="Show import progress"
              >
                <span className="spinner spinner-sm" aria-hidden="true" />
                <span className="import-status-label">
                  {importStatusLabel(activeImport.status)}
                </span>
                <span className="import-status-percent">
                  {Math.round(progressFraction(activeImport.progress) * 100)}%
                </span>
                <span className="import-status-track" aria-hidden="true">
                  <span
                    style={{ width: `${progressFraction(activeImport.progress) * 100}%` }}
                  />
                </span>
              </button>
            ) : (
              <button className="btn btn-outline" onClick={() => setImportingYT(true)}>
                <Download size={18} />
                Import YouTube
              </button>
            )}
          </>,
          actionsSlot,
        )}

      {catalog.albums.length === 0 && catalog.tracks.length === 0 ? (
        <EmptyState title="No music yet">
          Upload your first tracks. You can create the artist and album in the same step.
        </EmptyState>
      ) : (
        <>
          <section>
            <h3 className="table-title">Albums</h3>
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Album</th>
                    <th>Artist</th>
                    <th>Year</th>
                    <th>Songs</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {catalog.albums.map((album) => {
                    const count = catalog.tracks.filter((t) => t.albumId === album.id).length;
                    return (
                      <tr key={album.id}>
                        <td>
                          <div className="cell-main">
                            <Cover blob={album.cover} seed={album.id} className="cover-sm" />
                            {album.title}
                          </div>
                        </td>
                        <td>{catalog.artistById.get(album.artistId)?.name ?? "Unknown artist"}</td>
                        <td>{album.year}</td>
                        <td>{plural(count, "song")}</td>
                        <td className="cell-actions">
                          <button className="icon-btn" aria-label={`Edit ${album.title}`} onClick={() => setEditingAlbum(album)}>
                            <Pencil size={18} />
                          </button>
                          <button
                            className="icon-btn"
                            aria-label={`Delete ${album.title}`}
                            title={count > 0 ? "Delete its songs first" : undefined}
                            disabled={count > 0}
                            onClick={() => void deleteAlbum(album)}
                          >
                            <Trash2 size={18} />
                          </button>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </section>

          <section>
            <h3 className="table-title">Tracks</h3>
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th className="cell-check">
                      <input
                        type="checkbox"
                        aria-label="Select all tracks"
                        checked={selection.allSelected}
                        ref={(element) => {
                          if (element) element.indeterminate = selection.count > 0 && !selection.allSelected;
                        }}
                        onChange={() => (selection.allSelected ? selection.clear() : selection.setAll())}
                      />
                    </th>
                    <th>Title</th>
                    <th>Artist</th>
                    <th>Album</th>
                    <th>Genre</th>
                    <th>Length</th>
                    <th>Plays</th>
                    <th />
                  </tr>
                </thead>
                <tbody>
                  {sortedTracks.map((track) => {
                    const selected = selection.has(track.id);
                    return (
                      <tr
                        key={track.id}
                        className={selected ? "tr-selected" : undefined}
                        onClick={(event) => {
                          if ((event.target as HTMLElement).closest("button, a, input, label")) return;
                          if (selection.active || event.shiftKey || event.ctrlKey || event.metaKey) {
                            selection.toggle(track.id, event.shiftKey);
                          }
                        }}
                      >
                        <td className="cell-check">
                          <input
                            type="checkbox"
                            aria-label={`Select ${track.title}`}
                            checked={selected}
                            onChange={() => {}}
                            onClick={(event) => {
                              event.stopPropagation();
                              selection.toggle(track.id, event.shiftKey);
                            }}
                          />
                        </td>
                        <td>
                          <span className="dim">{track.trackNumber}</span> {track.title}
                        </td>
                        <td>{catalog.artistById.get(track.artistId)?.name ?? "Unknown artist"}</td>
                        <td>{catalog.albumById.get(track.albumId)?.title ?? ""}</td>
                        <td>{track.genre ?? ""}</td>
                        <td>{formatClock(track.durationSec)}</td>
                        <td>{catalog.statsByMedia.get(`track:${track.id}`)?.playCount ?? track.playCount}</td>
                        <td className="cell-actions">
                          <button className="icon-btn" aria-label={`Edit ${track.title}`} onClick={() => setEditingTrack(track)}>
                            <Pencil size={18} />
                          </button>
                          <button className="icon-btn" aria-label={`Delete ${track.title}`} onClick={() => void deleteTrack(track)}>
                            <Trash2 size={18} />
                          </button>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </section>
        </>
      )}

      <SelectionBar
        count={selection.count}
        total={sortedTracks.length}
        onSelectAll={selection.setAll}
        onClear={selection.clear}
        busy={busy}
      >
        <button className="btn btn-primary btn-sm" onClick={() => setBulkEditing(true)}>
          <Pencil size={15} />
          Edit
        </button>
        <button className="btn btn-danger btn-sm" onClick={() => void deleteSelected()}>
          <Trash2 size={15} />
          Delete
        </button>
      </SelectionBar>

      {uploading && <UploadTracksDialog onClose={() => setUploading(false)} />}
      {importingYT && <ImportYouTubeDialog onClose={() => setImportingYT(false)} />}
      {editingTrack && <EditTrackDialog track={editingTrack} onClose={() => setEditingTrack(null)} />}
      {editingAlbum && <EditAlbumDialog album={editingAlbum} onClose={() => setEditingAlbum(null)} />}
      {bulkEditing && (
        <BulkEditTracksDialog
          tracks={selectedTracks}
          onClose={() => setBulkEditing(false)}
          onDone={selection.clear}
        />
      )}
    </div>
  );
}
