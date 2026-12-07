import { useState } from "react";
import type { Track } from "../domain/types";
import { runBatch, summarizeBatch } from "../lib/batch";
import { messageOf, type Item } from "../lib/entity";
import { plural } from "../lib/format";
import { useBackend } from "../state/backend";
import { useCatalog } from "../state/catalog";
import { Field } from "../ui/Field";
import { Modal } from "../ui/Modal";
import { ProgressBar } from "../ui/ProgressBar";
import { useToast } from "../ui/toast";

interface BulkEditTracksDialogProps {
  tracks: readonly Item<Track>[];
  onClose: () => void;
  /** Called after every track was updated. */
  onDone: () => void;
}

/** Change the genre of, or move to another album, many tracks at once. Blank fields change nothing. */
export function BulkEditTracksDialog({ tracks, onClose, onDone }: BulkEditTracksDialogProps) {
  const backend = useBackend();
  const catalog = useCatalog();
  const toast = useToast();
  const [genre, setGenre] = useState("");
  const [clearGenre, setClearGenre] = useState(false);
  const [albumId, setAlbumId] = useState("");
  const [progress, setProgress] = useState<{ done: number; total: number } | null>(null);
  const [error, setError] = useState<string | null>(null);

  const busy = progress !== null;
  const hasChange = clearGenre || genre.trim() !== "" || albumId !== "";

  async function apply() {
    const patch: Partial<Track> = {};
    if (clearGenre) patch.genre = "";
    else if (genre.trim()) patch.genre = genre.trim();
    if (albumId) {
      const album = catalog.albumById.get(albumId);
      if (!album) {
        setError("That album no longer exists.");
        return;
      }
      // A track's artist follows its album, so the two never disagree.
      patch.albumId = album.id;
      patch.artistId = album.artistId;
    }

    setError(null);
    setProgress({ done: 0, total: tracks.length });
    try {
      const result = await runBatch(
        tracks,
        async (track) => {
          await backend.stores.tracks.update({ id: track.id, data: patch });
        },
        { onProgress: (done, total) => setProgress({ done, total }) },
      );
      await catalog.reload();
      toast.notify(summarizeBatch(result, "Updated", "track"));
      if (result.failed.length === 0) {
        onDone();
        onClose();
      } else {
        setError(`${result.failed.length} tracks could not be updated. The rest were.`);
        setProgress(null);
      }
    } catch (e) {
      setError(messageOf(e));
      setProgress(null);
    }
  }

  return (
    <Modal
      title={`Edit ${plural(tracks.length, "track")}`}
      onClose={busy ? () => {} : onClose}
      footer={
        <div className="modal-actions">
          <button className="btn btn-ghost" onClick={onClose} disabled={busy}>
            Cancel
          </button>
          <button className="btn btn-primary" onClick={() => void apply()} disabled={!hasChange || busy}>
            {busy ? "Updating…" : `Update ${plural(tracks.length, "track")}`}
          </button>
        </div>
      }
    >
      <div className="stack">
        <p className="dim">Only the fields you fill in are changed. Everything else stays as it is.</p>
        <Field label="Genre">
          <input
            value={genre}
            onChange={(event) => setGenre(event.target.value)}
            placeholder="Leave blank to keep each track's genre"
            disabled={busy || clearGenre}
            autoFocus
          />
        </Field>
        <label className="check">
          <input
            type="checkbox"
            checked={clearGenre}
            onChange={(event) => setClearGenre(event.target.checked)}
            disabled={busy}
          />
          Clear the genre instead
        </label>
        <Field label="Move to album" hint="The tracks also take that album's artist.">
          <select value={albumId} onChange={(event) => setAlbumId(event.target.value)} disabled={busy}>
            <option value="">Keep current albums</option>
            {catalog.albums.map((album) => (
              <option key={album.id} value={album.id}>
                {album.title}, {catalog.artistById.get(album.artistId)?.name ?? "Unknown artist"}
              </option>
            ))}
          </select>
        </Field>
        {progress && <ProgressBar value={progress.done / progress.total} label="Updating tracks" />}
        {error && <p className="error">{error}</p>}
      </div>
    </Modal>
  );
}
