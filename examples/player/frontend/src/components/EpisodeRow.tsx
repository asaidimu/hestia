import { Link } from "react-router";
import { ListEnd, Play } from "lucide-react";
import type { Episode } from "../domain/types";
import type { Item } from "../lib/entity";
import { formatClock, formatDate, formatTotal } from "../lib/format";
import { useCatalog } from "../state/catalog";
import { usePlayerEngine } from "../state/PlayerProvider";
import { useMediaActions, useNowPlaying } from "../state/useMedia";
import { Menu } from "../ui/Menu";
import { Cover } from "./Cover";
import { PlayButton } from "./PlayButton";

interface EpisodeRowProps {
  episode: Item<Episode>;
  showShow?: boolean;
}

export function EpisodeRow({ episode, showShow }: EpisodeRowProps) {
  const catalog = useCatalog();
  const engine = usePlayerEngine();
  const actions = useMediaActions();
  const { current, playing, loading } = useNowPlaying("episode", episode.id);

  const show = catalog.showById.get(episode.showId);
  const saved = catalog.progressByMedia.get(`episode:${episode.id}`);
  const finished = saved?.completed === true;
  const remaining =
    saved && !finished && episode.durationSec > 0
      ? Math.max(0, episode.durationSec - saved.positionSec)
      : null;
  const fraction =
    saved && !finished && episode.durationSec > 0 ? saved.positionSec / episode.durationSec : 0;

  function play() {
    if (current) engine.togglePlay();
    else actions.playEpisodes([episode]);
  }

  return (
    <article className={current ? "episode episode-current" : "episode"}>
      {showShow && <Cover blob={show?.cover} seed={episode.showId} kind="podcast" className="cover-md" />}
      <div className="episode-body">
        {showShow && show && (
          <Link className="episode-show" to={`/show/${show.id}`}>
            {show.title}
          </Link>
        )}
        <h3 className="episode-title">{episode.title}</h3>
        {episode.description && <p className="episode-desc">{episode.description}</p>}
        <div className="episode-foot">
          <PlayButton
            playing={playing}
            loading={loading}
            onClick={play}
            label={playing || loading ? `Pause ${episode.title}` : `Play ${episode.title}`}
          />
          <span className="dim">{formatDate(episode.publishedAt)}</span>
          <span className="dim">
            {finished
              ? "Played"
              : remaining !== null
                ? `${formatTotal(remaining)} left`
                : formatClock(episode.durationSec)}
          </span>
          {fraction > 0 && (
            <span className="episode-progress" aria-hidden="true">
              <span style={{ width: `${Math.min(1, fraction) * 100}%` }} />
            </span>
          )}
        </div>
      </div>
      <Menu
        label={`More options for ${episode.title}`}
        entries={[
          { label: "Add to queue", icon: <ListEnd size={16} />, onSelect: () => actions.enqueueEpisode(episode) },
          { label: "Play next", icon: <Play size={16} />, onSelect: () => actions.playNextEpisode(episode) },
        ]}
      />
    </article>
  );
}
