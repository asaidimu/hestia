import { useRef, useState, type DragEvent } from "react";
import { CloudUpload } from "lucide-react";

interface DropZoneProps {
  accept: string;
  multiple?: boolean;
  disabled?: boolean;
  /** Called with the dropped or chosen files. */
  onFiles: (files: File[]) => void;
  /**
   * Open the platform picker. Wails apps must use the native dialog here;
   * an HTML file input hangs inside the desktop webview.
   */
  onBrowse?: () => void;
  title: string;
  hint: string;
}

export function DropZone({ accept, multiple, disabled, onFiles, onBrowse, title, hint }: DropZoneProps) {
  const input = useRef<HTMLInputElement>(null);
  const [over, setOver] = useState(false);

  function accepts(file: File): boolean {
    const allowed = accept.split(",").map((part) => part.trim());
    return allowed.some((rule) =>
      rule.endsWith("/*") ? file.type.startsWith(rule.slice(0, -1)) : file.type === rule,
    );
  }

  function onDrop(event: DragEvent) {
    event.preventDefault();
    setOver(false);
    if (disabled) return;
    const files = [...event.dataTransfer.files].filter(accepts);
    if (files.length > 0) onFiles(multiple ? files : files.slice(0, 1));
  }

  return (
    <div
      className={over ? "dropzone dropzone-over" : "dropzone"}
      onDragOver={(event) => {
        event.preventDefault();
        if (!disabled) setOver(true);
      }}
      onDragLeave={() => setOver(false)}
      onDrop={onDrop}
    >
      <CloudUpload size={28} aria-hidden="true" />
      <p className="dropzone-title">{title}</p>
      <p className="dim">{hint}</p>
      <button
        type="button"
        className="btn btn-outline"
        disabled={disabled}
        onClick={() => (onBrowse ? onBrowse() : input.current?.click())}
      >
        Browse files
      </button>
      {!onBrowse && (
        <input
          ref={input}
          className="sr-only"
          type="file"
          accept={accept}
          multiple={multiple}
          disabled={disabled}
          tabIndex={-1}
          aria-label={title}
          onChange={(event) => {
            const files = [...(event.target.files ?? [])];
            if (files.length > 0) onFiles(files);
            event.target.value = "";
          }}
        />
      )}
    </div>
  );
}
