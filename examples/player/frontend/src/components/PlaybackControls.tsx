import { useState } from "react";
import { Heart, SlidersHorizontal } from "lucide-react";
import { eqIsActive } from "../state/eq";
import { usePlayerEngine, usePlayerSelector } from "../state/PlayerProvider";
import { useLikes } from "../state/useLikes";
import { PlaybackDialog } from "./PlaybackDialog";

/** Speeds the quick pill steps through. */
const QUICK_RATES = [0.75, 1, 1.25, 1.5, 1.75, 2] as const;

/** Tap to step through the common playback speeds. Shown for podcasts. */
export function SpeedPill() {
  const engine = usePlayerEngine();
  const rate = usePlayerSelector((s) => s.rate);

  function cycle() {
    const next = QUICK_RATES.find((candidate) => candidate > rate + 0.001) ?? QUICK_RATES[0];
    engine.setRate(next);
  }

  return (
    <button
      className={rate === 1 ? "pill-btn" : "pill-btn pill-btn-on"}
      onClick={cycle}
      aria-label={`Playback speed ${rate} times. Tap to change.`}
    >
      {rate}×
    </button>
  );
}

/** Opens the Playback dialog. Lit when speed, sleep timer, crossfade or EQ are in use. */
export function PlaybackOptionsButton() {
  const [open, setOpen] = useState(false);
  const active = usePlayerSelector(
    (s) => s.rate !== 1 || s.sleep.mode !== "off" || s.crossfadeSec > 0 || eqIsActive(s.eq),
  );

  return (
    <>
      <button
        className={active ? "icon-btn active" : "icon-btn"}
        onClick={() => setOpen(true)}
        aria-label="Playback options"
        aria-haspopup="dialog"
      >
        <SlidersHorizontal size={20} />
      </button>
      {open && <PlaybackDialog onClose={() => setOpen(false)} />}
    </>
  );
}

/** Heart for the track that is playing. Renders nothing for podcasts or when likes are unavailable. */
export function LikeButton() {
  const likes = useLikes();
  const trackId = usePlayerSelector((s) => {
    const item = s.queue[s.index];
    return item?.kind === "track" ? item.mediaId : null;
  });
  if (!likes.available || trackId === null) return null;
  const liked = likes.isLiked(trackId);

  return (
    <button
      className={liked ? "icon-btn row-heart-on" : "icon-btn"}
      onClick={() => void likes.toggle(trackId)}
      aria-label={liked ? "Unlike this song" : "Like this song"}
      aria-pressed={liked}
    >
      <Heart size={20} fill={liked ? "currentColor" : "none"} />
    </button>
  );
}
