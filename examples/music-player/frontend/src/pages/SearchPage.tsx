import { useMemo } from "react";
import { Link, useSearchParams } from "react-router";
import { Search } from "lucide-react";
import { coverBackground } from "../lib/gradient";
import { MediaCard, Shelf } from "../components/MediaCard";
import { EmptyState, PageSkeleton } from "../components/States";
import { EpisodeRow } from "../components/EpisodeRow";
import { TrackListHeader, TrackRow } from "../components/TrackRow";
import { TrackSelectionBar } from "../components/TrackSelectionBar";
import { useSelection } from "../state/useSelection";
import { useCatalog } from "../state/catalog";
import { useMediaActions } from "../state/useMedia";

function matches(haystack: Array<string | undefined>, needle: string): boolean {
  return haystack.some((value) => value?.toLowerCase().includes(needle));
}

export function SearchPage() {
  const catalog = useCatalog();
  const actions = useMediaActions();
  const [params, setParams] = useSearchParams();
  const query = params.get("q") ?? "";
  const needle = query.trim().toLowerCase();

  const genres = useMemo(() => {
    const names = new Set<string>();
    for (const track of catalog.tracks) if (track.genre) names.add(track.genre);
    for (const show of catalog.shows) if (show.category) names.add(show.category);
    return [...names].sort((a, b) => a.localeCompare(b));
  }, [catalog.tracks, catalog.shows]);

  const results = useMemo(() => {
    if (!needle) return null;
    const artistName = (id: string) => catalog.artistById.get(id)?.name;
    const albumTitle = (id: string) => catalog.albumById.get(id)?.title;
    return {
      tracks: catalog.tracks.filter((t) =>
        matches([t.title, artistName(t.artistId), albumTitle(t.albumId), t.genre], needle),
      ),
      albums: catalog.albums.filter((a) => matches([a.title, artistName(a.artistId)], needle)),
      artists: catalog.artists.filter((a) => matches([a.name], needle)),
      shows: catalog.shows.filter((s) => matches([s.title, s.author, s.category], needle)),
      episodes: catalog.episodes.filter((e) =>
        matches([e.title, e.description, catalog.showById.get(e.showId)?.title], needle),
      ),
    };
  }, [needle, catalog]);

  const shownTracks = useMemo(() => results?.tracks.slice(0, 20) ?? [], [results]);
  const shownOrder = useMemo(() => shownTracks.map((track) => track.id), [shownTracks]);
  const selection = useSelection(shownOrder);

  const total = results
    ? results.tracks.length +
      results.albums.length +
      results.artists.length +
      results.shows.length +
      results.episodes.length
    : 0;

  return (
    <div className="page">
      <div className="searchbox searchbox-page">
        <Search size={20} aria-hidden="true" />
        <input
          type="search"
          value={query}
          placeholder="What do you want to listen to?"
          aria-label="Search"
          autoFocus
          onChange={(event) => {
            const value = event.target.value;
            setParams(value ? { q: value } : {}, { replace: true });
          }}
        />
      </div>

      {catalog.loading && <PageSkeleton />}

      {!catalog.loading && !results && genres.length > 0 && (
        <section className="shelf">
          <h2 className="shelf-title">Browse all</h2>
          <div className="genre-grid">
            {genres.map((genre) => (
              <Link
                key={genre}
                className="genre-tile"
                style={{ background: coverBackground(genre) }}
                to={`/search?q=${encodeURIComponent(genre)}`}
              >
                {genre}
              </Link>
            ))}
          </div>
        </section>
      )}

      {!catalog.loading && !results && genres.length === 0 && (
        <EmptyState title="Search your catalogue">
          Type a song, album, artist, show or episode.
        </EmptyState>
      )}

      {results && total === 0 && (
        <EmptyState title={`No results for “${query.trim()}”`}>
          Check the spelling or try a shorter search.
        </EmptyState>
      )}

      {results && results.tracks.length > 0 && (
        <section className="shelf">
          <h2 className="shelf-title">Songs</h2>
          <div className="rows">
            <TrackListHeader selection={selection} />
            {shownTracks.map((track, index) => (
              <TrackRow
                key={track.id}
                position={index + 1}
                track={track}
                queue={results.tracks}
                showCover
                selection={selection}
              />
            ))}
          </div>
        </section>
      )}

      {results && results.albums.length > 0 && (
        <Shelf title="Albums">
          {results.albums.map((album) => (
            <MediaCard
              key={album.id}
              to={`/album/${album.id}`}
              title={album.title}
              subtitle={`${album.year}, ${catalog.artistById.get(album.artistId)?.name ?? ""}`}
              seed={album.id}
              blob={album.cover}
            />
          ))}
        </Shelf>
      )}

      {results && results.artists.length > 0 && (
        <Shelf title="Artists">
          {results.artists.map((artist) => (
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
        </Shelf>
      )}

      {results && results.shows.length > 0 && (
        <Shelf title="Podcasts">
          {results.shows.map((show) => {
            const latest = catalog.episodes.find((e) => e.showId === show.id);
            return (
              <MediaCard
                key={show.id}
                to={`/show/${show.id}`}
                title={show.title}
                subtitle={show.author}
                seed={show.id}
                blob={show.cover}
                kind="podcast"
                onPlay={latest ? () => actions.playEpisodes([latest]) : undefined}
              />
            );
          })}
        </Shelf>
      )}

      {results && results.episodes.length > 0 && (
        <section className="shelf">
          <h2 className="shelf-title">Episodes</h2>
          <div className="episodes">
            {results.episodes.slice(0, 20).map((episode) => (
              <EpisodeRow key={episode.id} episode={episode} showShow />
            ))}
          </div>
        </section>
      )}
      <TrackSelectionBar
        selection={selection}
        total={shownTracks.length}
        resolve={(selectionId) => catalog.trackById.get(selectionId)}
      />
    </div>
  );
}
