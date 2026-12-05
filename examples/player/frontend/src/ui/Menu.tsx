import { useEffect, useRef, useState, type ReactNode } from "react";
import { ChevronLeft, MoreHorizontal } from "lucide-react";

export interface MenuEntry {
  label: string;
  icon?: ReactNode;
  danger?: boolean;
  onSelect?: () => void;
  /** Opens a nested list in place instead of running `onSelect`. */
  submenu?: MenuEntry[];
}

interface MenuProps {
  label: string;
  entries: MenuEntry[];
  /** Replaces the default ⋯ button face. */
  trigger?: ReactNode;
  triggerClassName?: string;
}

interface Level {
  title: string | null;
  entries: MenuEntry[];
}

export function Menu({ label, entries, trigger, triggerClassName }: MenuProps) {
  const [open, setOpen] = useState(false);
  const [openUp, setOpenUp] = useState(false);
  const [stack, setStack] = useState<Level[]>([]);
  const root = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const onPointer = (event: PointerEvent) => {
      if (root.current && !root.current.contains(event.target as Node)) setOpen(false);
    };
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    document.addEventListener("pointerdown", onPointer);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("pointerdown", onPointer);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  function toggle() {
    if (!open && root.current) {
      const rect = root.current.getBoundingClientRect();
      setOpenUp(window.innerHeight - rect.bottom < 280);
      setStack([{ title: null, entries }]);
    }
    setOpen(!open);
  }

  function choose(entry: MenuEntry) {
    if (entry.submenu) {
      setStack((levels) => [...levels, { title: entry.label, entries: entry.submenu ?? [] }]);
      return;
    }
    setOpen(false);
    entry.onSelect?.();
  }

  const level = stack[stack.length - 1];

  return (
    <div className="menu" ref={root}>
      <button
        className={triggerClassName ?? "icon-btn menu-trigger"}
        onClick={toggle}
        aria-label={label}
        aria-haspopup="menu"
        aria-expanded={open}
      >
        {trigger ?? <MoreHorizontal size={20} />}
      </button>
      {open && level && (
        <div className={openUp ? "menu-list menu-up" : "menu-list"} role="menu">
          {level.title && (
            <button className="menu-item menu-back" onClick={() => setStack((s) => s.slice(0, -1))}>
              <ChevronLeft size={16} />
              {level.title}
            </button>
          )}
          {level.entries.length === 0 && <p className="menu-empty">Nothing here yet.</p>}
          {level.entries.map((entry, entryIndex) => (
            <button
              key={`${entryIndex}-${entry.label}`}
              role="menuitem"
              className={entry.danger ? "menu-item menu-danger" : "menu-item"}
              onClick={() => choose(entry)}
            >
              {entry.icon}
              {entry.label}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
