import { useState } from "react";
import { NAMESPACES } from "../domain/names";
import type { BlobRef, Show } from "../domain/types";
import { messageOf, type Item } from "../lib/entity";
import { deleteBlob, uploadBlob } from "../lib/uploads";
import { useBackend } from "../state/backend";
import { useCatalog } from "../state/catalog";
import { Field } from "../ui/Field";
import { Modal } from "../ui/Modal";
import { useToast } from "../ui/toast";
import { ImagePicker } from "./ImagePicker";

interface ShowDialogProps {
  /** Edit this show; omit to create a new one. */
  show?: Item<Show>;
  onClose: () => void;
  /** Called with the id of the created or edited show. */
  onSaved?: (id: string) => void;
}

const LANGUAGES = ["en", "sw", "fr", "ar", "es", "pt", "de"];

export function ShowDialog({ show, onClose, onSaved }: ShowDialogProps) {
  const backend = useBackend();
  const catalog = useCatalog();
  const toast = useToast();
  const [title, setTitle] = useState(show?.title ?? "");
  const [author, setAuthor] = useState(show?.author ?? "");
  const [description, setDescription] = useState(show?.description ?? "");
  const [language, setLanguage] = useState(show?.language ?? "en");
  const [category, setCategory] = useState(show?.category ?? "");
  const [coverFile, setCoverFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const canSave = title.trim() !== "" && author.trim() !== "" && !busy;

  async function save() {
    setBusy(true);
    setError(null);
    let uploaded: BlobRef | undefined;
    try {
      uploaded = coverFile
        ? await uploadBlob(backend.api, NAMESPACES.artwork, "covers", coverFile)
        : undefined;
      const fields = {
        title: title.trim(),
        author: author.trim(),
        description: description.trim(),
        language: language.trim() || "en",
        category: category.trim(),
      };

      let id: string;
      if (show) {
        await backend.stores.shows.update({
          id: show.id,
          data: { ...fields, ...(uploaded ? { cover: uploaded } : {}) },
        });
        if (uploaded) await deleteBlob(backend.api, show.cover);
        id = show.id;
      } else {
        const created = await backend.stores.shows.create({
          data: { ...fields, cover: uploaded },
        });
        if (!created) throw new Error("The server did not create the show.");
        id = created._id_;
      }
      await catalog.reload();
      toast.notify(show ? "Show updated" : "Show created");
      onSaved?.(id);
      onClose();
    } catch (e) {
      await deleteBlob(backend.api, uploaded);
      setError(messageOf(e));
      setBusy(false);
    }
  }

  return (
    <Modal
      title={show ? "Edit show" : "New show"}
      onClose={busy ? () => {} : onClose}
      footer={
        <div className="modal-actions">
          <button className="btn btn-ghost" onClick={onClose} disabled={busy}>
            Cancel
          </button>
          <button className="btn btn-primary" onClick={() => void save()} disabled={!canSave}>
            {busy ? "Saving…" : show ? "Save changes" : "Create show"}
          </button>
        </div>
      }
    >
      <div className="stack">
        <div className="grid-2">
          <Field label="Title">
            <input value={title} onChange={(e) => setTitle(e.target.value)} autoFocus />
          </Field>
          <Field label="Host or publisher">
            <input value={author} onChange={(e) => setAuthor(e.target.value)} />
          </Field>
        </div>
        <Field label="Description">
          <textarea rows={4} value={description} onChange={(e) => setDescription(e.target.value)} />
        </Field>
        <div className="grid-2">
          <Field label="Category" hint="For example News, Comedy or Business.">
            <input value={category} onChange={(e) => setCategory(e.target.value)} />
          </Field>
          <Field label="Language" hint="A language code such as en or sw.">
            <input
              value={language}
              onChange={(e) => setLanguage(e.target.value)}
              list="show-languages"
            />
            <datalist id="show-languages">
              {LANGUAGES.map((code) => (
                <option key={code} value={code} />
              ))}
            </datalist>
          </Field>
        </div>
        <ImagePicker
          label="Show cover"
          kind="podcast"
          current={show?.cover}
          seed={show?.id ?? "new-show"}
          file={coverFile}
          onChange={setCoverFile}
        />
        {error && <p className="error">{error}</p>}
      </div>
    </Modal>
  );
}
