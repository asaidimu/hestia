import type { ReactNode } from "react";
import { Link } from "react-router";
import { Play } from "lucide-react";
import type { BlobRef } from "../domain/types";
import { Cover, type CoverKind } from "./Cover";

interface MediaCardProps {
  to: string;
  title: string;
  subtitle?: string;
  seed: string;
  blob?: BlobRef;
  kind?: CoverKind;
  round?: boolean;
  onPlay?: () => void;
  /** 0 to 1; draws a thin progress line over the artwork. */
  progress?: number;
}

export function MediaCard({
  to,
  title,
  subtitle,
  seed,
  blob,
  kind,
  round,
  onPlay,
  progress,
}: MediaCardProps) {
  return (
    <div className="card">
      <Link to={to} className="card-link">
        <div className="card-art">
          <Cover blob={blob} seed={seed} kind={kind} round={round} />
          {progress !== undefined && (
            <div className="card-progress" aria-hidden="true">
              <span style={{ width: `${Math.min(1, Math.max(0, progress)) * 100}%` }} />
            </div>
          )}
        </div>
        <div className="card-title">{title}</div>
        {subtitle && <div className="card-sub">{subtitle}</div>}
      </Link>
      {onPlay && (
        <button className="card-play" onClick={onPlay} aria-label={`Play ${title}`}>
          <Play fill="currentColor" size={22} />
        </button>
      )}
    </div>
  );
}

interface ShelfProps {
  title: string;
  children: ReactNode;
}

export function Shelf({ title, children }: ShelfProps) {
  return (
    <section className="shelf">
      <h2 className="shelf-title">{title}</h2>
      <div className="shelf-grid">{children}</div>
    </section>
  );
}
