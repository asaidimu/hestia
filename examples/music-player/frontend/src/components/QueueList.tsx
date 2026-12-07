import { Play, X } from "lucide-react";
import { useCoverSeed } from "../state/useCoverColor";
import { usePlayerEngine, usePlayerState } from "../state/PlayerProvider";
import type { QueueItem } from "../state/player";
import { Cover } from "./Cover";

function QueueRow({
  item,
  current,
  onJump,
  onRemove,
}: {
  item: QueueItem;
  current?: boolean;
  onJump?: () => void;
  onRemove?: () => void;
}) {
  const seed = useCoverSeed(item);
  return (
    <div className={current ? "queue-item queue-item-current" : "queue-item"}>
      <Cover
        blob={item.cover}
        seed={seed}
        kind={item.kind === "episode" ? "podcast" : "music"}
        className="cover-sm"
      />
      <div className="row-text">
        <span className="row-title">{item.title}</span>
        <span className="row-sub">{item.subtitle}</span>
      </div>
      {onJump && (
        <button className="icon-btn" onClick={onJump} aria-label={`Play ${item.title} now`}>
          <Play size={18} fill="currentColor" />
        </button>
      )}
      {onRemove && (
        <button className="icon-btn" onClick={onRemove} aria-label={`Remove ${item.title} from queue`}>
          <X size={18} />
        </button>
      )}
    </div>
  );
}

/** Now playing plus everything queued after it. */
export function QueueList() {
  const engine = usePlayerEngine();
  const state = usePlayerState();

  const current = state.queue[state.index] ?? null;
  if (!current) {
    return <p className="queue-empty">Nothing is queued. Play a track or episode to start.</p>;
  }

  const upcoming = state.queue
    .map((item, index) => ({ item, index }))
    .filter(({ index }) => index > state.index);

  return (
    <>
      <h3 className="queue-section">Now playing</h3>
      <QueueRow item={current} current />

      <div className="queue-section-row">
        <h3 className="queue-section">Next up</h3>
        <button className="link-btn" onClick={() => engine.stop()}>
          Clear queue
        </button>
      </div>
      {upcoming.length === 0 && <p className="queue-empty">That is the last item.</p>}
      {upcoming.map(({ item, index }) => (
        <QueueRow
          key={`${item.key}-${index}`}
          item={item}
          onJump={() => engine.jumpTo(index)}
          onRemove={() => engine.removeAt(index)}
        />
      ))}
    </>
  );
}
