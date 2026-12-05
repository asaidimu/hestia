import { useState } from "react";
import { useParams } from "react-router";
import { Check, Plus } from "lucide-react";
import { EmptyState, PageSkeleton } from "../components/States";
import { EpisodeRow } from "../components/EpisodeRow";
import { PageHeader } from "../components/PageHeader";
import { PlayButton } from "../components/PlayButton";
import { messageOf } from "../lib/entity";
import { plural } from "../lib/format";
import { useBackend } from "../state/backend";
import { useCatalog } from "../state/catalog";
import { usePlayerEngine, usePlayerState } from "../state/PlayerProvider";
import { useMediaActions } from "../state/useMedia";
import { useToast } from "../ui/toast";

export function ShowPage() {
  const { id = "" } = useParams();
  const backend = useBackend();
  const catalog = useCatalog();
  const actions = useMediaActions();
  const engine = usePlayerEngine();
  const state = usePlayerState();
  const toast = useToast();
  const [busy, setBusy] = useState(false);

  if (catalog.loading) return <PageSkeleton />;
  const show = catalog.showById.get(id);
  if (!show) return <EmptyState title="Show not found">It may have been removed.</EmptyState>;

  const episodes = catalog.episodes.filter((episode) => episode.showId === show.id);
  const subscription = catalog.subscriptions.find((item) => item.showId === show.id);

  // Resume the most recent unfinished episode, otherwise start the newest.
  const unfinished = episodes.find((episode) => {
    const saved = catalog.progressByMedia.get(`episode:${episode.id}`);
    return saved !== undefined && !saved.completed && saved.positionSec > 5;
  });
  const target = unfinished ?? episodes[0];

  const nowPlaying = state.queue[state.index];
  const showIsCurrent =
    nowPlaying?.kind === "episode" && episodes.some((episode) => episode.id === nowPlaying.mediaId);
  const playing = showIsCurrent && state.status === "playing";

  async function toggleFollow() {
    setBusy(true);
    try {
      if (subscription) {
        await backend.stores.subscriptions.delete(subscription.id);
      } else {
        await backend.stores.subscriptions.create({
          data: {
            userId: backend.userId,
            showId: id,
            subscribedAt: new Date().toISOString(),
          },
        });
      }
      await catalog.reload();
    } catch (error) {
      toast.notify(messageOf(error));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="page page-flush">
      <PageHeader kind="Podcast" title={show.title} seed={show.id} blob={show.cover} coverKind="podcast">
        <span>{show.author}</span>
        <span>{plural(episodes.length, "episode")}</span>
        {show.category && <span>{show.category}</span>}
      </PageHeader>

      <div className="page-actions">
        <PlayButton
          size="lg"
          playing={playing}
          onClick={() => {
            if (showIsCurrent) engine.togglePlay();
            else if (target) actions.playEpisodes([target]);
          }}
          label={playing ? "Pause" : unfinished ? "Resume" : "Play latest episode"}
          disabled={episodes.length === 0}
        />
        <button
          className={subscription ? "btn btn-outline btn-on" : "btn btn-outline"}
          onClick={() => void toggleFollow()}
          disabled={busy}
          aria-pressed={subscription !== undefined}
        >
          {subscription ? <Check size={18} /> : <Plus size={18} />}
          {subscription ? "Following" : "Follow"}
        </button>
      </div>

      {show.description && <p className="page-blurb">{show.description}</p>}

      <section className="shelf">
        <h2 className="shelf-title">Episodes</h2>
        {episodes.length === 0 ? (
          <EmptyState title="No episodes yet">New episodes will appear here.</EmptyState>
        ) : (
          <div className="episodes">
            {episodes.map((episode) => (
              <EpisodeRow key={episode.id} episode={episode} />
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
