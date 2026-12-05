/** Centre frequencies of the ten equalizer bands, in hertz. */
export const EQ_BANDS = [32, 64, 125, 250, 500, 1000, 2000, 4000, 8000, 16000] as const;

/** Each band can be cut or boosted by up to this many decibels. */
export const EQ_RANGE_DB = 12;

export interface EqState {
  enabled: boolean;
  /** A key of {@link EQ_PRESETS}, or "Custom" once a band has been moved by hand. */
  preset: string;
  /** Gain per band in decibels, one entry for each of {@link EQ_BANDS}. */
  gains: number[];
}

export const EQ_PRESETS: Readonly<Record<string, readonly number[]>> = {
  Flat: [0, 0, 0, 0, 0, 0, 0, 0, 0, 0],
  "Bass boost": [6, 5, 4, 2, 0, 0, 0, 0, 0, 0],
  "Treble boost": [0, 0, 0, 0, 0, 1, 2, 4, 5, 6],
  Vocal: [-2, -1, 0, 2, 4, 4, 3, 1, 0, -1],
  Rock: [4, 3, 2, 0, -1, -1, 1, 3, 4, 4],
  Acoustic: [3, 3, 2, 1, 1, 1, 2, 3, 2, 1],
  Electronic: [4, 3, 1, 0, -2, 2, 1, 2, 4, 4],
  Loudness: [5, 3, 0, 0, -1, 0, 0, -1, 3, 5],
};

export function flatEq(): EqState {
  return { enabled: false, preset: "Flat", gains: [...EQ_PRESETS.Flat] };
}

/** "32", "500", "1k", "16k". */
export function bandLabel(hertz: number): string {
  return hertz >= 1000 ? `${hertz / 1000}k` : String(hertz);
}

/** True when the equalizer would change the sound. */
export function eqIsActive(eq: EqState): boolean {
  return eq.enabled && eq.gains.some((gain) => gain !== 0);
}
