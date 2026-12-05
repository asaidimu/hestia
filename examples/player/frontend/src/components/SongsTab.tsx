import { useEffect, useMemo, useRef } from "react";
import { useSearchParams } from "react-router";
import { Heart, Search, X } from "lucide-react";
import type { Track } from "../domain/types";
import type { Item } from "../lib/entity";
import { formatTotal, plural } from "../lib/format";
import { useCatalog } from "../state/catalog";
import { useSelection } from "../state/useSelection";
import { EmptyState } from "./States";
import { TrackListHeader, TrackRow } from "./TrackRow";
import { TrackSelectionBar } from "./TrackSelectionBar";
import { VirtualList } from "./VirtualList";

type SongFilter = "all" | "liked" | "recent" | "played" | "top" | "never";
type SongSort = "title" | "artist" | "album" | "added" | "played" | "plays" | "length";

const FILTERS: ReadonlyArray<{ id: SongFilter; label: string; sort: SongSort }> = [
  { id: "all", label: "All", sort: "title" },
  { id: "liked", label: "Liked", sort: "added" },
  { id: "recent", label: "Recently added", sort: "added" },
  { id: "played", label: "Recently played", sort: "played" },
  { id: "top", label: "Most played", sort: "plays" },
  { id: "never", label: "Never played", sort: "title" },
];

const SORTS: ReadonlyArray<{ id: SongSort; label: string }> = [
  { id: "title", label: "Title" },
  { id: "artist", label: "Artist" },
  { id: "album", label: "Album" },
  { id: "added", label: "Recently added" },
  { id: "played", label: "Last played" },
  { id: "plays", label: "Play count" },
  { id: "length", label: "Length" },
];

const RECENT_COUNT = 100;
const ROW_HEIGHT = 56;

function isFilter(value: string | null): value is SongFilter {
  return FILTERS.some((filter) => filter.id === value);
}
function isSort(value: string | null): value is SongSort {
  return SORTS.some((sort) => sort.id === value);
}

