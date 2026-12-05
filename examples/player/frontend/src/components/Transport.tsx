import { Pause, Play, Repeat, Repeat1, RotateCcw, RotateCw, Shuffle, SkipBack, SkipForward } from "lucide-react";
import { usePlayerEngine, usePlayerSelector } from "../state/PlayerProvider";

const EPISODE_SKIP_SEC = 15;

/** Shuffle, previous, play/pause, next and repeat; skip buttons replace shuffle and repeat for episodes. */
export function Transport({ size = "md" }: { size?: "md" | "lg" }) {
  const engine = usePlayerEngine();
  const hasItem = usePlayerSelector((s) => s.index >= 0);
  const isEpisode = usePlayerSelector((s) => s.queue[s.index]?.kind === "episode");
  const shuffle = usePlayerSelector((s) => s.shuffle);
  const repeat = usePlayerSelector((s) => s.repeat);
  const loading = usePlayerSelector((s) => s.status === "loading");
  const showPause = usePlayerSelector(
    (s) => s.status === "playing" || (s.status === "loading" && s.willPlay),
  );

  const RepeatIcon = repeat === "one" ? Repeat1 : Repeat;
  const iconSize = size === "lg" ? 26 : 20;

  return (
    <div className={size === "lg" ? "transport-buttons transport-lg" : "transport-buttons"}>
      {isEpisode ? (
        <button
          className="icon-btn"
          onClick={() => engine.skipBy(-EPISODE_SKIP_SEC)}
          aria-label={`Back ${EPISODE_SKIP_SEC} seconds`}
        >
          <RotateCcw size={iconSize} />
        </button>
      ) : (
        <button
          className={shuffle ? "icon-btn active" : "icon-btn"}
          onClick={() => engine.toggleShuffle()}
          aria-label="Shuffle"
          aria-pressed={shuffle}
          disabled={!hasItem}
        >
          <Shuffle size={iconSize} />
        </button>
      )}
      <button
        className="icon-btn"
        onClick={() => engine.previous()}
        aria-label="Previous"
        disabled={!hasItem}
      >
        <SkipBack size={iconSize + 2} fill="currentColor" />
      </button>
      <button
        className={loading ? "play-btn play-btn-bar is-loading" : "play-btn play-btn-bar"}
        onClick={() => engine.togglePlay()}
        aria-label={showPause ? "Pause" : "Play"}
        aria-busy={loading}
        disabled={!hasItem}
      >
        {showPause ? <Pause fill="currentColor" /> : <Play fill="currentColor" />}
      </button>
      <button
        className="icon-btn"
        onClick={() => engine.next()}
        aria-label="Next"
        disabled={!hasItem}
      >
        <SkipForward size={iconSize + 2} fill="currentColor" />
      </button>
      {isEpisode ? (
        <button
          className="icon-btn"
          onClick={() => engine.skipBy(EPISODE_SKIP_SEC)}
          aria-label={`Forward ${EPISODE_SKIP_SEC} seconds`}
        >
          <RotateCw size={iconSize} />
        </button>
      ) : (
        <button
          className={repeat === "off" ? "icon-btn" : "icon-btn active"}
          onClick={() => engine.cycleRepeat()}
          aria-label={`Repeat: ${repeat}`}
          disabled={!hasItem}
        >
          <RepeatIcon size={iconSize} />
        </button>
      )}
    </div>
  );
}
