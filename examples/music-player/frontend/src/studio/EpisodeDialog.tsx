import { useState } from "react";
import { NAMESPACES } from "../domain/names";
import type { BlobRef, Episode, Show } from "../domain/types";
import { messageOf, type Item } from "../lib/entity";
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
import { Field } from "../ui/Field";
import { Modal } from "../ui/Modal";
import { ProgressBar } from "../ui/ProgressBar";
import { useToast } from "../ui/toast";

interface EpisodeDialogProps {
  show: Item<Show>;
  /** Edit this episode; omit to upload a new one. */
  episode?: Item<Episode>;
  onClose: () => void;
}

/** `2026-11-28T09:30` in local time, for `<input type="datetime-local">`. */
function toLocalInput(date: Date): string {
  const offsetMs = date.getTimezoneOffset() * 60_000;
  return new Date(date.getTime() - offsetMs).toISOString().slice(0, 16);
}

function optionalNumber(value: string): number | undefined {
  if (value.trim() === "") return undefined;
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : undefined;
}

export function EpisodeDialog({ show, episode, onClose }: EpisodeDialogProps) {
  const backend = useBackend();
  const catalog = useCatalog();
  const toast = useToast();

  const [file, setFile] = useState<File | null>(null);
  const [durationSec, setDurationSec] = useState(episode?.durationSec ?? 0);
  const [title, setTitle] = useState(episode?.title ?? "");
  const [description, setDescription] = useState(episode?.description ?? "");
  const [season, setSeason] = useState(episode?.season?.toString() ?? "");
  const [number, setNumber] = useState(episode?.episodeNumber?.toString() ?? "");
  const [publishedAt, setPublishedAt] = useState(
    toLocalInput(episode ? new Date(episode.publishedAt) : new Date()),
  );
  const [progress, setProgress] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const canSave = title.trim() !== "" && (episode !== undefined || file !== null) && !busy;

  async function pickFile(picked: File | null) {
    setFile(picked);
    if (!picked) return;
    if (title.trim() === "") setTitle(titleFromFileName(picked.name));
    setDurationSec(await readAudioDuration(picked));
  }

  async function browseAudio() {
    try {
      const [picked] = await pickFiles(backend.api, {
        namespace: NAMESPACES.audio,
        title: "Choose episode audio",
        accept: "audio/*",
        filters: [{ displayName: "Audio", pattern: "*.mp3;*.m4a;*.wav;*.ogg" }],
      });
      await pickFile(picked ?? null);
    } catch (e) {
      setError(messageOf(e));
    }
  }

  async function save() {
    setBusy(true);
    setError(null);
    let audio: BlobRef | undefined;
    try {
      const published = new Date(publishedAt);
      const fields = {
        title: title.trim(),
        description: description.trim(),
        publishedAt: (Number.isNaN(published.getTime()) ? new Date() : published).toISOString(),
        season: optionalNumber(season),
        episodeNumber: optionalNumber(number),
      };

      if (episode) {
        await backend.stores.episodes.update({ id: episode.id, data: fields });
      } else {
        if (!file) throw new Error("Choose an audio file first.");
        audio = await uploadBlob(backend.api, NAMESPACES.audio, "episodes", file, setProgress);
        const created = await backend.stores.episodes.create({
          data: { ...fields, showId: show.id, durationSec, audio },
        });
        if (!created) throw new Error("The server did not create the episode.");
      }
      await catalog.reload();
      toast.notify(episode ? "Episode updated" : "Episode published");
      onClose();
    } catch (e) {
      await deleteBlob(backend.api, audio);
      setError(messageOf(e));
      setBusy(false);
    }
  }

  return (
    <Modal
      title={episode ? "Edit episode" : `New episode for ${show.title}`}
      wide
      onClose={busy ? () => {} : onClose}
      footer={
        <div className="modal-actions">
          <button className="btn btn-ghost" onClick={onClose} disabled={busy}>
            Cancel
          </button>
          <button className="btn btn-primary" onClick={() => void save()} disabled={!canSave}>
            {busy ? "Saving…" : episode ? "Save changes" : "Publish episode"}
          </button>
        </div>
      }
    >
      <div className="stack">
        {!episode && (
          <Field
            label="Audio file"
            hint={file ? `${(file.size / 1_000_000).toFixed(1)} MB, ${formatClock(durationSec)}` : "MP3, M4A, WAV or OGG."}
          >
            <div className="picker-row">
              <button
                type="button"
                className="btn btn-outline"
                disabled={busy}
                onClick={() => void browseAudio()}
              >
                {file ? "Choose another file…" : "Choose audio file…"}
              </button>
              {file && <span className="dim">{file.name}</span>}
            </div>
          </Field>
        )}
        <Field label="Title">
          <input value={title} onChange={(e) => setTitle(e.target.value)} autoFocus={!!episode} />
        </Field>
        <Field label="Description">
          <textarea rows={4} value={description} onChange={(e) => setDescription(e.target.value)} />
        </Field>
        <div className="grid-3">
          <Field label="Season">
            <input type="number" min={1} value={season} onChange={(e) => setSeason(e.target.value)} />
          </Field>
          <Field label="Episode number">
            <input type="number" min={1} value={number} onChange={(e) => setNumber(e.target.value)} />
          </Field>
          <Field label="Publish date">
            <input
              type="datetime-local"
              value={publishedAt}
              onChange={(e) => setPublishedAt(e.target.value)}
            />
          </Field>
        </div>
        {busy && !episode && <ProgressBar value={progress} label="Uploading episode" />}
        {error && <p className="error">{error}</p>}
      </div>
    </Modal>
  );
}
