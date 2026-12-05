import { useRef, useState, type CSSProperties, type PointerEvent } from "react";
import { formatClock } from "../lib/format";
import { usePlayerEngine, usePlayerTime } from "../state/PlayerProvider";

interface SeekBarProps {
  disabled: boolean;
  /** Larger hit area and type, for the Now playing view. */
  large?: boolean;
}

export function SeekBar({ disabled, large }: SeekBarProps) {
  const engine = usePlayerEngine();
  const { positionSec, durationSec, bufferedSec } = usePlayerTime();
  const [dragValue, setDragValue] = useState<number | null>(null);
  const [hover, setHover] = useState<{ percent: number; seconds: number } | null>(null);
  const track = useRef<HTMLDivElement>(null);

  const max = durationSec > 0 ? durationSec : 1;
  const value = Math.min(dragValue ?? positionSec, max);
  const played = (value / max) * 100;
  const buffered = Math.min(100, Math.max(played, (bufferedSec / max) * 100));

  function commit() {
    if (dragValue === null) return;
    engine.seek(dragValue);
    setDragValue(null);
  }

  function onPointerMove(event: PointerEvent) {
    const rect = track.current?.getBoundingClientRect();
    if (!rect || disabled || rect.width === 0) return;
    const fraction = Math.min(1, Math.max(0, (event.clientX - rect.left) / rect.width));
    setHover({ percent: fraction * 100, seconds: fraction * max });
  }

  return (
    <div className={large ? "seek seek-lg" : "seek"}>
      <span className="time">{formatClock(value)}</span>
      <div
        className="seek-track"
        ref={track}
        onPointerMove={onPointerMove}
        onPointerLeave={() => setHover(null)}
      >
        <input
          type="range"
          className="slider slider-seek"
          aria-label="Seek"
          aria-valuetext={`${formatClock(value)} of ${formatClock(max)}`}
          min={0}
          max={max}
          step={0.1}
          value={value}
          disabled={disabled}
          style={{ "--played": `${played}%`, "--buffered": `${buffered}%` } as CSSProperties}
          onChange={(event) => setDragValue(Number(event.target.value))}
          onPointerUp={commit}
          onPointerCancel={commit}
          onKeyUp={commit}
          onBlur={commit}
        />
        {hover && !disabled && (
          <span className="seek-tip" style={{ left: `${hover.percent}%` }} aria-hidden="true">
            {formatClock(hover.seconds)}
          </span>
        )}
      </div>
      <span className="time">{formatClock(durationSec)}</span>
    </div>
  );
}
