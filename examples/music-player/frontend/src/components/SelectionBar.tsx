import { useEffect, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { X } from "lucide-react";

interface SelectionBarProps {
  count: number;
  total: number;
  onSelectAll: () => void;
  onClear: () => void;
  /** Shown instead of the actions while a bulk operation runs, e.g. "Liking… 12/40". */
  busy?: string | null;
  children: ReactNode;
}

/**
 * The floating bar that appears while items are selected. It is rendered into
 * the app root, not into the page: a glass panel (backdrop-filter) would
 * otherwise trap `position: fixed` inside itself.
 */
export function SelectionBar({ count, total, onSelectAll, onClear, busy, children }: SelectionBarProps) {
  const [root, setRoot] = useState<HTMLElement | null>(null);
  useEffect(() => setRoot(document.querySelector<HTMLElement>(".app")), []);

  if (count === 0 || !root) return null;

  return createPortal(
    <div className="selbar" role="toolbar" aria-label="Selection actions">
      <div className="selbar-info" role="status">
        <strong>{count} selected</strong>
        {count < total && (
          <button className="link-btn" onClick={onSelectAll} disabled={busy !== null && busy !== undefined}>
            Select all {total}
          </button>
        )}
      </div>
      <div className="selbar-actions">
        {busy ? (
          <span className="selbar-busy">
            <span className="spinner spinner-sm" aria-hidden="true" />
            {busy}
          </span>
        ) : (
          children
        )}
      </div>
      <button className="icon-btn" onClick={onClear} aria-label="Clear selection" disabled={!!busy}>
        <X size={18} />
      </button>
    </div>,
    root,
  );
}