/** Every song in the catalogue, filterable and sortable, with multi-select. */
export function SongsTab() {
  const catalog = useCatalog();
  const [params, setParams] = useSearchParams();

  const filter = isFilter(params.get("filter")) ? (params.get("filter") as SongFilter) : "all";
  const defaultSort = FILTERS.find((item) => item.id === filter)?.sort ?? "title";
  const sort = isSort(params.get("sort")) ? (params.get("sort") as SongSort) : defaultSort;
  const query = params.get("q") ?? "";

  // React Router hands every update the params from the last render, so two quick changes
  // (a chip, then a sort) would overwrite each other. This ref always holds the newest URL.
  const latest = useRef(params);
  useEffect(() => {
    latest.current = params;
  }, [params]);

  function commit(change: (next: URLSearchParams) => void) {
    const next = new URLSearchParams(latest.current);
    change(next);
    latest.current = next;
    setParams(next, { replace: true });
  }

  function setParam(key: string, value: string | null) {
    commit((next) => {
      if (value) next.set(key, value);
      else next.delete(key);
    });
  }

  function chooseFilter(id: SongFilter) {
    commit((next) => {
      if (id === "all") next.delete("filter");
      else next.set("filter", id);
      next.delete("sort"); // each filter has its own natural order
    });
  }

  const rows = useMemo<Item<Track>[]>(() => {
    const artistName = (track: Item<Track>) => catalog.artistById.get(track.artistId)?.name ?? "";
    const albumTitle = (track: Item<Track>) => catalog.albumById.get(track.albumId)?.title ?? "";
    const stat = (track: Item<Track>) => catalog.statsByMedia.get(`track:${track.id}`);
    const needle = query.trim().toLowerCase();

    let list: Item<Track>[] = catalog.tracks; // newest first
    if (filter === "liked") list = list.filter((track) => catalog.likedTrackIds.has(track.id));
    else if (filter === "recent") list = list.slice(0, RECENT_COUNT);
    else if (filter === "played" || filter === "top") list = list.filter((track) => stat(track) !== undefined);
    else if (filter === "never") list = list.filter((track) => stat(track) === undefined);

    if (needle) {
      list = list.filter((track) =>
        [track.title, artistName(track), albumTitle(track), track.genre ?? ""].some((value) =>
          value.toLowerCase().includes(needle),
        ),
      );
    }

    const sorted = [...list];
    switch (sort) {
      case "title":
        sorted.sort((a, b) => a.title.localeCompare(b.title));
        break;
      case "artist":
        sorted.sort(
          (a, b) =>
            artistName(a).localeCompare(artistName(b)) ||
            albumTitle(a).localeCompare(albumTitle(b)) ||
            a.trackNumber - b.trackNumber,
        );
        break;
      case "album":
        sorted.sort(
          (a, b) => albumTitle(a).localeCompare(albumTitle(b)) || a.trackNumber - b.trackNumber,
        );
        break;
      case "played":
        sorted.sort((a, b) =>
          (stat(b)?.lastPlayedAt ?? "").localeCompare(stat(a)?.lastPlayedAt ?? ""),
        );
        break;
      case "plays":
        sorted.sort(
          (a, b) => (stat(b)?.playCount ?? 0) - (stat(a)?.playCount ?? 0) || a.title.localeCompare(b.title),
        );
        break;
      case "length":
        sorted.sort((a, b) => b.durationSec - a.durationSec);
        break;
      case "added":
      default:
        break; // already newest first
    }
    return sorted;
  }, [catalog, filter, sort, query]);

  const order = useMemo(() => rows.map((track) => track.id), [rows]);
  const selection = useSelection(order);
  const totalSec = useMemo(() => rows.reduce((sum, track) => sum + track.durationSec, 0), [rows]);
  const historyUnavailable =
    !catalog.features.stats && (filter === "played" || filter === "top" || filter === "never");

  return (
    <div className="songs">
      <div className="toolbar">
        <div className="toolbar-search">
          <Search size={16} aria-hidden="true" />
          <input
            type="search"
            value={query}
            placeholder="Filter songs"
            aria-label="Filter songs"
            onChange={(event) => setParam("q", event.target.value || null)}
          />
          {query && (
            <button className="icon-btn" onClick={() => setParam("q", null)} aria-label="Clear filter">
              <X size={15} />
            </button>
          )}
        </div>
        <label className="toolbar-sort">
          <span className="dim">Sort by</span>
          <select value={sort} onChange={(event) => setParam("sort", event.target.value)}>
            {SORTS.map((item) => (
              <option key={item.id} value={item.id}>
                {item.label}
              </option>
            ))}
          </select>
        </label>
      </div>

      <div className="chips" role="group" aria-label="Song filters">
        {FILTERS.filter((item) => item.id !== "liked" || catalog.features.likes).map((item) => (
          <button
            key={item.id}
            className={item.id === filter ? "chip chip-on" : "chip"}
            aria-pressed={item.id === filter}
            onClick={() => chooseFilter(item.id)}
          >
            {item.id === "liked" && <Heart size={13} fill="currentColor" />}
            {item.label}
          </button>
        ))}
      </div>

      <p className="dim songs-summary" role="status">
        {plural(rows.length, "song")}
        {rows.length > 0 && `, ${formatTotal(totalSec)}`}
      </p>

      {historyUnavailable ? (
        <EmptyState title="Play history isn't set up yet">
          Open Studio, then Backend setup, and choose Create collections.
        </EmptyState>
      ) : rows.length === 0 ? (
        <EmptyState title={query ? "No songs match" : "Nothing here yet"}>
          {query
            ? "Try a different word, or clear the filter."
            : filter === "liked"
              ? "Tap the heart on a song to keep it here."
              : filter === "all"
                ? "Upload music in the Studio and it will appear here."
                : "Play some music and this list will fill in."}
        </EmptyState>
      ) : (
        <div className="rows rows-virtual">
          <TrackListHeader showAlbum selection={selection} />
          <VirtualList
            items={rows}
            rowHeight={ROW_HEIGHT}
            keyOf={(track) => track.id}
            renderRow={(track, index) => (
              <TrackRow
                position={index + 1}
                track={track}
                queue={rows}
                showAlbum
                showCover
                selection={selection}
              />
            )}
          />
        </div>
      )}

      <TrackSelectionBar
        selection={selection}
        total={rows.length}
        resolve={(id) => catalog.trackById.get(id)}
      />
    </div>
  );
}
