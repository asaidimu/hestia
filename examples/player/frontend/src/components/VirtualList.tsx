import { useContext, useEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { ScrollContext } from "../state/scroll";

interface VirtualListProps<T> {
  items: readonly T[];
  /** Every row must be exactly this tall, in pixels. */
  rowHeight: number;
  /** Extra rows rendered above and below the visible window. */
  overscan?: number;
  keyOf: (item: T, index: number) => string;
  renderRow: (item: T, index: number) => ReactNode;
}

/**
 * Renders only the rows near the viewport, so a library of thousands of songs
 * costs the same as one of fifty. It scrolls with the page rather than in a box
 * of its own, which keeps the sticky header and the top bar behaving normally.
 */
export function VirtualList<T>({ items, rowHeight, overscan = 6, keyOf, renderRow }: VirtualListProps<T>) {
  const scrollRef = useContext(ScrollContext);
  const host = useRef<HTMLDivElement>(null);
  const [range, setRange] = useState({ start: 0, end: Math.min(items.length, 30) });
  const count = items.length;

  // A normal effect, not a layout effect: when the page and the scroll container mount in the
  // same commit, the container's ref is only attached after children's layout effects have run.
  useEffect(() => {
    const scroller = scrollRef?.current;
    const element = host.current;
    // Without a scroll container, keep the bounded initial window rather than rendering every row.
    if (!scroller || !element) return;

    const update = () => {
      // Distance from the top of the visible area to the top of the list (negative once scrolled past it).
      const top = element.getBoundingClientRect().top - scroller.getBoundingClientRect().top;
      const viewport = scroller.clientHeight;
      const start = Math.max(0, Math.floor(-top / rowHeight) - overscan);
      const end = Math.min(count, Math.ceil((viewport - top) / rowHeight) + overscan);
      setRange((previous) => (previous.start === start && previous.end === end ? previous : { start, end }));
    };

    update();
    scroller.addEventListener("scroll", update, { passive: true });
    const observer = new ResizeObserver(update);
    observer.observe(scroller);
    return () => {
      scroller.removeEventListener("scroll", update);
      observer.disconnect();
    };
  }, [scrollRef, count, rowHeight, overscan]);

  const end = Math.min(range.end, count);
  const start = Math.min(range.start, end);

  return (
    <div
      ref={host}
      className="vlist"
      style={{ height: count * rowHeight, "--row-h": `${rowHeight}px` } as CSSProperties}
    >
      <div className="vlist-window" style={{ transform: `translateY(${start * rowHeight}px)` }}>
        {items.slice(start, end).map((item, offset) => (
          <div key={keyOf(item, start + offset)} className="vlist-row">
            {renderRow(item, start + offset)}
          </div>
        ))}
      </div>
    </div>
  );
}
