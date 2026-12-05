import {
  createContext,
  useContext,
  useEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import { createAudioSourceResolver } from "../services/audio-source";
import { createProgressSaver } from "../services/playback";
import { createPlayRecorder } from "../services/stats";
import { useBackend } from "./backend";
import { useCatalog } from "./catalog";
import { Player, type PlayerState, type PlayerTime } from "./player";

/** A resume point is not worth saving until the listener is this far in. */
const MIN_SAVE_POSITION_SEC = 5;

const PlayerContext = createContext<Player | null>(null);

export function PlayerProvider({ children }: { children: ReactNode }) {
  const backend = useBackend();
  const { upsertProgress, upsertStat, features } = useCatalog();
  const [player, setPlayer] = useState<Player | null>(null);

  // The engine is built in an effect, not during render, so React's
  // development double-mount disposes one instance and builds a fresh one.
  const upsertRef = useRef(upsertProgress);
  const upsertStatRef = useRef(upsertStat);
  const statsEnabledRef = useRef(features.stats);
  useEffect(() => {
    upsertRef.current = upsertProgress;
    upsertStatRef.current = upsertStat;
    statsEnabledRef.current = features.stats;
  }, [upsertProgress, upsertStat, features.stats]);

  useEffect(() => {
    const resolver = createAudioSourceResolver(backend.api, backend.audioMode);
    const saveProgress = createProgressSaver(backend, (saved) => upsertRef.current(saved));
    const recordPlay = createPlayRecorder(backend, (saved) => upsertStatRef.current(saved));

    // Web Audio silences audio from another origin that sends no CORS headers,
    // so effects are only switched on when the audio is the app's own. Desktop
    // streaming endpoints are cross-origin (loopback HTTP) but send explicit
    // CORS headers, so createMediaElementSource can still read them.
    const sameOrigin =
      new URL(backend.api.blobs.blob("audio", "probe"), window.location.href).origin ===
      window.location.origin;
    const streamsWithCors = typeof backend.api.client.streamUrl === "function";

    const instance = new Player({
      effects: backend.audioMode === "download" || sameOrigin || streamsWithCors,
      recordPlay: (item) => {
        if (statsEnabledRef.current) void recordPlay(item.kind, item.mediaId);
      },
      resolveAudio: (ref) => resolver.resolve(ref),
      resolveImage: (ref) => backend.api.blobs.blob(ref.namespace, ref.key),
      saveProgress: (item, positionSec, durationSec, completed) => {
        // Resume points only matter for long-form audio.
        if (item.kind !== "episode") return;
        if (!completed && positionSec < MIN_SAVE_POSITION_SEC) return;
        void saveProgress(item.kind, item.mediaId, positionSec, durationSec, completed);
      },
    });
    // A handle for the browser console while developing; absent from production builds.
    if (import.meta.env.DEV) (window as unknown as { __hestiaPlayer?: Player }).__hestiaPlayer = instance;
    setPlayer(instance);
    return () => {
      instance.dispose();
      resolver.dispose();
    };
  }, [backend]);

  if (!player) return null;
  return <PlayerContext.Provider value={player}>{children}</PlayerContext.Provider>;
}

export function usePlayerEngine(): Player {
  const player = useContext(PlayerContext);
  if (!player) throw new Error("usePlayerEngine must be used inside PlayerProvider");
  return player;
}

export function usePlayerState(): PlayerState {
  const player = usePlayerEngine();
  return useSyncExternalStore(player.subscribeState, player.getState);
}

/**
 * Subscribe to a slice of the player state. `select` must return a primitive
 * (or an otherwise stable value), so a component re-renders only when its own
 * slice changes rather than on every transport or queue update.
 */
export function usePlayerSelector<T>(select: (state: PlayerState) => T): T {
  const player = usePlayerEngine();
  return useSyncExternalStore(player.subscribeState, () => select(player.getState()));
}

/** The playback clock. Subscribe only where the position is drawn. */
export function usePlayerTime(): PlayerTime {
  const player = usePlayerEngine();
  return useSyncExternalStore(player.subscribeTime, player.getTime);
}
