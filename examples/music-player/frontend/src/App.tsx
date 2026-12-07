import { useCallback, useEffect, useRef, useState, type CSSProperties } from "react";
import { Route, Routes, useLocation, useNavigate } from "react-router";
import { MobileNav, Sidebar } from "./components/Sidebar";
import { NowPlaying } from "./components/NowPlaying";
import { PlayerBar } from "./components/PlayerBar";
import { PlayerEffects } from "./components/PlayerEffects";
import { QueuePanel } from "./components/QueuePanel";
import { EmptyState, Loading } from "./components/States";
import { TopBar } from "./components/TopBar";
import { messageOf } from "./lib/entity";
import { AlbumPage } from "./pages/AlbumPage";
import { ArtistPage } from "./pages/ArtistPage";
import { HomePage } from "./pages/HomePage";
import { LibraryPage } from "./pages/LibraryPage";
import { LoginPage } from "./pages/LoginPage";
import { PlaylistPage } from "./pages/PlaylistPage";
import { SearchPage } from "./pages/SearchPage";
import { ShowPage } from "./pages/ShowPage";
import { provisionBackend, resumeBackend, type Backend } from "./services/hestia";
import { BackendContext, useBackend } from "./state/backend";
import { ScrollContext } from "./state/scroll";
import { CatalogProvider, useCatalog } from "./state/catalog";
import { PlayerProvider, usePlayerEngine, usePlayerSelector } from "./state/PlayerProvider";
import { useCoverColor, useCoverSeed } from "./state/useCoverColor";
import { YouTubeImportsProvider } from "./state/youtube-imports";
import { StudioPage } from "./studio/StudioPage";
import { DialogProvider } from "./ui/dialogs";
import { ErrorBoundary } from "./ui/ErrorBoundary";
import { ShortcutsDialog } from "./ui/ShortcutsDialog";
import { ToastProvider, useToast } from "./ui/toast";
import { useShortcuts } from "./ui/useShortcuts";

/** The glow shown when nothing is playing. */
const IDLE_GLOW = "#2b3040";

function Shell({ onSignOut }: { onSignOut: () => void }) {
  const catalog = useCatalog();
  const backend = useBackend();
  const toast = useToast();
  const engine = usePlayerEngine();
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const [queueOpen, setQueueOpen] = useState(false);
  const [nowPlayingOpen, setNowPlayingOpen] = useState(false);
  const [helpOpen, setHelpOpen] = useState(false);
  const [settingUp, setSettingUp] = useState(false);
  const [scrolled, setScrolled] = useState(false);
  const mainRef = useRef<HTMLElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);

  // The whole interface is lit by the artwork of whatever is playing.
  const item = usePlayerSelector((state) => state.queue[state.index] ?? null);
  const glow = useCoverColor(item?.cover, useCoverSeed(item));
  const ambient = item ? glow : IDLE_GLOW;

  useEffect(() => {
    mainRef.current?.scrollTo({ top: 0 });
  }, [pathname]);

  useEffect(() => {
    const scroller = mainRef.current;
    if (!scroller) return;
    const onScroll = () => setScrolled(scroller.scrollTop > 8);
    onScroll();
    scroller.addEventListener("scroll", onScroll, { passive: true });
    return () => scroller.removeEventListener("scroll", onScroll);
  }, []);

  const focusSearch = useCallback(() => {
    const input = searchRef.current;
    // On small screens the top-bar search is hidden; go to the Search page instead.
    if (input && input.offsetParent !== null) input.focus();
    else navigate("/search");
  }, [navigate]);
  const toggleQueue = useCallback(() => setQueueOpen((open) => !open), []);
  const toggleNowPlaying = useCallback(() => setNowPlayingOpen((open) => !open), []);
  const openHelp = useCallback(() => setHelpOpen(true), []);
  const closeNowPlaying = useCallback(() => setNowPlayingOpen(false), []);

  useShortcuts({
    engine,
    onSearch: focusSearch,
    onToggleQueue: toggleQueue,
    onToggleNowPlaying: toggleNowPlaying,
    onHelp: openHelp,
  });

  async function setUpFeatures() {
    setSettingUp(true);
    try {
      await provisionBackend(backend.api);
      await catalog.reload();
    } catch (error) {
      toast.notify(`Setup failed: ${messageOf(error)}`);
    } finally {
      setSettingUp(false);
    }
  }

  const missingFeatures = !catalog.loading && !catalog.error && (!catalog.features.likes || !catalog.features.stats);

  return (
    <ScrollContext.Provider value={mainRef}>
    <div className="app" style={{ "--ambient": ambient } as CSSProperties}>
      <div className="ambient" aria-hidden="true" />
      <Sidebar />
      <main className="glass main" ref={mainRef}>
        <TopBar searchRef={searchRef} onSignOut={onSignOut} onHelp={openHelp} scrolled={scrolled} />
        {catalog.error && (
          <div className="banner" role="alert">
            <span>
              Could not load your library: {catalog.error}. On a new server, open Studio and use
              Backend setup.
            </span>
            <button className="btn btn-outline" onClick={() => void catalog.reload()}>
              Try again
            </button>
          </div>
        )}
        {missingFeatures && (
          <div className="banner banner-info" role="status">
            <span>
              Liked songs and play history need two new collections on the server. An admin can create them
              now.
            </span>
            <button className="btn btn-outline" onClick={() => void setUpFeatures()} disabled={settingUp}>
              {settingUp ? "Setting up…" : "Set up now"}
            </button>
          </div>
        )}
        <div className="route" key={pathname}>
          <Routes>
            <Route path="/" element={<HomePage />} />
            <Route path="/search" element={<SearchPage />} />
            <Route path="/library" element={<LibraryPage />} />
            <Route path="/album/:id" element={<AlbumPage />} />
            <Route path="/artist/:id" element={<ArtistPage />} />
            <Route path="/show/:id" element={<ShowPage />} />
            <Route path="/playlist/:id" element={<PlaylistPage />} />
            <Route path="/studio" element={<StudioPage />} />
            <Route
              path="*"
              element={
                <div className="page">
                  <EmptyState title="Page not found">Use the menu to find your way back.</EmptyState>
                </div>
              }
            />
          </Routes>
        </div>
      </main>
      <PlayerBar
        queueOpen={queueOpen}
        onToggleQueue={toggleQueue}
        onOpenNowPlaying={toggleNowPlaying}
      />
      <QueuePanel open={queueOpen} onClose={() => setQueueOpen(false)} />
      <NowPlaying open={nowPlayingOpen} onClose={closeNowPlaying} />
      <MobileNav />
      <PlayerEffects />
      {helpOpen && <ShortcutsDialog onClose={() => setHelpOpen(false)} />}
    </div>
    </ScrollContext.Provider>
  );
}

