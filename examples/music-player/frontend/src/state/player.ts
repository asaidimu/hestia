import type { BlobRef, MediaKind } from "../domain/types";
import { EQ_BANDS, EQ_RANGE_DB, eqIsActive, type EqState } from "./eq";
import {
  MAX_CROSSFADE_SEC,
  MAX_RATE,
  MIN_RATE,
  loadSettings,
  saveSettings,
  type PlaybackSettings,
} from "./settings";

/** One playable entry in the queue, already resolved to display-ready text. */
export interface QueueItem {
  /** Unique per media item, e.g. `track:abc`. */
  key: string;
  kind: MediaKind;
  mediaId: string;
  title: string;
  /** Artist for tracks, show title for episodes. */
  subtitle: string;
  cover?: BlobRef;
  audio: BlobRef;
  durationSec: number;
}

export type PlayerStatus = "idle" | "loading" | "playing" | "paused" | "error";
export type RepeatMode = "off" | "all" | "one";

export type SleepState =
  | { mode: "off" }
  /** Playback fades out and stops at `endsAt` (milliseconds since the epoch). */
  | { mode: "time"; endsAt: number }
  /** Playback stops when the current item finishes. */
  | { mode: "track" };

/** Slow-changing state. Re-renders on queue and transport changes only. */
export interface PlayerState {
  queue: readonly QueueItem[];
  /** Index of the current item in `queue`, or -1 when nothing is loaded. */
  index: number;
  status: PlayerStatus;
  volume: number;
  muted: boolean;
  shuffle: boolean;
  repeat: RepeatMode;
  error: string | null;
  /**
   * True when playback is on, or will start as soon as the current file has
   * loaded. Drives the play/pause button so it never says "Play" while sound
   * is about to start.
   */
  willPlay: boolean;
  /** Playback speed of the current kind of media. */
  rate: number;
  sleep: SleepState;
  /** Seconds of overlap between tracks (0 = off). Always 0 when effects are unavailable. */
  crossfadeSec: number;
  gapless: boolean;
  eq: EqState;
  /**
   * Whether the Web Audio graph is running. It is only built for audio served
   * from the app's own origin: for anything else the browser would silence it.
   */
  effects: boolean;
}

/** Fast-changing playback clock, kept apart so only the seek bar re-renders. */
export interface PlayerTime {
  positionSec: number;
  durationSec: number;
  /** End of the buffered range that contains the playhead, in seconds. */
  bufferedSec: number;
}

export interface PlayerDeps {
  resolveAudio(ref: BlobRef): Promise<string>;
  resolveImage(ref: BlobRef): string;
  /** Persist a resume point. Called on pause, item change, and every 15 s. */
  saveProgress(
    item: QueueItem,
    positionSec: number,
    durationSec: number,
    completed: boolean,
  ): void;
  /** Count a play: called once per listen, after enough of the item has actually been heard. */
  recordPlay(item: QueueItem): void;
  /** True when audio comes from the app's own origin, so Web Audio effects are safe to use. */
  effects: boolean;
}

/** One audio element plus its place in the Web Audio graph. The player alternates between two. */
interface Deck {
  el: HTMLAudioElement;
  gain: GainNode | null;
  /** Queue-item key of the file loaded here, if any. */
  key: string | null;
  /** The loaded file can start playing without waiting. */
  ready: boolean;
  /** Set when we pause the element ourselves, so its `pause` event is not taken for the listener pausing. */
  ignorePause: boolean;
}

interface Graph {
  ctx: AudioContext;
  master: GainNode;
  filters: BiquadFilterNode[];
  limiter: DynamicsCompressorNode;
  analyser: AnalyserNode;
  scratch: Float32Array<ArrayBuffer>;
}

type Handoff = "cut" | "handoff" | "crossfade";

const SAVE_INTERVAL_MS = 15_000;
const RESTART_THRESHOLD_SEC = 3;
const COMPLETE_WITHIN_SEC = 15;
const SKIP_SEC = 15;
const VOLUME_STORAGE_KEY = "hestia.volume";
/** A play counts after this much of an item has really been heard, or half of it if shorter. */
const COUNT_AFTER_SEC = 30;
/** Start the next file this many seconds before the end, so there is no audible gap. */
const HANDOFF_LEAD_SEC = 0.06;
const MONITOR_INTERVAL_MS = 25;
const STANDBY_DELAY_MS = 1000;
const SLEEP_FADE_MS = 4000;
const FADE_STEPS = 64;
const FADE_OUT = Float32Array.from({ length: FADE_STEPS }, (_, i) =>
  Math.cos((i / (FADE_STEPS - 1)) * (Math.PI / 2)),
);
const FADE_IN = Float32Array.from({ length: FADE_STEPS }, (_, i) =>
  Math.sin((i / (FADE_STEPS - 1)) * (Math.PI / 2)),
);

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value));
}

function readStoredVolume(): number {
  try {
    const raw = window.localStorage.getItem(VOLUME_STORAGE_KEY);
    const parsed = raw === null ? NaN : Number(raw);
    return Number.isFinite(parsed) ? clamp(parsed, 0, 1) : 1;
  } catch {
    return 1;
  }
}

function describeMediaError(error: MediaError | null): string {
  switch (error?.code) {
    case MediaError.MEDIA_ERR_ABORTED:
      return "Playback was interrupted.";
    case MediaError.MEDIA_ERR_NETWORK:
      return "The network dropped while loading this audio.";
    case MediaError.MEDIA_ERR_DECODE:
      return "This audio file could not be decoded.";
    default:
      return "This audio is unavailable or in an unsupported format.";
  }
}

