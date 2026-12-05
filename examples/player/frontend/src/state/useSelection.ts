import { useCallback, useEffect, useMemo, useRef, useState } from "react";

export interface Selection {
  readonly count: number;
  /** True while at least one item is selected ("selection mode"). */
  readonly active: boolean;
  readonly allSelected: boolean;
  has(id: string): boolean;
  /** Toggle one item; with `extendRange`, select everything between the last toggled item and this one. */
  toggle(id: string, extendRange?: boolean): void;
  setAll(): void;
  clear(): void;
  /** Selected ids, in list order. */
  selected(): string[];
}

/**
 * Multi-select state for one list. `order` is the ids in display order; it
 * gives Shift-click its range and "select all" its scope. Memoise it in the
 * caller so it changes only when the list does.
 *
 * While anything is selected: Escape clears, and Ctrl/Cmd+A selects everything.
 */
export function useSelection(order: readonly string[]): Selection {
  const [ids, setIds] = useState<ReadonlySet<string>>(() => new Set());
  const anchor = useRef<string | null>(null);
  const orderRef = useRef(order);

  useEffect(() => {
    orderRef.current = order;
    // Forget items that left the list (deleted, or filtered out).
    setIds((previous) => {
      if (previous.size === 0) return previous;
      const present = new Set(order);
      const next = new Set<string>();
      for (const id of previous) if (present.has(id)) next.add(id);
      return next.size === previous.size ? previous : next;
    });
  }, [order]);

  const toggle = useCallback((id: string, extendRange = false) => {
    setIds((previous) => {
      const next = new Set(previous);
      const list = orderRef.current;
      if (extendRange && anchor.current !== null) {
        const from = list.indexOf(anchor.current);
        const to = list.indexOf(id);
        if (from >= 0 && to >= 0) {
          const [low, high] = from < to ? [from, to] : [to, from];
          for (let i = low; i <= high; i++) next.add(list[i]);
          return next;
        }
      }
      if (next.has(id)) next.delete(id);
      else next.add(id);
      anchor.current = id;
      return next;
    });
  }, []);

  const setAll = useCallback(() => setIds(new Set(orderRef.current)), []);
  const clear = useCallback(() => {
    anchor.current = null;
    setIds(new Set());
  }, []);

  const active = ids.size > 0;
  useEffect(() => {
    if (!active) return;
    const onKey = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null;
      if (target && (target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName))) {
        if (!(target instanceof HTMLInputElement && target.type === "checkbox")) return;
      }
      if (document.querySelector(".modal")) return;
      if (event.key === "Escape") {
        clear();
      } else if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "a") {
        event.preventDefault();
        setAll();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [active, clear, setAll]);

  return useMemo<Selection>(
    () => ({
      count: ids.size,
      active,
      allSelected: order.length > 0 && ids.size === order.length,
      has: (id) => ids.has(id),
      toggle,
      setAll,
      clear,
      selected: () => order.filter((id) => ids.has(id)),
    }),
    [ids, active, order, toggle, setAll, clear],
  );
}
