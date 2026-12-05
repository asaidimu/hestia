import { useState } from "react";
import { NAMESPACES } from "../domain/names";
import type { Album, BlobRef, Track } from "../domain/types";
import { messageOf, type Item } from "../lib/entity";
import { deleteBlob, uploadBlob } from "../lib/uploads";
import { useBackend } from "../state/backend";
import { useCatalog } from "../state/catalog";
import { Field } from "../ui/Field";
import { Modal } from "../ui/Modal";
import { useToast } from "../ui/toast";
import { ImagePicker } from "./ImagePicker";

interface DialogFooterProps {
  busy: boolean;
  canSave: boolean;
  onClose: () => void;
  onSave: () => void;
}

function DialogFooter({ busy, canSave, onClose, onSave }: DialogFooterProps) {
  return (
    <div className="modal-actions">
      <button className="btn btn-ghost" onClick={onClose} disabled={busy}>
        Cancel
      </button>
      <button className="btn btn-primary" onClick={onSave} disabled={!canSave || busy}>
        {busy ? "Saving…" : "Save changes"}
      </button>
    </div>
  );
}

export function EditTrackDialog({ track, onClose }: { track: Item<Track>; onClose: () => void }) {
  const backend = useBackend();
  const catalog = useCatalog();
  const toast = useToast();
  const [title, setTitle] = useState(track.title);
  const [trackNumber, setTrackNumber] = useState(track.trackNumber);
  const [genre, setGenre] = useState(track.genre ?? "");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function save() {
    setBusy(true);
    setError(null);
    try {
      await backend.stores.tracks.update({
        id: track.id,
        data: { title: title.trim(), trackNumber, genre: genre.trim() || undefined },
      });
      await catalog.reload();
      toast.notify("Track updated");
      onClose();
    } catch (e) {
      setError(messageOf(e));
      setBusy(false);
    }
  }

  return (
    <Modal
      title="Edit track"
      onClose={busy ? () => {} : onClose}
      footer={<DialogFooter busy={busy} canSave={title.trim() !== ""} onClose={onClose} onSave={() => void save()} />}
    >
      <div className="stack">
        <Field label="Title">
          <input value={title} onChange={(e) => setTitle(e.target.value)} autoFocus />
        </Field>
        <div className="grid-2">
          <Field label="Track number">
            <input
              type="number"
              min={1}
              value={trackNumber}
              onChange={(e) => setTrackNumber(Number(e.target.value))}
            />
          </Field>
          <Field label="Genre">
            <input value={genre} onChange={(e) => setGenre(e.target.value)} />
          </Field>
        </div>
        {error && <p className="error">{error}</p>}
      </div>
    </Modal>
  );
}

export function EditAlbumDialog({ album, onClose }: { album: Item<Album>; onClose: () => void }) {
  const backend = useBackend();
  const catalog = useCatalog();
  const toast = useToast();
  const [title, setTitle] = useState(album.title);
  const [year, setYear] = useState(album.year);
  const [coverFile, setCoverFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function save() {
    setBusy(true);
    setError(null);
    let uploaded: BlobRef | undefined;
    try {
      uploaded = coverFile
        ? await uploadBlob(backend.api, NAMESPACES.artwork, "covers", coverFile)
        : undefined;
      await backend.stores.albums.update({
        id: album.id,
        data: { title: title.trim(), year, ...(uploaded ? { cover: uploaded } : {}) },
      });
      if (uploaded) await deleteBlob(backend.api, album.cover);
      await catalog.reload();
      toast.notify("Album updated");
      onClose();
    } catch (e) {
      await deleteBlob(backend.api, uploaded);
      setError(messageOf(e));
      setBusy(false);
    }
  }

  return (
    <Modal
      title="Edit album"
      onClose={busy ? () => {} : onClose}
      footer={<DialogFooter busy={busy} canSave={title.trim() !== ""} onClose={onClose} onSave={() => void save()} />}
    >
      <div className="stack">
        <div className="grid-2">
          <Field label="Title">
            <input value={title} onChange={(e) => setTitle(e.target.value)} autoFocus />
          </Field>
          <Field label="Release year">
            <input
              type="number"
              min={1900}
              max={2100}
              value={year}
              onChange={(e) => setYear(Number(e.target.value))}
            />
          </Field>
        </div>
        <ImagePicker
          label="Replace cover"
          current={album.cover}
          seed={album.id}
          file={coverFile}
          onChange={setCoverFile}
        />
        {error && <p className="error">{error}</p>}
      </div>
    </Modal>
  );
}