function makeDeck(): Deck {
  const el = new Audio();
  el.preload = "auto";
  el.preservesPitch = true;
  return { el, gain: null, key: null, ready: false, ignorePause: false };
}

/**
 * Web Audio only reads media that is same-origin or explicitly CORS-enabled.
 * Desktop media URLs are cross-origin loopback HTTP, so they need the
 * `crossorigin` attribute before `src` is set or `createMediaElementSource`
 * outputs silence. The attribute is only set when effects are active; a plain
 * cross-origin stream without CORS headers can still play when effects are off.
 */
function isCrossOrigin(url: string): boolean {
  try {
    return new URL(url, window.location.href).origin !== window.location.origin;
  } catch {
    return false;
  }
}

/**
 * The playback engine. It has no React dependency; components subscribe
 * through `useSyncExternalStore` (see PlayerProvider).
 *
 * Two `<audio>` decks alternate: while one plays, the other preloads the next
 * item, so skipping is instant and the switch at the end of a track is
 * seamless. With the Web Audio graph (same-origin audio only) the decks also
 * crossfade, and everything passes through a 10-band equalizer.
 */
export class Player {
  private readonly deps: PlayerDeps;
  private readonly decks: [Deck, Deck];
  private cur: 0 | 1 = 0;
  private readonly graph: Graph | null;
  private settings: PlaybackSettings;
  private state: PlayerState;
  private time: PlayerTime = { positionSec: 0, durationSec: 0, bufferedSec: 0 };
  private readonly stateListeners = new Set<() => void>();
  private readonly timeListeners = new Set<() => void>();
  private readonly cleanups: Array<() => void> = [];
  private readonly history: number[] = [];
  private shuffleSeen = new Set<number>();
  private shufflePick: { from: number; to: number; reset: boolean } | null = null;
  private volumeLevel: number;
  private fadeFactor = 1;
  private pendingSeekSec: number | null = null;
  private autoplayPending = false;
  private loadToken = 0;
  private standbyFor: number | null = null;
  private standbyToken = 0;
  private standbyTimer: number | undefined;
  private fade: { from: Deck; timer: number } | null = null;
  private saveTimer: number | undefined;
  private monitorTimer: number | undefined;
  private sleepTimer: number | undefined;
  private sleepFade: number | undefined;
  private listened = 0;
  private lastPosition = 0;
  private playRecorded = false;

  constructor(deps: PlayerDeps) {
    this.deps = deps;
    this.settings = loadSettings();
    this.volumeLevel = readStoredVolume();
    this.decks = [makeDeck(), makeDeck()];
    this.graph = deps.effects ? this.buildGraph() : null;

    this.state = {
      queue: [],
      index: -1,
      status: "idle",
      volume: this.volumeLevel,
      muted: false,
      shuffle: false,
      repeat: "off",
      error: null,
      willPlay: false,
      rate: this.settings.rates.track,
      sleep: { mode: "off" },
      crossfadeSec: this.graph ? this.settings.crossfadeSec : 0,
      gapless: this.settings.gapless,
      eq: this.settings.eq,
      effects: this.graph !== null,
    };

    for (const deck of this.decks) this.attach(deck);
    window.addEventListener("pagehide", this.saveCurrent);
    this.cleanups.push(() => window.removeEventListener("pagehide", this.saveCurrent));
    this.bindMediaSession();
    this.applyVolumes(true);
    this.applyEq(true);
  }

  /* ------------------------------------------------------------------ *
   * Deck access
   * ------------------------------------------------------------------ */

  private get deck(): Deck {
    return this.decks[this.cur];
  }

  private get standby(): Deck {
    return this.decks[this.cur === 0 ? 1 : 0];
  }

  /** The element that is currently the audible one. */
  get audio(): HTMLAudioElement {
    return this.deck.el;
  }

  /* ------------------------------------------------------------------ *
   * Subscriptions (stable references for useSyncExternalStore)
   * ------------------------------------------------------------------ */

  readonly getState = (): PlayerState => this.state;
  readonly getTime = (): PlayerTime => this.time;

  readonly subscribeState = (listener: () => void): (() => void) => {
    this.stateListeners.add(listener);
    return () => {
      this.stateListeners.delete(listener);
    };
  };

  readonly subscribeTime = (listener: () => void): (() => void) => {
    this.timeListeners.add(listener);
    return () => {
      this.timeListeners.delete(listener);
    };
  };

  get currentItem(): QueueItem | null {
    return this.state.queue[this.state.index] ?? null;
  }

  /** Loudness of what is playing right now, 0 to 1 (RMS). 0 when effects are unavailable. */
  getOutputLevel(): number {
    const graph = this.graph;
    if (!graph) return 0;
    graph.analyser.getFloatTimeDomainData(graph.scratch);
    let sum = 0;
    for (const sample of graph.scratch) sum += sample * sample;
    return Math.sqrt(sum / graph.scratch.length);
  }

  /* ------------------------------------------------------------------ *
   * Transport
   * ------------------------------------------------------------------ */

  /** Replace the queue and start playing from `startIndex`. */
  playQueue(items: readonly QueueItem[], startIndex = 0, startPositionSec = 0): void {
    if (items.length === 0 || startIndex < 0 || startIndex >= items.length) return;
    this.touchContext();
    this.saveCurrent();
    this.history.length = 0;
    this.shuffleSeen = new Set();
    this.shufflePick = null;
    this.setState({ queue: [...items] });
    void this.loadIndex(startIndex, startPositionSec, true);
  }

  togglePlay(): void {
    const { status } = this.state;
    // While a track is loading, the button flips whether it will start once ready.
    if (status === "playing" || (status === "loading" && this.autoplayPending)) this.pause();
    else void this.resume();
  }

