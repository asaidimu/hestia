/**
 * Domain model for the music + podcast service.
 *
 * These are the *payload* shapes stored in Hestia collections. Hestia wraps
 * every stored document in an envelope (`_id_`, `_metadata_`), and the SDK
 * exposes `id()` / `metadata()` accessors on returned documents, so ids are
 * never duplicated inside the payloads below. Relations are stored as the
 * related document's envelope id (e.g. `Track.albumId`).
 *
 * Binary assets (audio, artwork) are never embedded. They are referenced by
 * {@link BlobRef} (namespace + key) so the server base URL can change without
 * rewriting stored data.
 */

/** Pointer to a blob in a Hestia blob namespace. */
export interface BlobRef {
  namespace: string;
  key: string;
}

/** The kinds of media the player can play. */
export type MediaKind = "track" | "episode";

/* ----------------------------------------------------------------------------
 * Music catalogue: artist -> album -> track
 * ------------------------------------------------------------------------- */

export interface Artist {
  name: string;
  bio?: string;
  image?: BlobRef;
}

export interface Album {
  title: string;
  artistId: string;
  /** Release year, e.g. 2024. */
  year: number;
  cover?: BlobRef;
}

export interface Track {
  title: string;
  artistId: string;
  albumId: string;
  /** 1-based position within the album. */
  trackNumber: number;
  durationSec: number;
  genre?: string;
  audio: BlobRef;
  playCount: number;
}

/* ----------------------------------------------------------------------------
 * Podcasts: show -> episode
 * ------------------------------------------------------------------------- */

export interface Show {
  title: string;
  author: string;
  description: string;
  /** BCP 47 language tag, e.g. "en" or "sw". */
  language: string;
  category: string;
  cover?: BlobRef;
  /** Original RSS feed, when the show was imported rather than created here. */
  feedUrl?: string;
}

export interface Episode {
  showId: string;
  title: string;
  description: string;
  /** ISO 8601 timestamp. */
  publishedAt: string;
  durationSec: number;
  season?: number;
  episodeNumber?: number;
  audio: BlobRef;
}

/* ----------------------------------------------------------------------------
 * User-owned data
 * ------------------------------------------------------------------------- */

export interface Playlist {
  name: string;
  description?: string;
  /** Envelope id of the owning user. */
  ownerId: string;
  isPublic: boolean;
  /** Ordered track ids. */
  trackIds: string[];
}

export interface Subscription {
  userId: string;
  showId: string;
  /** ISO 8601 timestamp. */
  subscribedAt: string;
}

/**
 * Resume point for one piece of media for one user. Written on pause, on
 * track change, and periodically during playback, never every tick.
 */
export interface PlaybackState {
  userId: string;
  mediaKind: MediaKind;
  mediaId: string;
  positionSec: number;
  durationSec: number;
  completed: boolean;
  /** ISO 8601 timestamp. */
  updatedAt: string;
}

/** A track a listener has liked. One document per user and track. */
export interface Like {
  userId: string;
  trackId: string;
  /** ISO 8601 timestamp. */
  likedAt: string;
}

/**
 * How often one listener has played one piece of media. One document per user
 * and media item, updated in place, so the app can load it all at startup and
 * answer "most played", "recently played" and "never played" without
 * scanning a play log.
 */
export interface PlayStat {
  userId: string;
  mediaKind: MediaKind;
  mediaId: string;
  playCount: number;
  /** ISO 8601 timestamp. */
  firstPlayedAt: string;
  /** ISO 8601 timestamp. */
  lastPlayedAt: string;
}
