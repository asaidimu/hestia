import { useState } from "react";
import { Trash2 } from "lucide-react";
import { NAMESPACES } from "../domain/names";
import { messageOf } from "../lib/entity";
import { formatClock } from "../lib/format";
import {
  deleteBlob,
  pickFiles,
  readAudioDuration,
  titleFromFileName,
  uploadBlob,
} from "../lib/uploads";
import { useBackend } from "../state/backend";
import { useCatalog } from "../state/catalog";
import { DropZone } from "../components/DropZone";
import { Field } from "../ui/Field";
import { Modal } from "../ui/Modal";
import { ProgressBar } from "../ui/ProgressBar";
import { useToast } from "../ui/toast";
import { ImagePicker } from "./ImagePicker";

const NEW = "__new__";

interface Draft {
  id: string;
  file: File;
  title: string;
  /** Null means "next free number in the album". */
  trackNumber: number | null;
  durationSec: number;
  status: "ready" | "uploading" | "done" | "error";
  progress: number;
  error?: string;
}

function megabytes(bytes: number): string {
  return `${(bytes / 1_000_000).toFixed(1)} MB`;
}

export function UploadTracksDialog({ onClose }: { onClose: () => void }) {
  const backend = useBackend();
  const catalog = useCatalog();
  const toast = useToast();

  const [drafts, setDrafts] = useState<Draft[]>([]);
  const [artistChoice, setArtistChoice] = useState<string>(catalog.artists[0]?.id ?? NEW);
  const [newArtist, setNewArtist] = useState("");
  const [albumChoice, setAlbumChoice] = useState<string>(NEW);
  const [newAlbum, setNewAlbum] = useState("");
  const [year, setYear] = useState(new Date().getFullYear());
  const [coverFile, setCoverFile] = useState<File | null>(null);
  const [genre, setGenre] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const artistAlbums =
    artistChoice === NEW ? [] : catalog.albums.filter((album) => album.artistId === artistChoice);
  const albumIsNew = artistChoice === NEW || albumChoice === NEW;

  function patchDraft(id: string, patch: Partial<Draft>) {
    setDrafts((current) => current.map((draft) => (draft.id === id ? { ...draft, ...patch } : draft)));
  }

  async function addFiles(picked: File[]) {
    const added: Draft[] = picked.map((file) => ({
      id: crypto.randomUUID(),
      file,
      title: titleFromFileName(file.name),
      trackNumber: null,
      durationSec: 0,
      status: "ready",
      progress: 0,
    }));
    setDrafts((current) => [...current, ...added]);
    for (const draft of added) {
      const durationSec = await readAudioDuration(draft.file);
      patchDraft(draft.id, { durationSec });
    }
  }

  async function browseTracks() {
    try {
      const files = await pickFiles(backend.api, {
        namespace: NAMESPACES.audio,
        title: "Add audio tracks",
        accept: "audio/*",
        multiple: true,
        filters: [{ displayName: "Audio", pattern: "*.mp3;*.m4a;*.wav;*.flac;*.ogg" }],
      });
      if (files.length > 0) await addFiles(files);
    } catch (e) {
      setError(messageOf(e));
    }
  }

  const pending = drafts.filter((draft) => draft.status === "ready" || draft.status === "error");
  const artistValid = artistChoice !== NEW || newArtist.trim() !== "";
  const albumValid = !albumIsNew || newAlbum.trim() !== "";
  const titlesValid = pending.every((draft) => draft.title.trim() !== "");
  const canUpload = !busy && pending.length > 0 && artistValid && albumValid && titlesValid;

  async function upload() {
    setBusy(true);
    setError(null);
    try {
      // Resolve the artist and album first, reloading so that a retry after a
      // failed file reuses them instead of creating duplicates.
      let artistId = artistChoice;
      if (artistId === NEW) {
        const created = await backend.stores.artists.create({ data: { name: newArtist.trim() } });
        if (!created) throw new Error("The server did not create the artist.");
        artistId = created._id_;
        await catalog.reload();
        setArtistChoice(artistId);
      }

      let albumId = artistChoice === NEW ? NEW : albumChoice;
      if (albumId === NEW) {
        const cover = coverFile
          ? await uploadBlob(backend.api, NAMESPACES.artwork, "covers", coverFile)
          : undefined;
        const created = await backend.stores.albums.create({
          data: { title: newAlbum.trim(), artistId, year, cover },
        });
        if (!created) {
          await deleteBlob(backend.api, cover);
          throw new Error("The server did not create the album.");
        }
        albumId = created._id_;
        await catalog.reload();
        setAlbumChoice(albumId);
        setCoverFile(null);
      }

      let nextNumber = catalog.tracks.filter((track) => track.albumId === albumId).length + 1;
      let uploaded = 0;

      for (const draft of pending) {
        patchDraft(draft.id, { status: "uploading", progress: 0, error: undefined });
        try {
          const audio = await uploadBlob(
            backend.api,
            NAMESPACES.audio,
            "tracks",
            draft.file,
            (fraction) => patchDraft(draft.id, { progress: fraction }),
          );
          const created = await backend.stores.tracks.create({
            data: {
              title: draft.title.trim(),
              artistId,
              albumId,
              trackNumber: draft.trackNumber ?? nextNumber++,
              durationSec: draft.durationSec,
              genre: genre.trim() || undefined,
              audio,
              playCount: 0,
            },
          });
          if (!created) {
            await deleteBlob(backend.api, audio);
            throw new Error("The server did not create the track.");
          }
          patchDraft(draft.id, { status: "done", progress: 1 });
          uploaded++;
        } catch (e) {
          patchDraft(draft.id, { status: "error", error: messageOf(e) });
        }
      }

      await catalog.reload();
      if (uploaded === pending.length) {
        toast.notify(uploaded === 1 ? "Track uploaded" : `${uploaded} tracks uploaded`);
        onClose();
      } else {
        setError(`${pending.length - uploaded} of ${pending.length} uploads failed. Fix the problem and upload again.`);
      }
    } catch (e) {
      setError(messageOf(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      title="Upload tracks"
      wide
      onClose={busy ? () => {} : onClose}
      footer={
        <div className="modal-actions">
          <button className="btn btn-ghost" onClick={onClose} disabled={busy}>
            Close
          </button>
          <button className="btn btn-primary" onClick={() => void upload()} disabled={!canUpload}>
            {busy ? "Uploading…" : pending.length === 1 ? "Upload 1 track" : `Upload ${pending.length} tracks`}
          </button>
        </div>
      }
    >
      <div className="stack">
        <div className="grid-2">
          <Field label="Artist">
            <select
              value={artistChoice}
              onChange={(event) => {
                setArtistChoice(event.target.value);
                setAlbumChoice(NEW);
              }}
              disabled={busy}
            >
              {catalog.artists.map((artist) => (
                <option key={artist.id} value={artist.id}>
                  {artist.name}
                </option>
              ))}
              <option value={NEW}>New artist…</option>
            </select>
          </Field>
          {artistChoice === NEW ? (
            <Field label="New artist name">
              <input value={newArtist} onChange={(e) => setNewArtist(e.target.value)} disabled={busy} />
            </Field>
          ) : (
            <Field label="Album">
              <select
                value={albumChoice}
                onChange={(event) => setAlbumChoice(event.target.value)}
                disabled={busy}
              >
                {artistAlbums.map((album) => (
                  <option key={album.id} value={album.id}>
                    {album.title}
                  </option>
                ))}
                <option value={NEW}>New album…</option>
              </select>
            </Field>
          )}
        </div>

        {albumIsNew && (
          <div className="stack">
            <div className="grid-2">
              <Field label="New album title">
                <input value={newAlbum} onChange={(e) => setNewAlbum(e.target.value)} disabled={busy} />
              </Field>
              <Field label="Release year">
                <input
                  type="number"
                  min={1900}
                  max={2100}
                  value={year}
                  onChange={(e) => setYear(Number(e.target.value))}
                  disabled={busy}
                />
              </Field>
            </div>
            <ImagePicker
              label="Album cover"
              seed="new-album"
              file={coverFile}
              onChange={setCoverFile}
            />
          </div>
        )}

        <Field label="Genre" hint="Applied to every track in this upload. Optional.">
          <input value={genre} onChange={(e) => setGenre(e.target.value)} disabled={busy} />
        </Field>

        <DropZone
          accept="audio/*"
          multiple
          disabled={busy}
          onFiles={(files) => void addFiles(files)}
          onBrowse={() => void browseTracks()}
          title="Drop audio files here"
          hint="MP3, M4A, WAV, FLAC or OGG. Add as many as you like."
        />

        {drafts.length > 0 && (
          <ul className="drafts">
            {drafts.map((draft) => (
              <li key={draft.id} className="draft">
                <div className="draft-fields">
                  <input
                    className="draft-number"
                    type="number"
                    min={1}
                    placeholder="Auto"
                    aria-label={`Track number for ${draft.title}`}
                    value={draft.trackNumber ?? ""}
                    disabled={busy || draft.status === "done"}
                    onChange={(e) =>
                      patchDraft(draft.id, {
                        trackNumber: e.target.value === "" ? null : Number(e.target.value),
                      })
                    }
                  />
                  <input
                    className="draft-title"
                    aria-label="Track title"
                    value={draft.title}
                    disabled={busy || draft.status === "done"}
                    onChange={(e) => patchDraft(draft.id, { title: e.target.value })}
                  />
                  <span className="dim draft-meta">
                    {draft.durationSec > 0 ? formatClock(draft.durationSec) : "…"} ·{" "}
                    {megabytes(draft.file.size)}
                  </span>
                  <button
                    className="icon-btn"
                    aria-label={`Remove ${draft.title}`}
                    disabled={busy || draft.status === "uploading"}
                    onClick={() => setDrafts((current) => current.filter((d) => d.id !== draft.id))}
                  >
                    <Trash2 size={18} />
                  </button>
                </div>
                {draft.status === "uploading" && <ProgressBar value={draft.progress} label={`Uploading ${draft.title}`} />}
                {draft.status === "done" && <p className="ok">Uploaded</p>}
                {draft.status === "error" && <p className="error">{draft.error}</p>}
              </li>
            ))}
          </ul>
        )}

        {error && <p className="error">{error}</p>}
      </div>
    </Modal>
  );
}