  pause(): void {
    this.setAutoplay(false);
    this.finishFade();
    this.deck.el.pause();
  }

  async resume(): Promise<void> {
    if (this.state.index < 0) return;
    this.touchContext();
    this.cancelSleepFade();
    if (this.state.status === "error") {
      void this.loadIndex(this.state.index, this.time.positionSec, true);
      return;
    }
    this.setAutoplay(true);
    // Nothing is attached yet while the next file resolves; loadIndex will
    // start it as soon as it has a source.
    if (!this.audio.getAttribute("src")) return;
    try {
      await this.audio.play();
    } catch (error) {
      this.reportPlayError(error);
    }
  }

  next(): void {
    this.touchContext();
    this.advance(false);
  }

  previous(): void {
    if (this.state.index < 0) return;
    this.touchContext();
    if (this.time.positionSec > RESTART_THRESHOLD_SEC) {
      this.seek(0);
      return;
    }
    const wasPlaying = this.state.status !== "paused";
    const fromHistory = this.history.pop();
    const target = fromHistory ?? (this.state.index > 0 ? this.state.index - 1 : null);
    if (target === null) {
      this.seek(0);
      return;
    }
    this.saveCurrent();
    void this.loadIndex(target, 0, wasPlaying);
  }

  seek(seconds: number): void {
    this.finishFade();
    const duration = this.time.durationSec;
    const target = Math.max(0, duration > 0 ? Math.min(seconds, duration) : seconds);
    this.audio.currentTime = target;
    this.lastPosition = target;
    this.setTime({ positionSec: target });
  }

  skipBy(deltaSec: number): void {
    this.seek(this.audio.currentTime + deltaSec);
  }

  setVolume(volume: number): void {
    this.volumeLevel = clamp(volume, 0, 1);
    const muted = this.volumeLevel > 0 ? false : this.state.muted;
    this.setState({ volume: this.volumeLevel, muted });
    this.applyVolumes();
    try {
      window.localStorage.setItem(VOLUME_STORAGE_KEY, String(this.volumeLevel));
    } catch {
      /* storage can be unavailable; the volume simply will not persist */
    }
  }

  toggleMute(): void {
    this.setState({ muted: !this.state.muted });
    this.applyVolumes();
  }

  toggleShuffle(): void {
    this.shuffleSeen = new Set(this.state.index >= 0 ? [this.state.index] : []);
    this.setState({ shuffle: !this.state.shuffle });
    this.invalidateNext();
  }

  cycleRepeat(): void {
    const order: RepeatMode[] = ["off", "all", "one"];
    const next = order[(order.indexOf(this.state.repeat) + 1) % order.length];
    this.setState({ repeat: next });
    this.invalidateNext();
  }

  /* ------------------------------------------------------------------ *
   * Playback extras: speed, sleep timer, crossfade, gapless, equalizer
   * ------------------------------------------------------------------ */

  /** Set the playback speed for the kind of media that is loaded (music or podcasts). */
  setRate(rate: number): void {
    const next = clamp(rate, MIN_RATE, MAX_RATE);
    const kind = this.currentItem?.kind ?? "track";
    this.settings = { ...this.settings, rates: { ...this.settings.rates, [kind]: next } };
    saveSettings(this.settings);
    for (const deck of this.decks) {
      deck.el.defaultPlaybackRate = next;
      deck.el.playbackRate = next;
    }
    this.setState({ rate: next });
    this.publishPosition();
  }

  /**
   * Stop playback after `minutes` (fading out over four seconds), or when the
   * current item ends (`"track"`), or cancel with `"off"`.
   */
  setSleep(option: "off" | "track" | number): void {
    window.clearTimeout(this.sleepTimer);
    this.sleepTimer = undefined;
    this.cancelSleepFade();
    if (option === "off" || option === "track") {
      this.setState({ sleep: { mode: option } });
      return;
    }
    const ms = Math.max(0, option) * 60_000;
    this.sleepTimer = window.setTimeout(this.onSleepElapsed, ms);
    this.setState({ sleep: { mode: "time", endsAt: Date.now() + ms } });
  }

  /** Overlap the end of one track with the start of the next. Needs the Web Audio graph. */
  setCrossfade(seconds: number): void {
    if (!this.graph) return;
    const next = Math.round(clamp(seconds, 0, MAX_CROSSFADE_SEC));
    this.settings = { ...this.settings, crossfadeSec: next };
    saveSettings(this.settings);
    this.setState({ crossfadeSec: next });
    this.invalidateNext();
  }

  setGapless(enabled: boolean): void {
    this.settings = { ...this.settings, gapless: enabled };
    saveSettings(this.settings);
    this.setState({ gapless: enabled });
    this.invalidateNext();
  }

  /** Change the equalizer. Moving a band by hand makes the preset "Custom". */
  setEq(patch: Partial<EqState>): void {
    const gains = patch.gains?.map((gain) => clamp(gain, -EQ_RANGE_DB, EQ_RANGE_DB));
    const eq: EqState = {
      ...this.settings.eq,
      ...patch,
      ...(gains ? { gains } : {}),
      preset: patch.preset ?? (gains ? "Custom" : this.settings.eq.preset),
    };
    this.settings = { ...this.settings, eq };
    saveSettings(this.settings);
    this.setState({ eq });
    this.applyEq();
  }

  /* ------------------------------------------------------------------ *
   * Queue editing
   * ------------------------------------------------------------------ */

  /** Add to the end of the queue, or start playing if nothing is queued. */
  enqueue(item: QueueItem): void {
    if (this.state.queue.length === 0) {
      this.playQueue([item]);
      return;
    }
    this.setState({ queue: [...this.state.queue, item] });
    this.invalidateNext();
  }

