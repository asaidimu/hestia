import { useEffect } from "react";
import type { Player } from "../state/player";

interface ShortcutHandlers {
  engine: Player;
  onSearch: () => void;
  onToggleQueue: () => void;
  onToggleNowPlaying: () => void;
  onHelp: () => void;
}

const SEEK_STEP_SEC = 5;
const VOLUME_STEP = 0.05;

export const SHORTCUTS: ReadonlyArray<{ keys: string; action: string }> = [
  { keys: "Space", action: "Play or pause" },
  { keys: "← →", action: "Seek back or forward 5 seconds" },
  { keys: "Shift + ← →", action: "Previous or next" },
  { keys: "↑ ↓", action: "Volume up or down" },
  { keys: "M", action: "Mute" },
  { keys: "/", action: "Search" },
  { keys: "Q", action: "Show or hide the queue" },
  { keys: "F", action: "Open or close Now playing" },
  { keys: "?", action: "Show these shortcuts" },
];

/** Global keyboard shortcuts. Ignored while typing, or while a dialog is open. */
export function useShortcuts({
  engine,
  onSearch,
  onToggleQueue,
  onToggleNowPlaying,
  onHelp,
}: ShortcutHandlers): void {
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.metaKey || event.ctrlKey || event.altKey) return;
      const target = event.target as HTMLElement | null;
      const typing =
        target !== null &&
        (target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName));
      if (typing) return;
      if (document.querySelector(".modal")) return;

      const state = engine.getState();
      switch (event.key) {
        case " ":
          // A focused button or link treats space as a click; leave that alone.
          if (target?.closest("button, a, [role='menuitem'], summary")) return;
          event.preventDefault();
          engine.togglePlay();
          return;
        case "ArrowLeft":
          event.preventDefault();
          if (event.shiftKey) engine.previous();
          else engine.skipBy(-SEEK_STEP_SEC);
          return;
        case "ArrowRight":
          event.preventDefault();
          if (event.shiftKey) engine.next();
          else engine.skipBy(SEEK_STEP_SEC);
          return;
        case "ArrowUp":
          event.preventDefault();
          engine.setVolume(state.volume + VOLUME_STEP);
          return;
        case "ArrowDown":
          event.preventDefault();
          engine.setVolume(state.volume - VOLUME_STEP);
          return;
        case "m":
        case "M":
          engine.toggleMute();
          return;
        case "/":
          event.preventDefault();
          onSearch();
          return;
        case "q":
        case "Q":
          onToggleQueue();
          return;
        case "f":
        case "F":
          onToggleNowPlaying();
          return;
        case "?":
          onHelp();
          return;
        default:
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [engine, onSearch, onToggleQueue, onToggleNowPlaying, onHelp]);
}
