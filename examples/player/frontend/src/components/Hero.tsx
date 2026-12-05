import type { CSSProperties } from "react";
import { Link } from "react-router";
import { Play } from "lucide-react";
import type { Album } from "../domain/types";
import type { Item } from "../lib/entity";
import { plural } from "../lib/format";
import { useCatalog } from "../state/catalog";
import { useCoverColor } from "../state/useCoverColor";
import { useMediaActions } from "../state/useMedia";
import { Cover } from "./Cover";

/** The featured release on Home: big artwork, tinted by the cover, with a play button. */
export function AlbumHero({ album }: { album: Item<Album> }) {
  const catalog = useCatalog();
  const actions = useMediaActions();
  const tint = useCoverColor(album.cover, album.id);
  const artist = catalog.artistById.get(album.artistId);
  const tracks = catalog.tracks
    .filter((track) => track.albumId === album.id)
    .sort((a, b) => a.trackNumber - b.trackNumber);

  return (
    <section className="hero" style={{ "--tint": tint } as CSSProperties} aria-label="Featured album">
      <Cover blob={album.cover} seed={album.id} className="cover-hero-card" />
      <div className="hero-text">
        <p className="page-kind">Latest release</p>
        <h2 className="hero-title">{album.title}</h2>
        <p className="hero-sub">
          {artist ? <Link to={`/artist/${artist.id}`}>{artist.name}</Link> : "Unknown artist"}
          <span>{album.year}</span>
          <span>{plural(tracks.length, "song")}</span>
        </p>
        <div className="hero-actions">
          <button
            className="btn btn-primary btn-lg"
            onClick={() => actions.playTracks(tracks)}
            disabled={tracks.length === 0}
          >
            <Play size={18} fill="currentColor" />
            Play
          </button>
          <Link className="btn btn-outline btn-lg" to={`/album/${album.id}`}>
            View album
          </Link>
        </div>
      </div>
    </section>
  );
}
