import { Pause, Play } from "lucide-react";

interface PlayButtonProps {
  playing: boolean;
  /** The item is chosen and about to play; shows a ring around the button. */
  loading?: boolean;
  onClick: () => void;
  label: string;
  size?: "md" | "lg";
  disabled?: boolean;
}

export function PlayButton({ playing, loading, onClick, label, size = "md", disabled }: PlayButtonProps) {
  const classes = ["play-btn", size === "lg" ? "play-btn-lg" : "", loading ? "is-loading" : ""]
    .filter(Boolean)
    .join(" ");
  return (
    <button className={classes} onClick={onClick} aria-label={label} aria-busy={loading} disabled={disabled}>
      {playing || loading ? <Pause fill="currentColor" /> : <Play fill="currentColor" />}
    </button>
  );
}
