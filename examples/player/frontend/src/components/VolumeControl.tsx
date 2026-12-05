import type { CSSProperties } from "react";
import { Volume1, Volume2, VolumeX } from "lucide-react";
import { usePlayerEngine, usePlayerSelector } from "../state/PlayerProvider";

export function VolumeControl() {
  const engine = usePlayerEngine();
  const volume = usePlayerSelector((s) => s.volume);
  const muted = usePlayerSelector((s) => s.muted);
  const level = muted ? 0 : volume;
  const Icon = level === 0 ? VolumeX : level < 0.5 ? Volume1 : Volume2;

  return (
    <div className="volume">
      <button
        className="icon-btn"
        onClick={() => engine.toggleMute()}
        aria-label={muted ? "Unmute" : "Mute"}
      >
        <Icon size={20} />
      </button>
      <input
        type="range"
        className="slider"
        aria-label="Volume"
        aria-valuetext={`${Math.round(level * 100)} percent`}
        min={0}
        max={1}
        step={0.01}
        value={level}
        style={{ "--played": `${level * 100}%` } as CSSProperties}
        onChange={(event) => engine.setVolume(Number(event.target.value))}
      />
    </div>
  );
}
