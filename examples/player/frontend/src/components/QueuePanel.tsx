import { X } from "lucide-react";
import { QueueList } from "./QueueList";

interface QueuePanelProps {
  open: boolean;
  onClose: () => void;
}

export function QueuePanel({ open, onClose }: QueuePanelProps) {
  if (!open) return null;
  return (
    <aside className="queue" aria-label="Queue">
      <header className="queue-head">
        <h2>Queue</h2>
        <button className="icon-btn" onClick={onClose} aria-label="Close queue">
          <X size={20} />
        </button>
      </header>
      <QueueList />
    </aside>
  );
}
