import { useState } from "react";
import { Heart, ListEnd, ListPlus, Play, SkipForward, Trash2 } from "lucide-react";
import type { Track } from "../domain/types";
import type { Item } from "../lib/entity";
import { useCatalog } from "../state/catalog";
import { useLikes } from "../state/useLikes";
import { useMediaActions } from "../state/useMedia";
import { usePlaylistActions } from "../state/usePlaylists";
import type { Selection } from "../state/useSelection";
import { useDialogs } from "../ui/dialogs";
import { Menu } from "../ui/Menu";
import { SelectionBar } from "./SelectionBar";

interface TrackSelectionBarProps {
  selection: Selection;
  /** How many items the selection ranges over, for "Select all N". */
  total: number;
  /** Turn a selection id back into its track. */
  resolve: (selectionId: string) => Item<Track> | undefined;
  /** Adds a remove action (for playlists); receives the selected ids. */
  onRemove?: (selectionIds: string[]) => Promise<void>;
  removeLabel?: string;
}

/** Bulk actions for selected songs: play, queue, playlist, like, remove. */
export function TrackSelectionBar({
  selection,
  total,
  resolve,
  onRemove,
  removeLabel = "Remove",
}: TrackSelectionBarProps) {
  const catalog = useCatalog();
  const actions = useMediaActions();
  const playlists = usePlaylistActions();
  const likes = useLikes();
  const dialogs = useDialogs();
  const [busy, setBusy] = useState<string | null>(null);

  if (!selection.active) return null;

  const ids = selection.selected();
  const tracks = ids.map(resolve).filter((track) => track !== undefined);
  const trackIds = tracks.map((track) => track.id);
  const allLiked = tracks.length > 0 && tracks.every((track) => catalog.likedTrackIds.has(track.id));

  async function newPlaylist() {
    const name = await dialogs.prompt({
      title: "New playlist",
      label: "Name",
      initial: tracks.length === 1 ? tracks[0].title : "",
      confirmLabel: "Create",
    });
    if (name && (await playlists.create(name, trackIds))) selection.clear();
  }

  async function setLiked(liked: boolean) {
    setBusy(liked ? "Liking…" : "Removing likes…");
    try {
      await likes.setLiked(trackIds, liked, (done, count) =>
        setBusy(`${liked ? "Liking" : "Removing likes"}… ${done}/${count}`),
      );
    } finally {
      setBusy(null);
    }
  }

  async function remove() {
    if (!onRemove) return;
    setBusy("Removing…");
    try {
      await onRemove(ids);
      selection.clear();
    } finally {
      setBusy(null);
    }
  }

  return (
    <SelectionBar
      count={selection.count}
      total={total}
      onSelectAll={selection.setAll}
      onClear={selection.clear}
      busy={busy}
    >
      <button
        className="btn btn-primary btn-sm"
        onClick={() => {
          actions.playTracks(tracks);
          selection.clear();
        }}
      >
        <Play size={15} fill="currentColor" />
        Play
      </button>
      <button
        className="btn btn-outline btn-sm"
        onClick={() => {
          // Insert in reverse so the songs end up in the order they were selected.
          for (const track of [...tracks].reverse()) actions.playNextTrack(track);
          selection.clear();
        }}
      >
        <SkipForward size={15} />
        Play next
      </button>
      <button
        className="btn btn-outline btn-sm"
        onClick={() => {
          for (const track of tracks) actions.enqueueTrack(track);
          selection.clear();
        }}
      >
        <ListEnd size={15} />
        Add to queue
      </button>
      <Menu
        label="Add selected songs to a playlist"
        triggerClassName="btn btn-outline btn-sm"
        trigger={
          <>
            <ListPlus size={15} />
            Add to playlist
          </>
        }
        entries={[
          { label: "New playlist…", onSelect: () => void newPlaylist() },
          ...catalog.playlists.map((playlist) => ({
            label: playlist.name,
            onSelect: () => {
              void playlists.addTracks(playlist, trackIds).then(() => selection.clear());
            },
          })),
        ]}
      />
      {likes.available && (
        <button className="btn btn-outline btn-sm" onClick={() => void setLiked(!allLiked)}>
          <Heart size={15} fill={allLiked ? "currentColor" : "none"} />
          {allLiked ? "Unlike" : "Like"}
        </button>
      )}
      {onRemove && (
        <button className="btn btn-outline btn-sm" onClick={() => void remove()}>
          <Trash2 size={15} />
          {removeLabel}
        </button>
      )}
    </SelectionBar>
  );
}
