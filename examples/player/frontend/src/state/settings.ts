import { EQ_BANDS, EQ_RANGE_DB, flatEq, type EqState } from "./eq";

export interface PlaybackSettings {
  /** Seconds of overlap between tracks; 0 turns crossfade off. */
  crossfadeSec: number;
  /** Preload the next track and switch with no audible gap. */
  gapless: boolean;
  eq: EqState;
  /** Playback speed, remembered separately for music and podcasts. */
  rates: { track: number; episode: number };
}

export const MAX_CROSSFADE_SEC = 12;
export const MIN_RATE = 0.5;
export const MAX_RATE = 3;
export const RATE_OPTIONS = [0.5, 0.75, 1, 1.25, 1.5, 1.75, 2, 2.5, 3] as const;

const STORAGE_KEY = "hestia.playback";

export function defaultSettings(): PlaybackSettings {
  return { crossfadeSec: 0, gapless: true, eq: flatEq(), rates: { track: 1, episode: 1 } };
}

function clampNumber(value: unknown, min: number, max: number, fallback: number): number {
  return typeof value === "number" && Number.isFinite(value)
    ? Math.min(max, Math.max(min, value))
    : fallback;
}

/** Read the saved settings, repairing anything missing or out of range. */
export function loadSettings(): PlaybackSettings {
  const defaults = defaultSettings();
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return defaults;
    const stored = JSON.parse(raw) as Partial<PlaybackSettings> | null;
    if (!stored || typeof stored !== "object") return defaults;

    const gains =
      Array.isArray(stored.eq?.gains) && stored.eq.gains.length === EQ_BANDS.length
        ? stored.eq.gains.map((gain) => clampNumber(gain, -EQ_RANGE_DB, EQ_RANGE_DB, 0))
        : defaults.eq.gains;

    return {
      crossfadeSec: clampNumber(stored.crossfadeSec, 0, MAX_CROSSFADE_SEC, 0),
      gapless: typeof stored.gapless === "boolean" ? stored.gapless : true,
      eq: {
        enabled: stored.eq?.enabled === true,
        preset: typeof stored.eq?.preset === "string" ? stored.eq.preset : "Custom",
        gains,
      },
      rates: {
        track: clampNumber(stored.rates?.track, MIN_RATE, MAX_RATE, 1),
        episode: clampNumber(stored.rates?.episode, MIN_RATE, MAX_RATE, 1),
      },
    };
  } catch {
    return defaults;
  }
}

export function saveSettings(settings: PlaybackSettings): void {
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(settings));
  } catch {
    /* storage can be unavailable; settings then last for this session only */
  }
}
