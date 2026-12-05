import { useEffect } from "react";
import { usePlayerSelector } from "../state/PlayerProvider";

const APP_TITLE = "Hestia";

/**
 * Non-visual player output: the browser tab title, and a polite live region
 * that announces track changes to screen readers.
 */
export function PlayerEffects() {
  const title = usePlayerSelector((s) => s.queue[s.index]?.title ?? "");
  const subtitle = usePlayerSelector((s) => s.queue[s.index]?.subtitle ?? "");
  const playing = usePlayerSelector((s) => s.status === "playing");

  useEffect(() => {
    document.title = title ? `${playing ? "▶ " : ""}${title} · ${subtitle}` : APP_TITLE;
    return () => {
      document.title = APP_TITLE;
    };
  }, [title, subtitle, playing]);

  return (
    <div className="sr-only" role="status" aria-live="polite">
      {title ? `Now playing ${title} by ${subtitle}` : ""}
    </div>
  );
}
