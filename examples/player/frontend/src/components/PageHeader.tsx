import type { CSSProperties, ReactNode } from "react";
import type { BlobRef } from "../domain/types";
import { useCoverColor } from "../state/useCoverColor";
import { Cover, type CoverKind } from "./Cover";

interface PageHeaderProps {
  /** What this page is, e.g. "Album" or "Podcast". */
  kind: string;
  title: string;
  seed: string;
  blob?: BlobRef;
  coverKind?: CoverKind;
  round?: boolean;
  children?: ReactNode;
}

export function PageHeader({ kind, title, seed, blob, coverKind, round, children }: PageHeaderProps) {
  const tint = useCoverColor(blob, seed);
  return (
    <header className="page-head" style={{ "--tint": tint } as CSSProperties}>
      <Cover blob={blob} seed={seed} kind={coverKind} round={round} className="cover-xl" />
      <div className="page-head-text">
        <p className="page-kind">{kind}</p>
        <h1 className="page-title">{title}</h1>
        {children && <div className="page-meta">{children}</div>}
      </div>
    </header>
  );
}
