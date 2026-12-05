import { useMemo, useState } from "react";
import { createPortal } from "react-dom";
import { Pencil, Plus, Trash2, Upload } from "lucide-react";
import { Cover } from "../components/Cover";
import { SelectionBar } from "../components/SelectionBar";
import { EmptyState } from "../components/States";
import type { Episode, Show } from "../domain/types";
import { runBatch, summarizeBatch } from "../lib/batch";
import { messageOf, type Item } from "../lib/entity";
import { formatClock, formatDate, plural } from "../lib/format";
import { deleteBlob } from "../lib/uploads";
import { useBackend } from "../state/backend";
import { useCatalog } from "../state/catalog";
import { useSelection } from "../state/useSelection";
import { useDialogs } from "../ui/dialogs";
import { useToast } from "../ui/toast";
import { EpisodeDialog } from "./EpisodeDialog";
import { ShowDialog } from "./ShowDialog";

type ShowDialogState = { mode: "create" } | { mode: "edit"; show: Item<Show> } | null;
type EpisodeDialogState = { mode: "create" } | { mode: "edit"; episode: Item<Episode> } | null;

export function PodcastStudio({ actionsSlot }: { actionsSlot: HTMLElement | null }) {
  const backend = useBackend();
  const catalog = useCatalog();
  const dialogs = useDialogs();
  const toast = useToast();

  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [showDialog, setShowDialog] = useState<ShowDialogState>(null);
  const [episodeDialog, setEpisodeDialog] = useState<EpisodeDialogState>(null);

  const selected =
    catalog.showById.get(selectedId ?? "") ?? catalog.shows[0] ?? null;
  const episodes = useMemo(
    () => (selected ? catalog.episodes.filter((episode) => episode.showId === selected.id) : []),
    [catalog.episodes, selected],
  );
  const episodeOrder = useMemo(() => episodes.map((episode) => episode.id), [episodes]);
  const selection = useSelection(episodeOrder);
  const [busy, setBusy] = useState<string | null>(null);

  async function deleteSelectedEpisodes() {
    const chosen = selection
      .selected()
      .map((id) => catalog.episodeById.get(id))
      .filter((episode) => episode !== undefined);
    if (chosen.length === 0) return;
    const confirmed = await dialogs.confirm({
      title: `Delete ${chosen.length} ${chosen.length === 1 ? "episode" : "episodes"}`,
      message: "The episodes and their audio files will be permanently deleted. This can't be undone.",
      confirmLabel: `Delete ${chosen.length}`,
      danger: true,
    });
    if (!confirmed) return;
    setBusy(`Deleting… 0/${chosen.length}`);
    try {
      const result = await runBatch(
        chosen,
        async (episode) => {
          await backend.stores.episodes.delete(episode.id);
          await deleteBlob(backend.api, episode.audio);
        },
        { concurrency: 3, onProgress: (done, total) => setBusy(`Deleting… ${done}/${total}`) },
      );
      await catalog.reload();
      selection.clear();
      toast.notify(summarizeBatch(result, "Deleted", "episode"));
    } catch (e) {
      toast.notify(messageOf(e));
    } finally {
      setBusy(null);
    }
  }

  async function deleteShow(show: Item<Show>) {
    const confirmed = await dialogs.confirm({
      title: "Delete show",
      message: `“${show.title}” will be deleted.`,
      confirmLabel: "Delete",
      danger: true,
    });
    if (!confirmed) return;
    try {
      await backend.stores.shows.delete(show.id);
      await deleteBlob(backend.api, show.cover);
      setSelectedId(null);
      await catalog.reload();
      toast.notify("Show deleted");
    } catch (e) {
      toast.notify(messageOf(e));
    }
  }

  async function deleteEpisode(episode: Item<Episode>) {
    const confirmed = await dialogs.confirm({
      title: "Delete episode",
      message: `“${episode.title}” and its audio file will be permanently deleted.`,
      confirmLabel: "Delete",
      danger: true,
    });
    if (!confirmed) return;
    try {
      await backend.stores.episodes.delete(episode.id);
      await deleteBlob(backend.api, episode.audio);
      await catalog.reload();
      toast.notify("Episode deleted");
    } catch (e) {
      toast.notify(messageOf(e));
    }
  }

  return (
    <div className="stack-lg">
      {actionsSlot &&
        createPortal(
          <button className="btn btn-primary" onClick={() => setShowDialog({ mode: "create" })}>
            <Plus size={18} />
            New show
          </button>,
          actionsSlot,
        )}

      {catalog.shows.length === 0 ? (
        <EmptyState title="No shows yet">
          Create a show first, then upload episodes to it.
        </EmptyState>
      ) : (
        <div className="split">
          <nav className="show-list" aria-label="Shows">
            {catalog.shows.map((show) => (
              <button
                key={show.id}
                className={show.id === selected?.id ? "show-item show-item-on" : "show-item"}
                onClick={() => setSelectedId(show.id)}
              >
                <Cover blob={show.cover} seed={show.id} kind="podcast" className="cover-md" />
                <span className="row-text">
                  <span className="row-title">{show.title}</span>
                  <span className="row-sub">
                    {plural(catalog.episodes.filter((e) => e.showId === show.id).length, "episode")}
                  </span>
                </span>
              </button>
            ))}
          </nav>

          {selected && (
            <section className="show-detail">
              <header className="show-detail-head">
                <div className="row-text">
                  <h3 className="table-title">{selected.title}</h3>
                  <span className="dim">{selected.author}</span>
                </div>
                <div className="row-actions">
                  <button className="btn btn-primary" onClick={() => setEpisodeDialog({ mode: "create" })}>
                    <Upload size={18} />
                    Upload episode
                  </button>
                  <button
                    className="icon-btn"
                    aria-label={`Edit ${selected.title}`}
                    onClick={() => setShowDialog({ mode: "edit", show: selected })}
                  >
                    <Pencil size={18} />
                  </button>
                  <button
                    className="icon-btn"
                    aria-label={`Delete ${selected.title}`}
                    title={episodes.length > 0 ? "Delete its episodes first" : undefined}
                    disabled={episodes.length > 0}
                    onClick={() => void deleteShow(selected)}
                  >
                    <Trash2 size={18} />
                  </button>
                </div>
              </header>

              {episodes.length === 0 ? (
                <EmptyState title="No episodes yet">Upload the first episode of this show.</EmptyState>
              ) : (
                <div className="table-wrap">
                  <table className="table">
                    <thead>
                      <tr>
                        <th className="cell-check">
                          <input
                            type="checkbox"
                            aria-label="Select all episodes"
                            checked={selection.allSelected}
                            ref={(element) => {
                              if (element) element.indeterminate = selection.count > 0 && !selection.allSelected;
                            }}
                            onChange={() => (selection.allSelected ? selection.clear() : selection.setAll())}
                          />
                        </th>
                        <th>Episode</th>
                        <th>Published</th>
                        <th>Length</th>
                        <th />
                      </tr>
                    </thead>
                    <tbody>
                      {episodes.map((episode) => (
                        <tr key={episode.id} className={selection.has(episode.id) ? "tr-selected" : undefined}>
                          <td className="cell-check">
                            <input
                              type="checkbox"
                              aria-label={`Select ${episode.title}`}
                              checked={selection.has(episode.id)}
                              onChange={() => {}}
                              onClick={(event) => selection.toggle(episode.id, event.shiftKey)}
                            />
                          </td>
                          <td>
                            {episode.season !== undefined && episode.episodeNumber !== undefined && (
                              <span className="dim">
                                S{episode.season} E{episode.episodeNumber}{" "}
                              </span>
                            )}
                            {episode.title}
                          </td>
                          <td>{formatDate(episode.publishedAt)}</td>
                          <td>{formatClock(episode.durationSec)}</td>
                          <td className="cell-actions">
                            <button
                              className="icon-btn"
                              aria-label={`Edit ${episode.title}`}
                              onClick={() => setEpisodeDialog({ mode: "edit", episode })}
                            >
                              <Pencil size={18} />
                            </button>
                            <button
                              className="icon-btn"
                              aria-label={`Delete ${episode.title}`}
                              onClick={() => void deleteEpisode(episode)}
                            >
                              <Trash2 size={18} />
                            </button>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </section>
          )}
        </div>
      )}

      <SelectionBar
        count={selection.count}
        total={episodes.length}
        onSelectAll={selection.setAll}
        onClear={selection.clear}
        busy={busy}
      >
        <button className="btn btn-danger btn-sm" onClick={() => void deleteSelectedEpisodes()}>
          <Trash2 size={15} />
          Delete
        </button>
      </SelectionBar>

      {showDialog && (
        <ShowDialog
          show={showDialog.mode === "edit" ? showDialog.show : undefined}
          onClose={() => setShowDialog(null)}
          onSaved={setSelectedId}
        />
      )}
      {episodeDialog && selected && (
        <EpisodeDialog
          show={selected}
          episode={episodeDialog.mode === "edit" ? episodeDialog.episode : undefined}
          onClose={() => setEpisodeDialog(null)}
        />
      )}
    </div>
  );
}
