import type { ReactNode } from "react";

export function Loading({ label = "Loading…" }: { label?: string }) {
  return (
    <div className="state" role="status">
      <span className="spinner" aria-hidden="true" />
      {label}
    </div>
  );
}

/** Placeholder shapes shown while the catalogue loads, so the page does not jump when it arrives. */
export function PageSkeleton() {
  return (
    <div className="page" role="status" aria-label="Loading">
      <div className="skel skel-title" />
      <div className="shelf-grid" aria-hidden="true">
        {Array.from({ length: 8 }, (_, index) => (
          <div key={index} className="card-skel">
            <div className="skel skel-cover" />
            <div className="skel skel-line" />
            <div className="skel skel-line skel-short" />
          </div>
        ))}
      </div>
    </div>
  );
}

interface EmptyStateProps {
  title: string;
  children?: ReactNode;
  icon?: ReactNode;
}

export function EmptyState({ title, children, icon }: EmptyStateProps) {
  return (
    <div className="state state-empty">
      {icon && <div className="state-icon">{icon}</div>}
      <h2>{title}</h2>
      {children && <div className="state-body">{children}</div>}
    </div>
  );
}