  /** Insert right after the current item, or start playing if nothing is queued. */
  playNext(item: QueueItem): void {
    if (this.state.queue.length === 0) {
      this.playQueue([item]);
      return;
    }
    const queue = [...this.state.queue];
    queue.splice(this.state.index + 1, 0, item);
    this.shuffleSeen = new Set([this.state.index]);
    this.setState({ queue });
    this.invalidateNext();
  }

  jumpTo(index: number): void {
    if (index < 0 || index >= this.state.queue.length || index === this.state.index) return;
    this.touchContext();
    this.saveCurrent();
    this.history.push(this.state.index);
    this.goTo(index, "cut");
  }

  removeAt(index: number): void {
    const { queue, index: current } = this.state;
    if (index < 0 || index >= queue.length) return;
    const nextQueue = queue.filter((_, position) => position !== index);
    this.history.length = 0;
    this.shuffleSeen = new Set();

    if (index !== current) {
      this.setState({ queue: nextQueue, index: index < current ? current - 1 : current });
      this.invalidateNext();
      return;
    }
    if (nextQueue.length === 0) {
      this.stop();
      return;
    }
    const wasPlaying = this.state.status === "playing" || this.state.status === "loading";
    this.saveCurrent();
    this.setState({ queue: nextQueue });
    void this.loadIndex(Math.min(index, nextQueue.length - 1), 0, wasPlaying);
  }

  /** Stop playback and empty the queue. */
  stop(): void {
    this.saveCurrent();
    this.loadToken++;
    this.setAutoplay(false);
    this.pendingSeekSec = null;
    this.history.length = 0;
    this.shuffleSeen = new Set();
    this.shufflePick = null;
    this.stopSaveTimer();
    this.stopMonitor();
    this.finishFade();
    this.clearStandby();
    this.detachDeck(this.deck);
    this.setSleep("off");
    this.setTime({ positionSec: 0, durationSec: 0, bufferedSec: 0 });
    this.setState({ queue: [], index: -1, status: "idle", error: null });
    if ("mediaSession" in navigator) {
      navigator.mediaSession.metadata = null;
      navigator.mediaSession.playbackState = "none";
    }
  }

  dispose(): void {
    this.saveCurrent();
    this.stopSaveTimer();
    this.stopMonitor();
    window.clearTimeout(this.standbyTimer);
    window.clearTimeout(this.sleepTimer);
    window.clearInterval(this.sleepFade);
    if (this.fade) window.clearTimeout(this.fade.timer);
    for (const cleanup of this.cleanups) cleanup();
    this.cleanups.length = 0;
    for (const deck of this.decks) {
      deck.el.pause();
      deck.el.removeAttribute("src");
      deck.el.load();
    }
    void this.graph?.ctx.close().catch(() => {});
    this.stateListeners.clear();
    this.timeListeners.clear();
  }

  /* ------------------------------------------------------------------ *
   * State plumbing
   * ------------------------------------------------------------------ */

  private setState(patch: Partial<PlayerState>): void {
    this.state = { ...this.state, ...patch };
    for (const listener of this.stateListeners) listener();
  }

  private setTime(patch: Partial<PlayerTime>): void {
    const next = { ...this.time, ...patch };
    if (
      next.positionSec === this.time.positionSec &&
      next.durationSec === this.time.durationSec &&
      next.bufferedSec === this.time.bufferedSec
    ) {
      return;
    }
    this.time = next;
    for (const listener of this.timeListeners) listener();
  }

  private setAutoplay(value: boolean): void {
    this.autoplayPending = value;
    if (this.state.willPlay !== value) this.setState({ willPlay: value });
  }

  /* ------------------------------------------------------------------ *
   * Web Audio graph: per-deck gain, 10-band EQ, limiter, master volume
   * ------------------------------------------------------------------ */

