import type { MouseEvent } from "react";
import { Link } from "react-router";
import { Clock, Heart, ListEnd, ListPlus, Pause, Play, Trash2 } from "lucide-react";
import type { Track } from "../domain/types";
import { formatClock } from "../lib/format";
import type { Item } from "../lib/entity";
import { useCatalog } from "../state/catalog";
import { usePlayerEngine } from "../state/PlayerProvider";
import { useLikes } from "../state/useLikes";
import { useMediaActions, useNowPlaying } from "../state/useMedia";
import { usePlaylistActions } from "../state/usePlaylists";
import type { Selection } from "../state/useSelection";
import { useDialogs } from "../ui/dialogs";
import { Menu, type MenuEntry } from "../ui/Menu";
import { Cover } from "./Cover";
import { Equalizer } from "./Equalizer";

function rowClasses(showAlbum: boolean | undefined, selectable: boolean, extra = ""): string {
  return ["row", showAlbum ? "row-with-album" : "", selectable ? "row-selectable" : "", extra]
    .filter(Boolean)
    .join(" ");
}

interface TrackListHeaderProps {
  showAlbum?: boolean;
  /** Adds a select-all checkbox. */
  selection?: Selection;
}

export function TrackListHeader({ showAlbum, selection }: TrackListHeaderProps) {
  return (
    <div className={rowClasses(showAlbum, selection !== undefined, "row-head")}>
      {selection && (
        <label className="row-check">
          <input
            type="checkbox"
            aria-label="Select all"
            checked={selection.allSelected}
            ref={(element) => {
              if (element) element.indeterminate = selection.count > 0 && !selection.allSelected;
            }}
            onChange={() => (selection.allSelected ? selection.clear() : selection.setAll())}
          />
        </label>
      )}
      <span className="row-index" aria-hidden="true">
        #
      </span>
      <span aria-hidden="true">Title</span>
      {showAlbum && (
        <span className="row-album" aria-hidden="true">
          Album
        </span>
      )}
      <span />
      <span className="row-time" aria-hidden="true">
        <Clock size={16} />
      </span>
      <span />
    </div>
  );
}

interface TrackRowProps {
  /** 1-based number shown in the leading column. */
  position: number;
  track: Item<Track>;
  /** The list this row belongs to; playing a row queues the whole list. */
  queue: readonly Item<Track>[];
  showAlbum?: boolean;
  showCover?: boolean;
  /** Adds a "Remove from playlist" entry. */
  onRemove?: () => void;
  /** Makes the row selectable. */
  selection?: Selection;
  /** Identifies this row in the selection; defaults to the track id. Use the position where a track can appear twice. */
  selectionKey?: string;
}

export function TrackRow({
  position,
  track,
  queue,
  showAlbum,
  showCover,
  onRemove,
  selection,
  selectionKey,
}: TrackRowProps) {
  const catalog = useCatalog();
  const engine = usePlayerEngine();
  const actions = useMediaActions();
  const playlists = usePlaylistActions();
  const likes = useLikes();
  const dialogs = useDialogs();
  const { current, playing, loading } = useNowPlaying("track", track.id);

  const artist = catalog.artistById.get(track.artistId);
  const album = catalog.albumById.get(track.albumId);
  const key = selectionKey ?? track.id;
  const selected = selection?.has(key) ?? false;
  const liked = likes.isLiked(track.id);

  function play() {
    if (current) engine.togglePlay();
    else actions.playTracks(queue, Math.max(0, queue.findIndex((item) => item.id === track.id)));
  }

  async function addToNewPlaylist() {
    const name = await dialogs.prompt({
      title: "New playlist",
      label: "Name",
      initial: track.title,
      confirmLabel: "Create",
    });
    if (name) await playlists.create(name, [track.id]);
  }

  /** In selection mode a click on the row (not on a control) toggles it; Ctrl/Cmd-click starts one. */
  function onRowClick(event: MouseEvent) {
    if (!selection) return;
    if ((event.target as HTMLElement).closest("a, button, input, label, [role='menu']")) return;
    if (selection.active || event.ctrlKey || event.metaKey || event.shiftKey) {
      selection.toggle(key, event.shiftKey);
    }
  }

  const entries: MenuEntry[] = [
    { label: "Add to queue", icon: <ListEnd size={16} />, onSelect: () => actions.enqueueTrack(track) },
    { label: "Play next", icon: <Play size={16} />, onSelect: () => actions.playNextTrack(track) },
    {
      label: "Add to playlist",
      icon: <ListPlus size={16} />,
      submenu: [
        { label: "New playlist", onSelect: () => void addToNewPlaylist() },
        ...catalog.playlists.map<MenuEntry>((playlist) => ({
          label: playlist.name,
          onSelect: () => void playlists.addTrack(playlist, track.id),
        })),
      ],
    },
  ];
  if (likes.available) {
    entries.push({
      label: liked ? "Remove from liked songs" : "Add to liked songs",
      icon: <Heart size={16} />,
      onSelect: () => void likes.toggle(track.id),
    });
  }
  if (onRemove) {
    entries.push({
      label: "Remove from this playlist",
      icon: <Trash2 size={16} />,
      danger: true,
      onSelect: onRemove,
    });
  }

  const classes = rowClasses(
    showAlbum,
    selection !== undefined,
    [current ? "row-current" : "", selected ? "row-selected" : "", selection?.active ? "row-picking" : ""]
      .filter(Boolean)
      .join(" "),
  );

  return (
    <div className={classes} onClick={onRowClick} data-selected={selected || undefined}>
      {selection && (
        <label className="row-check">
          <input
            type="checkbox"
            aria-label={`Select ${track.title}`}
            checked={selected}
            onChange={() => {}}
            onClick={(event) => {
              event.stopPropagation();
              selection.toggle(key, event.shiftKey);
            }}
          />
        </label>
      )}
      <button
        className="row-index row-play"
        onClick={play}
        aria-label={playing || loading ? `Pause ${track.title}` : `Play ${track.title}`}
      >
        <span className="row-glyph">
          {loading ? (
            <span className="row-spin" aria-hidden="true" />
          ) : playing ? (
            <Equalizer />
          ) : current ? (
            <Equalizer active={false} />
          ) : (
            <span className="row-num">{position}</span>
          )}
        </span>
        {playing || loading ? (
          <Pause className="row-icon" size={16} fill="currentColor" />
        ) : (
          <Play className="row-icon" size={16} fill="currentColor" />
        )}
      </button>
      <div className="row-main">
        {showCover && <Cover blob={album?.cover} seed={track.albumId} className="cover-sm" />}
        <div className="row-text">
          <span className="row-title">{track.title}</span>
          <span className="row-sub">
            {artist ? <Link to={`/artist/${artist.id}`}>{artist.name}</Link> : "Unknown artist"}
          </span>
        </div>
      </div>
      {showAlbum && (
        <span className="row-album">
          {album ? <Link to={`/album/${album.id}`}>{album.title}</Link> : ""}
        </span>
      )}
      {likes.available ? (
        <button
          className={liked ? "icon-btn row-heart row-heart-on" : "icon-btn row-heart"}
          onClick={() => void likes.toggle(track.id)}
          aria-label={liked ? `Unlike ${track.title}` : `Like ${track.title}`}
          aria-pressed={liked}
        >
          <Heart size={17} fill={liked ? "currentColor" : "none"} />
        </button>
      ) : (
        <span />
      )}
      <span className="row-time">{formatClock(track.durationSec)}</span>
      <Menu label={`More options for ${track.title}`} entries={entries} />
    </div>
  );
}
