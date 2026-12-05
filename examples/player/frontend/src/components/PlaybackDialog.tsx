import { useEffect, useState } from "react";
import { EQ_BANDS, EQ_PRESETS, EQ_RANGE_DB, bandLabel, flatEq } from "../state/eq";
import { RATE_OPTIONS, MAX_CROSSFADE_SEC } from "../state/settings";
import { usePlayerEngine, usePlayerState } from "../state/PlayerProvider";
import { Modal } from "../ui/Modal";

const SLEEP_MINUTES = [5, 10, 15, 30, 45, 60] as const;

function formatRate(rate: number): string {
  return `${rate}×`;
}

/** Seconds left until `endsAt`, refreshed every second. */
function useRemaining(endsAt: number | null): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (endsAt === null) return;
    setNow(Date.now());
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [endsAt]);
  return endsAt === null ? 0 : Math.max(0, Math.ceil((endsAt - now) / 1000));
}

function formatCountdown(totalSeconds: number): string {
  const minutes = Math.floor(totalSeconds / 60);
  const seconds = totalSeconds % 60;
  return `${minutes}:${seconds.toString().padStart(2, "0")}`;
}

/** Speed, sleep timer, gapless, crossfade and equalizer. */
export function PlaybackDialog({ onClose }: { onClose: () => void }) {
  const engine = usePlayerEngine();
  const state = usePlayerState();
  const item = state.queue[state.index];
  const kindLabel = item?.kind === "episode" ? "podcasts" : "music";
  const sleepEndsAt = state.sleep.mode === "time" ? state.sleep.endsAt : null;
  const remaining = useRemaining(sleepEndsAt);
  const { eq, effects } = state;

  return (
    <Modal title="Playback" wide onClose={onClose}>
      <div className="stack-lg">
        <section className="stack" aria-labelledby="pb-speed">
          <h3 className="pb-heading" id="pb-speed">
            Speed
          </h3>
          <p className="dim">Remembered separately for music and podcasts. Changing it now applies to {kindLabel}.</p>
          <div className="chips" role="group" aria-label="Playback speed">
            {RATE_OPTIONS.map((rate) => (
              <button
                key={rate}
                className={rate === state.rate ? "chip chip-on" : "chip"}
                aria-pressed={rate === state.rate}
                onClick={() => engine.setRate(rate)}
              >
                {formatRate(rate)}
              </button>
            ))}
          </div>
        </section>

        <section className="stack" aria-labelledby="pb-sleep">
          <h3 className="pb-heading" id="pb-sleep">
            Sleep timer
          </h3>
          <div className="chips" role="group" aria-label="Sleep timer">
            <button
              className={state.sleep.mode === "off" ? "chip chip-on" : "chip"}
              aria-pressed={state.sleep.mode === "off"}
              onClick={() => engine.setSleep("off")}
            >
              Off
            </button>
            {SLEEP_MINUTES.map((minutes) => (
              <button key={minutes} className="chip" onClick={() => engine.setSleep(minutes)}>
                {minutes} min
              </button>
            ))}
            <button
              className={state.sleep.mode === "track" ? "chip chip-on" : "chip"}
              aria-pressed={state.sleep.mode === "track"}
              onClick={() => engine.setSleep("track")}
            >
              End of track
            </button>
          </div>
          {state.sleep.mode === "time" && (
            <p className="pb-status" role="status">
              Playback fades out and stops in {formatCountdown(remaining)}.{" "}
              <button className="link-btn" onClick={() => engine.setSleep("off")}>
                Cancel
              </button>
            </p>
          )}
          {state.sleep.mode === "track" && (
            <p className="pb-status" role="status">
              Playback stops when this {item?.kind === "episode" ? "episode" : "track"} ends.
            </p>
          )}
        </section>

        <section className="stack" aria-labelledby="pb-flow">
          <h3 className="pb-heading" id="pb-flow">
            Transitions
          </h3>
          <label className="check">
            <input
              type="checkbox"
              checked={state.gapless}
              onChange={(event) => engine.setGapless(event.target.checked)}
            />
            Gapless: preload the next song and switch with no pause
          </label>
          <label className="field">
            <span className="field-label">
              Crossfade: {state.crossfadeSec === 0 ? "off" : `${state.crossfadeSec} seconds`}
            </span>
            <input
              type="range"
              className="pb-range"
              min={0}
              max={MAX_CROSSFADE_SEC}
              step={1}
              value={state.crossfadeSec}
              disabled={!effects}
              aria-valuetext={state.crossfadeSec === 0 ? "off" : `${state.crossfadeSec} seconds`}
              onChange={(event) => engine.setCrossfade(Number(event.target.value))}
            />
          </label>
        </section>

        <section className="stack" aria-labelledby="pb-eq">
          <div className="pb-eq-head">
            <h3 className="pb-heading" id="pb-eq">
              Equalizer
            </h3>
            <label className="check">
              <input
                type="checkbox"
                checked={eq.enabled}
                disabled={!effects}
                onChange={(event) => engine.setEq({ enabled: event.target.checked })}
              />
              On
            </label>
          </div>

          {!effects && (
            <p className="dim">
              The equalizer and crossfade need audio served from the same origin as the app. They are off
              here because this audio comes from another origin.
            </p>
          )}

          <div className="pb-eq-controls">
            <label className="field">
              <span className="field-label">Preset</span>
              <select
                value={eq.preset}
                disabled={!effects}
                onChange={(event) => {
                  const preset = event.target.value;
                  const gains = EQ_PRESETS[preset];
                  if (gains) engine.setEq({ preset, gains: [...gains], enabled: true });
                }}
              >
                {eq.preset === "Custom" && <option value="Custom">Custom</option>}
                {Object.keys(EQ_PRESETS).map((name) => (
                  <option key={name} value={name}>
                    {name}
                  </option>
                ))}
              </select>
            </label>
            <button
              className="btn btn-outline btn-sm"
              disabled={!effects}
              onClick={() => engine.setEq({ ...flatEq(), enabled: eq.enabled })}
            >
              Reset
            </button>
          </div>

          <div className="eq-bands" role="group" aria-label="Equalizer bands">
            {EQ_BANDS.map((hertz, index) => (
              <label key={hertz} className="eq-band">
                <span className="eq-db">{eq.gains[index] > 0 ? `+${eq.gains[index]}` : eq.gains[index]}</span>
                <input
                  type="range"
                  className="eq-slider"
                  min={-EQ_RANGE_DB}
                  max={EQ_RANGE_DB}
                  step={1}
                  value={eq.gains[index]}
                  disabled={!effects}
                  aria-label={`${bandLabel(hertz)} hertz`}
                  aria-valuetext={`${eq.gains[index]} decibels`}
                  onChange={(event) => {
                    const gains = [...eq.gains];
                    gains[index] = Number(event.target.value);
                    engine.setEq({ gains, enabled: true });
                  }}
                />
                <span className="eq-hz">{bandLabel(hertz)}</span>
              </label>
            ))}
          </div>
        </section>
      </div>
    </Modal>
  );
}
