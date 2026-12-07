import { Link, NavLink, useNavigate } from "react-router";
import { AudioWaveform, Heart, Home, Library, Plus, Search } from "lucide-react";
import { useCatalog } from "../state/catalog";
import { usePlaylistActions } from "../state/usePlaylists";
import { useDialogs } from "../ui/dialogs";
import { Brand } from "./Brand";
import { Cover } from "./Cover";

const NAV = [
  { to: "/", label: "Home", Icon: Home, end: true },
  { to: "/search", label: "Search", Icon: Search, end: false },
  { to: "/library", label: "Library", Icon: Library, end: false },
  { to: "/studio", label: "Studio", Icon: AudioWaveform, end: false },
] as const;

export function Sidebar() {
  const catalog = useCatalog();
  const playlists = usePlaylistActions();
  const dialogs = useDialogs();
  const navigate = useNavigate();

  async function newPlaylist() {
    const name = await dialogs.prompt({
      title: "New playlist",
      label: "Name",
      confirmLabel: "Create",
    });
    if (!name) return;
    const created = await playlists.create(name);
    if (created) navigate(`/playlist/${created.id}`);
  }

  const subscribed = catalog.subscriptions
    .map((subscription) => catalog.showById.get(subscription.showId))
    .filter((show) => show !== undefined);

  return (
    <aside className="sidebar">
      <nav className="glass nav" aria-label="Main">
        <NavLink to="/" className="brand-link" aria-label="Hestia home">
          <Brand />
        </NavLink>
        {NAV.map(({ to, label, Icon, end }) => (
          <NavLink key={to} to={to} end={end} className="nav-link">
            <Icon size={20} />
            {label}
          </NavLink>
        ))}
      </nav>

      <section className="glass lib">
        <header className="lib-head">
          <h2>Your library</h2>
          <button className="icon-btn" onClick={() => void newPlaylist()} aria-label="New playlist">
            <Plus size={18} />
          </button>
        </header>
        <div className="lib-list">
          {catalog.features.likes && (
            <Link to="/library?tab=songs&filter=liked" className="lib-item">
              <span className="liked-cover" aria-hidden="true">
                <Heart size={20} fill="currentColor" />
              </span>
              <span className="row-text">
                <span className="row-title">Liked songs</span>
                <span className="row-sub">{catalog.likes.length} liked</span>
              </span>
            </Link>
          )}
          {catalog.playlists.length === 0 && subscribed.length === 0 && !catalog.features.likes && (
            <p className="lib-empty">Playlists you create and shows you follow appear here.</p>
          )}
          {catalog.playlists.map((playlist) => (
            <NavLink key={playlist.id} to={`/playlist/${playlist.id}`} className="lib-item">
              <Cover seed={playlist.id} kind="playlist" className="cover-md" />
              <span className="row-text">
                <span className="row-title">{playlist.name}</span>
                <span className="row-sub">Playlist</span>
              </span>
            </NavLink>
          ))}
          {subscribed.map((show) => (
            <NavLink key={show.id} to={`/show/${show.id}`} className="lib-item">
              <Cover blob={show.cover} seed={show.id} kind="podcast" className="cover-md" />
              <span className="row-text">
                <span className="row-title">{show.title}</span>
                <span className="row-sub">Podcast</span>
              </span>
            </NavLink>
          ))}
        </div>
      </section>
    </aside>
  );
}

export function MobileNav() {
  return (
    <nav className="mobile-nav" aria-label="Main">
      {NAV.map(({ to, label, Icon, end }) => (
        <NavLink key={to} to={to} end={end} className="mobile-link">
          <Icon size={22} />
          <span>{label}</span>
        </NavLink>
      ))}
    </nav>
  );
}
