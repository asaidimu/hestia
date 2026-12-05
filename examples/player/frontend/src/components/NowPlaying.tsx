import { useEffect } from "react";
import { Link } from "react-router";
import { ChevronDown } from "lucide-react";
import { useCatalog } from "../state/catalog";
import { usePlayerSelector } from "../state/PlayerProvider";
import { useCoverSeed } from "../state/useCoverColor";
import { Cover } from "./Cover";
import { LikeButton, PlaybackOptionsButton, SpeedPill } from "./PlaybackControls";
import { QueueList } from "./QueueList";
import { SeekBar } from "./SeekBar";
import { Transport } from "./Transport";
import { VolumeControl } from "./VolumeControl";

interface NowPlayingProps {
  open: boolean;
  onClose: () => void;
}

/** Full-screen player: large artwork, big controls, and the queue. */
export function NowPlaying({ open, onClose }: NowPlayingProps) {
  const catalog = useCatalog();
  const item = usePlayerSelector((s) => s.queue[s.index] ?? null);
  const error = usePlayerSelector((s) => s.error);
  const seed = useCoverSeed(item);

  useEffect(() => {
    if (!open) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  // Nothing left to show (the queue was cleared): close the view.
  useEffect(() => {
    if (open && !item) onClose();
  }, [open, item, onClose]);

  if (!open || !item) return null;

  const isEpisode = item.kind === "episode";
  const href = isEpisode
    ? `/show/${catalog.episodeById.get(item.mediaId)?.showId ?? ""}`
    : `/album/${catalog.trackById.get(item.mediaId)?.albumId ?? ""}`;
  const artistId = isEpisode ? null : catalog.trackById.get(item.mediaId)?.artistId;

  return (
    <div className="np-overlay" role="dialog" aria-modal="true" aria-label="Now playing">
      <button className="icon-btn np-close" onClick={onClose} aria-label="Close now playing" autoFocus>
        <ChevronDown size={28} />
      </button>

      <div className="np-stage">
        <div className="np-art">
          <Cover
            blob={item.cover}
            seed={seed}
            kind={isEpisode ? "podcast" : "music"}
            className="cover-hero"
          />
        </div>

        <div className="np-controls">
          <div className="np-meta">
            <Link to={href} className="np-heading" onClick={onClose}>
              {item.title}
            </Link>
            <p className={error ? "np-byline np-error" : "np-byline"}>
              {error ??
                (artistId ? (
                  <Link to={`/artist/${artistId}`} onClick={onClose}>
                    {item.subtitle}
                  </Link>
                ) : (
                  item.subtitle
                ))}
            </p>
          </div>
          <SeekBar disabled={false} large />
          <Transport size="lg" />
          <div className="np-extras">
            {isEpisode && <SpeedPill />}
            <LikeButton />
            <PlaybackOptionsButton />
            <div className="np-volume">
              <VolumeControl />
            </div>
          </div>
        </div>

        <section className="np-queue" aria-label="Queue">
          <QueueList />
        </section>
      </div>
    </div>
  );
}