  private buildGraph(): Graph | null {
    try {
      const Context =
        window.AudioContext ??
        (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
      if (!Context) return null;
      const ctx = new Context({ latencyHint: "playback" });

      const filters = EQ_BANDS.map((hertz, index) => {
        const filter = ctx.createBiquadFilter();
        filter.type = index === 0 ? "lowshelf" : index === EQ_BANDS.length - 1 ? "highshelf" : "peaking";
        filter.frequency.value = hertz;
        filter.Q.value = 1;
        filter.gain.value = 0;
        return filter;
      });
      for (let i = 0; i < filters.length - 1; i++) filters[i].connect(filters[i + 1]);

      // Boosting bands can push peaks past full scale; the limiter only engages while the EQ is in use.
      const limiter = ctx.createDynamicsCompressor();
      limiter.threshold.value = 0;
      limiter.knee.value = 0;
      limiter.ratio.value = 20;
      limiter.attack.value = 0.003;
      limiter.release.value = 0.12;

      const master = ctx.createGain();
      const analyser = ctx.createAnalyser();
      analyser.fftSize = 1024;
      filters[filters.length - 1].connect(limiter);
      limiter.connect(master);
      master.connect(ctx.destination);
      master.connect(analyser);

      for (const deck of this.decks) {
        const source = ctx.createMediaElementSource(deck.el);
        const gain = ctx.createGain();
        source.connect(gain);
        gain.connect(filters[0]);
        deck.gain = gain;
      }
      return { ctx, master, filters, limiter, analyser, scratch: new Float32Array(analyser.fftSize) };
    } catch {
      for (const deck of this.decks) deck.gain = null;
      return null;
    }
  }

  /** Browsers start the audio context suspended (or interrupted) until the listener interacts with the page. */
  private touchContext(): void {
    const ctx = this.graph?.ctx;
    if (!ctx || ctx.state === "running" || ctx.state === "closed") return;
    void ctx.resume().catch(() => {});
  }

  private applyVolumes(immediate = false): void {
    const level = (this.state.muted ? 0 : this.volumeLevel) * this.fadeFactor;
    const graph = this.graph;
    if (graph) {
      if (immediate) graph.master.gain.value = level;
      else graph.master.gain.setTargetAtTime(level, graph.ctx.currentTime, 0.015);
      for (const deck of this.decks) {
        deck.el.volume = 1;
        deck.el.muted = false;
      }
    } else {
      for (const deck of this.decks) {
        deck.el.volume = clamp(level, 0, 1);
        deck.el.muted = false;
      }
    }
  }

  private applyEq(immediate = false): void {
    const graph = this.graph;
    if (!graph) return;
    const eq = this.settings.eq;
    const now = graph.ctx.currentTime;
    graph.filters.forEach((filter, index) => {
      const gain = eq.enabled ? (eq.gains[index] ?? 0) : 0;
      if (immediate) filter.gain.value = gain;
      else filter.gain.setTargetAtTime(gain, now, 0.02);
    });
    const threshold = eqIsActive(eq) ? -2 : 0;
    if (immediate) graph.limiter.threshold.value = threshold;
    else graph.limiter.threshold.setTargetAtTime(threshold, now, 0.02);
  }

  /* ------------------------------------------------------------------ *
   * Decks: loading, detaching, preloading the next item
   * ------------------------------------------------------------------ */

  private attach(deck: Deck): void {
    const on = <K extends keyof HTMLMediaElementEventMap>(type: K, handler: () => void) => {
      const wrapped = () => {
        if (deck === this.deck) handler();
      };
      deck.el.addEventListener(type, wrapped);
      this.cleanups.push(() => deck.el.removeEventListener(type, wrapped));
    };
    on("loadedmetadata", this.onLoadedMetadata);
    on("durationchange", this.syncDuration);
    on("timeupdate", this.onTimeUpdate);
    on("canplay", this.onCanPlay);
    on("progress", this.updateBuffered);
    on("playing", this.onPlaying);
    on("pause", this.onPause);
    on("ended", this.onEnded);
    on("error", this.onError);
    on("seeked", this.publishPosition);

    // The deck that is not playing only needs to say when it is ready, or has failed.
    const onStandby = (type: "canplay" | "error", handler: () => void) => {
      const wrapped = () => {
        if (deck !== this.deck) handler();
      };
      deck.el.addEventListener(type, wrapped);
      this.cleanups.push(() => deck.el.removeEventListener(type, wrapped));
    };
    onStandby("canplay", () => {
      deck.ready = true;
    });
    onStandby("error", () => {
      if (deck.el.getAttribute("src") && deck !== this.fade?.from) this.clearStandby();
    });
  }

  private configureDeck(deck: Deck, item: QueueItem): void {
    const rate = this.settings.rates[item.kind];
    deck.el.defaultPlaybackRate = rate;
    deck.el.playbackRate = rate;
    deck.el.preservesPitch = true;
  }

  /** Silence a deck and cancel its network request. */
  private detachDeck(deck: Deck): void {
    if (!deck.el.paused) deck.ignorePause = true;
    deck.el.pause();
    deck.el.removeAttribute("src");
    deck.el.load();
    deck.key = null;
    deck.ready = false;
    if (deck.gain) {
      deck.gain.gain.cancelScheduledValues(0);
      deck.gain.gain.value = 1;
    }
  }

  private rateFor(item: QueueItem): number {
    return this.settings.rates[item.kind];
  }

  /** Prepare a deck's CORS mode before assigning a new source. */
  private configureCrossOrigin(deck: Deck, url: string): void {
    deck.el.crossOrigin =
      this.graph !== null && isCrossOrigin(url) ? "anonymous" : null;
  }

  /** Load and (optionally) start the item at `index` on the current deck. Callers save progress first. */
  private async loadIndex(index: number, startAtSec: number, autoplay: boolean): Promise<void> {
    const item = this.state.queue[index];
    if (!item) return;

    const token = ++this.loadToken;
    this.finishFade();
    this.clearStandby();
    this.shuffleSeen.add(index);
    this.shufflePick = null;
    this.setAutoplay(autoplay);
    this.pendingSeekSec = startAtSec > 0 ? startAtSec : null;
    this.resetListening();
    // Stop the previous file now. Resolving the next one can take seconds
    // (a download, a range probe), and the old audio must not play on under
    // the new title in the meantime.
    const deck = this.deck;
    this.detachDeck(deck);
    this.stopMonitor();
    this.setState({ index, status: "loading", error: null, rate: this.rateFor(item) });
    this.setTime({ positionSec: startAtSec, durationSec: item.durationSec, bufferedSec: 0 });
    this.publishMetadata(item);

    try {
      const url = await this.deps.resolveAudio(item.audio);
      if (token !== this.loadToken) return;
      deck.key = item.key;
      this.configureDeck(deck, item);
      this.configureCrossOrigin(deck, url);
      deck.el.src = url;
      if (this.autoplayPending) await deck.el.play();
    } catch (error) {
      if (token !== this.loadToken) return;
      this.reportPlayError(error);
    }
  }

  /** The index that would play after the current one, without committing to it. */
  private peekNext(): number | null {
    const { queue, index, repeat, shuffle } = this.state;
    if (queue.length === 0 || repeat === "one") return null;

    if (shuffle && queue.length > 1) {
      if (this.shufflePick && this.shufflePick.from === index) return this.shufflePick.to;
      const seen = new Set(this.shuffleSeen).add(index);
      let candidates = queue.map((_, position) => position).filter((p) => !seen.has(p));
      let reset = false;
      if (candidates.length === 0) {
        if (repeat !== "all") return null;
        reset = true;
        candidates = queue.map((_, position) => position).filter((p) => p !== index);
      }
      const to = candidates[Math.floor(Math.random() * candidates.length)];
      this.shufflePick = { from: index, to, reset };
      return to;
    }

    if (index + 1 < queue.length) return index + 1;
    return repeat === "all" ? 0 : null;
  }

  /** Commit to the next index (the one `peekNext` reported). */
  private takeNext(): number | null {
    const to = this.peekNext();
    if (to === null) return null;
    const pick = this.shufflePick;
    this.shufflePick = null;
    if (this.state.shuffle && pick) {
      if (pick.reset) this.shuffleSeen = new Set([this.state.index]);
      else this.shuffleSeen.add(this.state.index);
    }
    return to;
  }

  private wantsStandby(): boolean {
    return this.settings.gapless || (this.graph !== null && this.settings.crossfadeSec > 0);
  }

  /** Something that decides what plays next changed: preload again. */
  private invalidateNext(): void {
    this.shufflePick = null;
    this.clearStandby();
    if (this.state.status === "playing" || this.state.status === "paused") this.scheduleStandby(400);
  }

  private scheduleStandby(delay = STANDBY_DELAY_MS): void {
    window.clearTimeout(this.standbyTimer);
    if (!this.wantsStandby()) return;
    this.standbyTimer = window.setTimeout(() => void this.prepareStandby(), delay);
  }

  private clearStandby(): void {
    this.standbyToken++;
    this.standbyFor = null;
    window.clearTimeout(this.standbyTimer);
    const standby = this.standby;
    // The standby deck is the one fading out during a crossfade; leave that one alone.
    if (standby !== this.fade?.from && (standby.key !== null || standby.el.getAttribute("src"))) {
      this.detachDeck(standby);
    }
  }

  /** Load the next item into the idle deck so it can start the instant it is needed. */
  private async prepareStandby(): Promise<void> {
    if (!this.wantsStandby() || this.state.status === "idle" || this.state.status === "error") return;
    if (this.fade) {
      this.scheduleStandby(600);
      return;
    }
    const nextIndex = this.peekNext();
    const item = nextIndex === null ? undefined : this.state.queue[nextIndex];
    if (nextIndex === null || !item || nextIndex === this.state.index) return;
    if (this.standbyFor === nextIndex && this.standby.key === item.key) return;

    const token = ++this.standbyToken;
    const deck = this.standby;
    this.standbyFor = null;
    this.detachDeck(deck);
    try {
      const url = await this.deps.resolveAudio(item.audio);
      if (token !== this.standbyToken) return;
      deck.key = item.key;
      deck.ready = false;
      this.configureDeck(deck, item);
      this.configureCrossOrigin(deck, url);
      deck.el.src = url;
      deck.el.load();
      this.standbyFor = nextIndex;
    } catch {
      /* preloading is best effort; the normal load path still works */
    }
  }

  /** Move to `index`, using the preloaded deck when it holds exactly that item. */
  private goTo(index: number, mode: "cut" | "handoff"): void {
    const item = this.state.queue[index];
    const standby = this.standby;
    if (item && this.standbyFor === index && standby.key === item.key && standby.ready) {
      this.promoteStandby(index, mode);
      return;
    }
    void this.loadIndex(index, 0, true);
  }

  /** Make the preloaded deck the playing one. */
  private promoteStandby(index: number, mode: Handoff): void {
    const item = this.state.queue[index];
    if (!item) return;
    const outgoing = this.deck;
    const incoming = this.standby;
    this.finishFade();
    this.loadToken++;
    this.cur = this.cur === 0 ? 1 : 0;
    this.shuffleSeen.add(index);
    this.shufflePick = null;
    this.pendingSeekSec = null;
    this.standbyFor = null;
    this.standbyToken++;
    window.clearTimeout(this.standbyTimer);
    this.resetListening();
    this.autoplayPending = true;
    this.setState({ index, status: "playing", error: null, willPlay: true, rate: this.rateFor(item) });
    this.setTime({ positionSec: 0, durationSec: item.durationSec, bufferedSec: 0 });
    this.publishMetadata(item);

    if (mode === "crossfade" && this.graph && outgoing.gain && incoming.gain) {
      this.startFade(outgoing, incoming, this.settings.crossfadeSec);
    } else if (mode === "cut") {
      this.detachDeck(outgoing);
    } else {
      // The old file is within milliseconds of its end; let it finish, then free it.
      window.setTimeout(() => {
        if (outgoing !== this.deck && outgoing !== this.fade?.from) this.detachDeck(outgoing);
      }, 400);
    }

    incoming.el.currentTime = 0;
    this.syncDuration();
    void incoming.el.play().catch((error: unknown) => this.reportPlayError(error));
    this.scheduleStandby();
  }

  private startFade(outgoing: Deck, incoming: Deck, seconds: number): void {
    const graph = this.graph;
    if (!graph || !outgoing.gain || !incoming.gain) return;
    const start = graph.ctx.currentTime + 0.001;
    outgoing.gain.gain.cancelScheduledValues(0);
    outgoing.gain.gain.value = 1;
    outgoing.gain.gain.setValueCurveAtTime(FADE_OUT, start, seconds);
    incoming.gain.gain.cancelScheduledValues(0);
    incoming.gain.gain.value = 0;
    incoming.gain.gain.setValueCurveAtTime(FADE_IN, start, seconds);
    this.fade = {
      from: outgoing,
      timer: window.setTimeout(() => this.finishFade(), seconds * 1000 + 100),
    };
  }

  /** Complete any crossfade at once: the old deck goes silent, the new one is at full level. */
  private finishFade(): void {
    if (!this.fade) return;
    window.clearTimeout(this.fade.timer);
    const { from } = this.fade;
    this.fade = null;
    this.detachDeck(from);
    const gain = this.deck.gain;
    if (gain) {
      gain.gain.cancelScheduledValues(0);
      gain.gain.value = 1;
    }
    this.scheduleStandby();
  }

  /** Move to the next item. `automatic` is true when the previous one finished. */
  private advance(automatic: boolean): void {
    const target = this.takeNext();
    if (target === null) {
      if (automatic) {
        this.audio.pause();
        this.audio.currentTime = 0;
        this.setTime({ positionSec: 0 });
        this.setState({ status: "paused", willPlay: false });
      }
      return;
    }
    if (!automatic) this.saveCurrent();
    this.history.push(this.state.index);
    this.goTo(target, automatic ? "handoff" : "cut");
  }

  /** Called from the monitor: start the next item a moment early, or crossfade into it. */
  private advanceEarly(mode: "handoff" | "crossfade"): void {
    const target = this.takeNext();
    if (target === null) return;
    this.saveCurrent();
    this.history.push(this.state.index);
    this.promoteStandby(target, mode);
  }

  private reportPlayError(error: unknown): void {
    if (error instanceof DOMException && error.name === "AbortError") return;
    if (error instanceof DOMException && error.name === "NotAllowedError") {
      // The browser blocked autoplay; wait for the listener to press play.
      this.setAutoplay(false);
      this.setState({ status: "paused", willPlay: false });
      return;
    }
    this.setState({
      status: "error",
      error: error instanceof Error ? error.message : "Playback failed.",
    });
  }

  /* ------------------------------------------------------------------ *
   * Progress saving, play counting, monitoring
   * ------------------------------------------------------------------ */

  private readonly saveCurrent = (): void => {
    const item = this.currentItem;
    if (!item || this.state.status === "idle") return;
    const position = this.audio.currentTime;
    const reported = this.audio.duration;
    const duration = Number.isFinite(reported) && reported > 0 ? reported : item.durationSec;
    if (!(duration > 0)) return;
    const completed = this.audio.ended || duration - position <= COMPLETE_WITHIN_SEC;
    this.deps.saveProgress(item, position, duration, completed);
  };

  private startSaveTimer(): void {
    this.stopSaveTimer();
    this.saveTimer = window.setInterval(this.saveCurrent, SAVE_INTERVAL_MS);
  }

  private stopSaveTimer(): void {
    if (this.saveTimer !== undefined) {
      window.clearInterval(this.saveTimer);
      this.saveTimer = undefined;
    }
  }

  private resetListening(): void {
    this.listened = 0;
    this.lastPosition = 0;
    this.playRecorded = false;
  }

  /** Add up the media actually heard (not skipped over) and count the play once enough has passed. */
  private trackListening(): void {
    const item = this.currentItem;
    if (!item || this.playRecorded) return;
    const position = this.audio.currentTime;
    const delta = position - this.lastPosition;
    this.lastPosition = position;
    if (this.state.status !== "playing" || delta <= 0 || delta > 1.5) return;
    this.listened += delta;
    const reported = this.audio.duration;
    const length = Number.isFinite(reported) && reported > 0 ? reported : item.durationSec;
    const threshold = length > 0 ? Math.min(COUNT_AFTER_SEC, length / 2) : COUNT_AFTER_SEC;
    if (this.listened >= threshold) {
      this.playRecorded = true;
      this.deps.recordPlay(item);
    }
  }

  private startMonitor(): void {
    if (this.monitorTimer !== undefined) return;
    this.monitorTimer = window.setInterval(this.tick, MONITOR_INTERVAL_MS);
  }

  private stopMonitor(): void {
    if (this.monitorTimer !== undefined) {
      window.clearInterval(this.monitorTimer);
      this.monitorTimer = undefined;
    }
  }

  /** Watches the playing deck so the next item can start (or fade in) at exactly the right moment. */
  private readonly tick = (): void => {
    const element = this.audio;
    const duration = element.duration;
    if (this.state.status !== "playing" || this.fade || !(duration > 0) || !Number.isFinite(duration)) return;
    if (this.state.sleep.mode === "track") return;

    const next = this.peekNext();
    if (next === null || this.standbyFor !== next || !this.standby.ready) return;

    const remaining = (duration - element.currentTime) / (element.playbackRate || 1);
    const crossfade = this.graph ? this.settings.crossfadeSec : 0;
    if (crossfade > 0 && duration > crossfade * 2 + 2 && remaining <= crossfade) {
      this.advanceEarly("crossfade");
    } else if (this.settings.gapless && remaining <= HANDOFF_LEAD_SEC) {
      this.advanceEarly("handoff");
    }
  };

  /* ------------------------------------------------------------------ *
   * Sleep timer
   * ------------------------------------------------------------------ */

  private readonly onSleepElapsed = (): void => {
    this.sleepTimer = undefined;
    this.setState({ sleep: { mode: "off" } });
    this.fadeOutAndPause();
  };

  private fadeOutAndPause(): void {
    if (this.state.status !== "playing") {
      this.pause();
      return;
    }
    window.clearInterval(this.sleepFade);
    const started = performance.now();
    this.sleepFade = window.setInterval(() => {
      const progress = Math.min(1, (performance.now() - started) / SLEEP_FADE_MS);
      this.fadeFactor = 1 - progress;
      this.applyVolumes();
      if (progress >= 1) {
        window.clearInterval(this.sleepFade);
        this.sleepFade = undefined;
        this.pause();
        this.fadeFactor = 1;
        this.applyVolumes();
      }
    }, 50);
  }

  private cancelSleepFade(): void {
    if (this.sleepFade === undefined) return;
    window.clearInterval(this.sleepFade);
    this.sleepFade = undefined;
    this.fadeFactor = 1;
    this.applyVolumes();
  }

  /* ------------------------------------------------------------------ *
   * Audio element events (only the playing deck's reach these)
   * ------------------------------------------------------------------ */

  private readonly onLoadedMetadata = (): void => {
    if (this.pendingSeekSec !== null) {
      this.audio.currentTime = this.pendingSeekSec;
      this.lastPosition = this.pendingSeekSec;
      this.pendingSeekSec = null;
    }
    this.syncDuration();
  };

  private readonly syncDuration = (): void => {
    const reported = this.audio.duration;
    const duration =
      Number.isFinite(reported) && reported > 0 ? reported : (this.currentItem?.durationSec ?? 0);
    this.setTime({ durationSec: duration });
    this.publishPosition();
  };

  private readonly onTimeUpdate = (): void => {
    this.setTime({ positionSec: this.audio.currentTime });
    this.trackListening();
  };

  private readonly onCanPlay = (): void => {
    this.deck.ready = true;
    if (this.state.status !== "loading" || !this.audio.paused) return;
    if (this.autoplayPending) {
      // The listener pressed play while this was still loading.
      void this.audio.play().catch((error: unknown) => this.reportPlayError(error));
    } else {
      this.setState({ status: "paused", willPlay: false });
    }
  };

  private readonly updateBuffered = (): void => {
    const { buffered, currentTime } = this.audio;
    let end = 0;
    for (let i = 0; i < buffered.length; i++) {
      if (buffered.start(i) <= currentTime + 0.5 && buffered.end(i) >= currentTime) {
        end = buffered.end(i);
        break;
      }
    }
    this.setTime({ bufferedSec: end });
  };

  private readonly onPlaying = (): void => {
    if (!this.audio.getAttribute("src")) return;
    this.autoplayPending = false;
    this.setState({ status: "playing", error: null, willPlay: true });
    this.startSaveTimer();
    this.startMonitor();
    this.touchContext();
    this.scheduleStandby();
    if ("mediaSession" in navigator) navigator.mediaSession.playbackState = "playing";
    this.publishPosition();
  };

  private readonly onPause = (): void => {
    const deck = this.deck;
    if (deck.ignorePause) {
      deck.ignorePause = false;
      return;
    }
    if (this.audio.ended) return;
    this.stopSaveTimer();
    this.stopMonitor();
    if (this.state.status === "playing" || (this.state.status === "loading" && !this.autoplayPending)) {
      this.setState({ status: "paused", willPlay: false });
      this.saveCurrent();
    }
    if ("mediaSession" in navigator) navigator.mediaSession.playbackState = "paused";
  };

  private readonly onEnded = (): void => {
    this.saveCurrent();
    if (this.state.sleep.mode === "track") {
      // Stop here, leaving the next item queued and ready.
      this.setState({ sleep: { mode: "off" } });
      const to = this.takeNext();
      if (to !== null) {
        this.history.push(this.state.index);
        void this.loadIndex(to, 0, false);
      } else {
        this.audio.currentTime = 0;
        this.setState({ status: "paused", willPlay: false });
      }
      return;
    }
    if (this.state.repeat === "one") {
      this.resetListening();
      this.audio.currentTime = 0;
      void this.audio.play().catch((error: unknown) => this.reportPlayError(error));
      return;
    }
    this.advance(true);
  };

  private readonly onError = (): void => {
    if (!this.audio.getAttribute("src")) return;
    this.setAutoplay(false);
    this.setState({ status: "error", error: describeMediaError(this.audio.error) });
  };

  /* ------------------------------------------------------------------ *
   * Media Session (lock screen, headphone and keyboard media keys)
   * ------------------------------------------------------------------ */

  private bindMediaSession(): void {
    if (!("mediaSession" in navigator)) return;
    const session = navigator.mediaSession;
    const handlers: Array<[MediaSessionAction, MediaSessionActionHandler]> = [
      ["play", () => void this.resume()],
      ["pause", () => this.pause()],
      ["previoustrack", () => this.previous()],
      ["nexttrack", () => this.next()],
      [
        "seekto",
        (details) => {
          if (typeof details.seekTime === "number") this.seek(details.seekTime);
        },
      ],
      ["seekbackward", (details) => this.skipBy(-(details.seekOffset ?? SKIP_SEC))],
      ["seekforward", (details) => this.skipBy(details.seekOffset ?? SKIP_SEC)],
    ];
    for (const [action, handler] of handlers) {
      try {
        session.setActionHandler(action, handler);
        this.cleanups.push(() => {
          try {
            session.setActionHandler(action, null);
          } catch {
            /* the browser may have dropped the handler already */
          }
        });
      } catch {
        /* this browser does not support the action */
      }
    }
  }

  private publishMetadata(item: QueueItem): void {
    if (!("mediaSession" in navigator)) return;
    navigator.mediaSession.metadata = new MediaMetadata({
      title: item.title,
      artist: item.subtitle,
      artwork: item.cover ? [{ src: this.deps.resolveImage(item.cover) }] : [],
    });
  }

  private readonly publishPosition = (): void => {
    if (!("mediaSession" in navigator)) return;
    const duration = this.time.durationSec;
    if (!(duration > 0) || !Number.isFinite(duration)) return;
    try {
      navigator.mediaSession.setPositionState({
        duration,
        position: Math.min(Math.max(this.audio.currentTime, 0), duration),
        playbackRate: this.audio.playbackRate || 1,
      });
    } catch {
      /* some browsers reject position state while metadata is still loading */
    }
  };
}
