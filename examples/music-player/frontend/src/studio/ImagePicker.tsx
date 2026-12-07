import { useEffect, useState } from "react";
import type { BlobRef } from "../domain/types";
import { NAMESPACES } from "../domain/names";
import { Cover, type CoverKind } from "../components/Cover";
import { messageOf } from "../lib/entity";
import { pickFiles } from "../lib/uploads";
import { useBackend } from "../state/backend";

interface ImagePickerProps {
  label: string;
  /** The artwork already stored, if any. */
  current?: BlobRef;
  seed: string;
  kind?: CoverKind;
  file: File | null;
  onChange: (file: File | null) => void;
}

export function ImagePicker({ label, current, seed, kind, file, onChange }: ImagePickerProps) {
  const backend = useBackend();
  const [preview, setPreview] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!file) {
      setPreview(null);
      return;
    }
    const url = URL.createObjectURL(file);
    setPreview(url);
    return () => URL.revokeObjectURL(url);
  }, [file]);

  async function browse() {
    setError(null);
    try {
      const [picked] = await pickFiles(backend.api, {
        namespace: NAMESPACES.artwork,
        title: label,
        accept: "image/*",
        filters: [{ displayName: "Images", pattern: "*.png;*.jpg;*.jpeg;*.webp" }],
      });
      if (picked) onChange(picked);
    } catch (e) {
      setError(messageOf(e));
    }
  }

  return (
    <div className="picker">
      {preview ? (
        <div className="cover cover-lg">
          <img src={preview} alt="" />
        </div>
      ) : (
        <Cover blob={current} seed={seed} kind={kind} className="cover-lg" />
      )}
      <div className="field">
        <span className="field-label">{label}</span>
        <div className="picker-row">
          <button type="button" className="btn btn-outline" onClick={() => void browse()}>
            {file ? "Choose another image…" : "Choose image…"}
          </button>
          {file && (
            <button type="button" className="btn btn-ghost" onClick={() => onChange(null)}>
              Remove
            </button>
          )}
        </div>
        {error ? (
          <span className="error">{error}</span>
        ) : (
          <span className="field-hint">Square images look best. JPEG, PNG or WebP.</span>
        )}
      </div>
    </div>
  );
}
