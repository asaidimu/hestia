import { useMemo, useState } from "react";
import { useNavigate, useSearchParams } from "react-router";
import { Plus } from "lucide-react";
import { MediaCard } from "../components/MediaCard";
import { SongsTab } from "../components/SongsTab";
import { EmptyState, PageSkeleton } from "../components/States";
import { plural } from "../lib/format";
import { useCatalog } from "../state/catalog";
import { usePlaylistActions } from "../state/usePlaylists";
import { useMediaActions } from "../state/useMedia";
import { useDialogs } from "../ui/dialogs";

type Tab = "songs" | "albums" | "artists" | "playlists" | "podcasts";

const TABS: ReadonlyArray<{ id: Tab; label: string }> = [
  { id: "songs", label: "Songs" },
  { id: "albums", label: "Albums" },
  { id: "artists", label: "Artists" },
  { id: "playlists", label: "Playlists" },
  { id: "podcasts", label: "Podcasts" },
];

type AlbumSort = "added" | "title" | "year" | "artist";

function AlbumsTab() {
  const catalog = useCatalog();
  const actions = useMediaActions();
  const [sort, setSort] = useState<AlbumSort>("added");

  const albums = useMemo(() => {
    const artistName = (artistId: string) => catalog.artistById.get(artistId)?.name ?? "";
    const list = [...catalog.albums]; // newest first
    if (sort === "title") list.sort((a, b) => a.title.localeCompare(b.title));
    else if (sort === "year") list.sort((a, b) => b.year - a.year);
    else if (sort === "artist") {
      list.sort((a, b) => artistName(a.artistId).localeCompare(artistName(b.artistId)) || b.year - a.year);
    }
    return list;
  }, [catalog.albums, catalog.artistById, sort]);

  if (albums.length === 0) {
    return <EmptyState title="No albums yet">Upload music in the Studio and albums appear here.</EmptyState>;
  }

  return (
    <>
      <div className="toolbar">
        <label className="toolbar-sort">
          <span className="dim">Sort by</span>
          <select value={sort} onChange={(event) => setSort(event.target.value as AlbumSort)}>
            <option value="added">Recently added</option>
            <option value="title">Title</option>
            <option value="artist">Artist</option>
            <option value="year">Year</option>
          </select>
        </label>
      </div>
      <div className="shelf-grid">
        {albums.map((album) => {
          const tracks = catalog.tracks
            .filter((track) => track.albumId === album.id)
            .sort((a, b) => a.trackNumber - b.trackNumber);
          return (
            <MediaCard
              key={album.id}
              to={`/album/${album.id}`}
              title={album.title}
              subtitle={`${album.year}, ${catalog.artistById.get(album.artistId)?.name ?? "Unknown artist"}`}
              seed={album.id}
              blob={album.cover}
              onPlay={tracks.length > 0 ? () => actions.playTracks(tracks) : undefined}
            />
          );
        })}
      </div>
    </>
  );
}

function ArtistsTab() {
  const catalog = useCatalog();
  if (catalog.artists.length === 0) {
    return <EmptyState title="No artists yet">Artists you add in the Studio appear here.</EmptyState>;
  }
  return (
    <div className="shelf-grid">
      {catalog.artists.map((artist) => (
        <MediaCard
          key={artist.id}
          to={`/artist/${artist.id}`}
          title={artist.name}
          subtitle="Artist"
          seed={artist.id}
          blob={artist.image}
          kind="artist"
          round
        />
      ))}
    </div>
  );
}

function PlaylistsTab() {
  const catalog = useCatalog();
  const actions = useMediaActions();
  const playlists = usePlaylistActions();
  const dialogs = useDialogs();
  const navigate = useNavigate();

  async function newPlaylist() {
    const name = await dialogs.prompt({ title: "New playlist", label: "Name", confirmLabel: "Create" });
    if (!name) return;
    const created = await playlists.create(name);
    if (created) navigate(`/playlist/${created.id}`);
  }

  const liked = catalog.tracks.filter((track) => catalog.likedTrackIds.has(track.id));

  return (
    <>
      <div className="toolbar">
        <button className="btn btn-primary btn-sm" onClick={() => void newPlaylist()}>
          <Plus size={16} />
          New playlist
        </button>
      </div>
      <div className="shelf-grid">
        {catalog.features.likes && (
          <MediaCard
            to="/library?tab=songs&filter=liked"
            title="Liked songs"
            subtitle={plural(liked.length, "song")}
            seed="liked-songs"
            kind="playlist"
            onPlay={liked.length > 0 ? () => actions.playTracks(liked) : undefined}
          />
        )}
        {catalog.playlists.map((playlist) => {
          const tracks = playlist.trackIds
            .map((id) => catalog.trackById.get(id))
            .filter((track) => track !== undefined);
          return (
            <MediaCard
              key={playlist.id}
              to={`/playlist/${playlist.id}`}
              title={playlist.name}
              subtitle={plural(tracks.length, "song")}
              seed={playlist.id}
              kind="playlist"
              onPlay={tracks.length > 0 ? () => actions.playTracks(tracks) : undefined}
            />
          );
        })}
      </div>
      {catalog.playlists.length === 0 && !catalog.features.likes && (
        <EmptyState title="No playlists yet">Create one, then add songs from any row's menu.</EmptyState>
      )}
    </>
  );
}

function PodcastsTab() {
  const catalog = useCatalog();
  const actions = useMediaActions();
  const following = new Set(catalog.subscriptions.map((subscription) => subscription.showId));
  const shows = [...catalog.shows].sort(
    (a, b) => Number(following.has(b.id)) - Number(following.has(a.id)) || a.title.localeCompare(b.title),
  );

  if (shows.length === 0) {
    return <EmptyState title="No shows yet">Podcasts added in the Studio appear here.</EmptyState>;
  }
  return (
    <div className="shelf-grid">
      {shows.map((show) => {
        const latest = catalog.episodes.find((episode) => episode.showId === show.id);
        return (
          <MediaCard
            key={show.id}
            to={`/show/${show.id}`}
            title={show.title}
            subtitle={following.has(show.id) ? `Following, ${show.author}` : show.author}
            seed={show.id}
            blob={show.cover}
            kind="podcast"
            onPlay={latest ? () => actions.playEpisodes([latest]) : undefined}
          />
        );
      })}
    </div>
  );
}

export function LibraryPage() {
  const catalog = useCatalog();
  const [params, setParams] = useSearchParams();
  const requested = params.get("tab");
  const tab: Tab = TABS.some((item) => item.id === requested) ? (requested as Tab) : "songs";

  if (catalog.loading) return <PageSkeleton />;

  return (
    <div className="page">
      <h1 className="page-greeting">Your library</h1>
      <div className="tabs" role="tablist" aria-label="Library sections">
        {TABS.map((item) => (
          <button
            key={item.id}
            role="tab"
            aria-selected={item.id === tab}
            className={item.id === tab ? "tab tab-on" : "tab"}
            onClick={() => setParams(item.id === "songs" ? {} : { tab: item.id }, { replace: true })}
          >
            {item.label}
          </button>
        ))}
      </div>

      {tab === "songs" && <SongsTab />}
      {tab === "albums" && <AlbumsTab />}
      {tab === "artists" && <ArtistsTab />}
      {tab === "playlists" && <PlaylistsTab />}
      {tab === "podcasts" && <PodcastsTab />}
    </div>
  );
}
