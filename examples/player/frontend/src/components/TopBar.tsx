import { useEffect, useState, type RefObject } from "react";
import { useLocation, useNavigate, useSearchParams } from "react-router";
import { ChevronLeft, ChevronRight, Keyboard, LogOut, Search, User, X } from "lucide-react";
import { Menu } from "../ui/Menu";
import { Brand } from "./Brand";

interface TopBarProps {
  searchRef: RefObject<HTMLInputElement | null>;
  onSignOut: () => void;
  onHelp: () => void;
  /** The page has scrolled, so the bar needs a solid glass backing. */
  scrolled?: boolean;
}

export function TopBar({ searchRef, onSignOut, onHelp, scrolled }: TopBarProps) {
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const [params] = useSearchParams();
  const onSearchPage = pathname === "/search";
  const urlQuery = onSearchPage ? (params.get("q") ?? "") : "";
  const [text, setText] = useState(urlQuery);

  // Follow the address bar when it changes from elsewhere (a genre tile, back).
  useEffect(() => {
    setText(urlQuery);
  }, [urlQuery]);

  const canGoBack = ((window.history.state as { idx?: number } | null)?.idx ?? 0) > 0;

  function change(value: string) {
    setText(value);
    navigate(value ? `/search?q=${encodeURIComponent(value)}` : "/search", {
      replace: onSearchPage,
    });
  }

  return (
    <header className={scrolled ? "topbar topbar-scrolled" : "topbar"}>
      <span className="topbar-brand">
        <Brand />
      </span>
      <div className="topbar-nav">
        <button
          className="round-btn"
          onClick={() => navigate(-1)}
          disabled={!canGoBack}
          aria-label="Back"
        >
          <ChevronLeft size={22} />
        </button>
        <button className="round-btn" onClick={() => navigate(1)} aria-label="Forward">
          <ChevronRight size={22} />
        </button>
      </div>

      <div className="topbar-search">
        <Search size={18} aria-hidden="true" />
        <input
          ref={searchRef}
          type="search"
          value={text}
          placeholder="Search songs, albums, shows"
          aria-label="Search"
          onChange={(event) => change(event.target.value)}
        />
        {text && (
          <button className="icon-btn" onClick={() => change("")} aria-label="Clear search">
            <X size={16} />
          </button>
        )}
        <kbd className="topbar-hint" aria-hidden="true">
          /
        </kbd>
      </div>

      <Menu
        label="Account"
        triggerClassName="avatar"
        trigger={<User size={18} />}
        entries={[
          { label: "Keyboard shortcuts", icon: <Keyboard size={16} />, onSelect: onHelp },
          { label: "Sign out", icon: <LogOut size={16} />, onSelect: onSignOut },
        ]}
      />
    </header>
  );
}
