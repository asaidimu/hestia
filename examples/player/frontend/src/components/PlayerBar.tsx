import { ListMusic, Maximize2 } from "lucide-react";
import { useCoverSeed } from "../state/useCoverColor";
import { usePlayerSelector } from "../state/PlayerProvider";
import { Cover } from "./Cover";
import { LikeButton, PlaybackOptionsButton, SpeedPill } from "./PlaybackControls";
import { SeekBar } from "./SeekBar";
import { Transport } from "./Transport";
import { VolumeControl } from "./VolumeControl";

interface PlayerBarProps {
  queueOpen: boolean;
  onToggleQueue: () => void;
  onOpenNowPlaying: () => void;
}

/** The floating player dock. */
export function PlayerBar({ queueOpen, onToggleQueue, onOpenNowPlaying }: PlayerBarProps) {
  const item = usePlayerSelector((s) => s.queue[s.index] ?? null);
  const error = usePlayerSelector((s) => s.error);
  const seed = useCoverSeed(item);
  const isEpisode = item?.kind === "episode";

  return (
    <footer className="dock" aria-label="Player">
      <button
        className="dock-now"
        onClick={onOpenNowPlaying}
        disabled={!item}
        aria-label={item ? `Open now playing: ${item.title}` : "Nothing playing"}
      >
        {item ? (
          <>
            <Cover
              blob={item.cover}
              seed={seed}
              kind={item.kind === "episode" ? "podcast" : "music"}
              className="cover-md"
            />
            <span className="np-text">
              <span className="np-title">{item.title}</span>
              <span className={error ? "np-sub np-error" : "np-sub"}>{error ?? item.subtitle}</span>
            </span>
          </>
        ) : (
          <span className="np-empty">Choose something to play</span>
        )}
      </button>

      <div className="dock-center">
        <Transport />
        <SeekBar disabled={!item} />
      </div>

      <div className="dock-side">
        {isEpisode && <SpeedPill />}
        <LikeButton />
        <PlaybackOptionsButton />
        <button
          className={queueOpen ? "icon-btn active" : "icon-btn"}
          onClick={onToggleQueue}
          aria-label="Queue"
          aria-pressed={queueOpen}
        >
          <ListMusic size={20} />
        </button>
        <VolumeControl />
        <button
          className="icon-btn dock-expand"
          onClick={onOpenNowPlaying}
          disabled={!item}
          aria-label="Open now playing"
        >
          <Maximize2 size={18} />
        </button>
      </div>
    </footer>
  );
}