export default function App() {
  const [backend, setBackend] = useState<Backend | null>(null);
  const [booting, setBooting] = useState(true);
  const [notice, setNotice] = useState<string | null>(null);
  const signingOut = useRef(false);

  // Pick up an existing server session (for example after a page reload).
  useEffect(() => {
    let cancelled = false;
    resumeBackend()
      .then((resumed) => {
        if (!cancelled && resumed) setBackend(resumed);
      })
      .catch((error: unknown) => {
        if (!cancelled) setNotice(`Could not reach the Hestia server: ${messageOf(error)}`);
      })
      .finally(() => {
        if (!cancelled) setBooting(false);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  // Return to sign-in when the session ends (expired, or revoked elsewhere).
  // A cleared identity is verified with the server first, so a hiccup cannot
  // sign anyone out by mistake.
  useEffect(() => {
    if (!backend) return;
    const api = backend.api;
    signingOut.current = false;
    return api.onAuthStateChange((identity) => {
      if (identity !== null || signingOut.current) return;
      void api.auth
        .session()
        .then((session) => {
          if (session === null && !signingOut.current) {
            setNotice("Your session has ended. Please sign in again.");
            setBackend(null);
          }
        })
        .catch(() => {});
    });
  }, [backend]);

  async function signOut() {
    signingOut.current = true;
    setNotice(null);
    await backend?.destroy().catch(() => {});
    setBackend(null);
  }

  if (booting) {
    return (
      <div className="login">
        <div className="ambient" aria-hidden="true" />
        <Loading label="Connecting…" />
      </div>
    );
  }

  return (
    <ErrorBoundary>
      {!backend ? (
        <LoginPage onSignedIn={setBackend} notice={notice} />
      ) : (
        <BackendContext.Provider value={backend}>
          <ToastProvider>
            <DialogProvider>
              <CatalogProvider>
                <YouTubeImportsProvider>
                  <PlayerProvider>
                    <Shell onSignOut={() => void signOut()} />
                  </PlayerProvider>
                </YouTubeImportsProvider>
              </CatalogProvider>
            </DialogProvider>
          </ToastProvider>
        </BackendContext.Provider>
      )}
    </ErrorBoundary>
  );
}
