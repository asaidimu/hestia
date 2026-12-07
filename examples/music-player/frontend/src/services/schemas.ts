import { s, type SchemaDefinition } from "@asaidimu/anansi";
import { COLLECTIONS } from "../domain/names";

/**
 * Hestia requires a collection to exist, with a schema, before documents can
 * be stored in it. One `s.define(...)` per collection, using the Anansi
 * schema builder so rule violations surface at module load, not at write time.
 */

/** Shared blob pointer — one builder reused across every collection. */
const blobRef = s
  .object()
  .named("blobRef")
  .description("Pointer to a blob: namespace plus key.")
  .fields({
    namespace: s.string().required(),
    key: s.string().required(),
  });

const str = s.string;
const int = s.integer;
const num = s.number;
const bool = s.boolean;
const strs = () => s.array(s.string());

export const SCHEMAS: Record<string, SchemaDefinition> = {
  [COLLECTIONS.artists]: s
    .define(COLLECTIONS.artists, "Music artists")
    .version("1.0.0")
    .fields({
      name: str().required(),
      bio: str(),
      image: blobRef,
    })
    .index("idx_name", {
      type: "unique",
      fields: ["name"],
    })
    .build(),

  [COLLECTIONS.albums]: s
    .define(COLLECTIONS.albums, "Music albums")
    .version("1.0.0")
    .fields({
      title: str().required(),
      artistId: str().description("Envelope id of the artist").required(),
      year: int().required(),
      cover: blobRef,
    })
    .build(),

  [COLLECTIONS.tracks]: s
    .define(COLLECTIONS.tracks, "Music tracks")
    .version("1.0.0")
    .fields({
      title: str().required(),
      artistId: str().description("Envelope id of the artist").required(),
      albumId: str().description("Envelope id of the album").required(),
      trackNumber: int().required(),
      durationSec: num().required(),
      genre: str(),
      audio: blobRef.required(),
      playCount: int().required(),
    })
    .build(),

  [COLLECTIONS.shows]: s
    .define(COLLECTIONS.shows, "Podcast shows")
    .version("1.0.0")
    .fields({
      title: str().required(),
      author: str().required(),
      description: str().required(),
      language: str().description("BCP 47 language tag").required(),
      category: str().required(),
      cover: blobRef,
      feedUrl: str().description("Source RSS feed, if imported"),
    })
    .build(),

  [COLLECTIONS.episodes]: s
    .define(COLLECTIONS.episodes, "Podcast episodes")
    .version("1.0.0")
    .fields({
      showId: str().description("Envelope id of the show").required(),
      title: str().required(),
      description: str().required(),
      publishedAt: str().description("ISO 8601 timestamp").required(),
      durationSec: num().required(),
      season: int(),
      episodeNumber: int(),
      audio: blobRef.required(),
    })
    .build(),

  [COLLECTIONS.playlists]: s
    .define(COLLECTIONS.playlists, "User playlists")
    .version("1.0.0")
    .fields({
      name: str().required(),
      description: str(),
      ownerId: str().description("Envelope id of the owning user").required(),
      isPublic: bool().required(),
      trackIds: strs().description("Ordered track ids").required(),
    })
    .build(),

  [COLLECTIONS.subscriptions]: s
    .define(COLLECTIONS.subscriptions, "User podcast subscriptions")
    .version("1.0.0")
    .fields({
      userId: str().required(),
      showId: str().required(),
      subscribedAt: str().description("ISO 8601 timestamp").required(),
    })
    .build(),

  [COLLECTIONS.playbackState]: s
    .define(COLLECTIONS.playbackState, "Per-user resume points")
    .version("1.0.0")
    .fields({
      userId: str().required(),
      mediaKind: str().description('"track" or "episode"').required(),
      mediaId: str().required(),
      positionSec: num().required(),
      durationSec: num().required(),
      completed: bool().required(),
      updatedAt: str().description("ISO 8601 timestamp").required(),
    })
    .build(),

  [COLLECTIONS.likes]: s
    .define(COLLECTIONS.likes, "Per-user liked tracks")
    .version("1.0.0")
    .fields({
      userId: str().required(),
      trackId: str().description("Envelope id of the track").required(),
      likedAt: str().description("ISO 8601 timestamp").required(),
    })
    .build(),

  [COLLECTIONS.playStats]: s
    .define(COLLECTIONS.playStats, "Per-user play counts")
    .version("1.0.0")
    .fields({
      userId: str().required(),
      mediaKind: str().description('"track" or "episode"').required(),
      mediaId: str().required(),
      playCount: int().required(),
      firstPlayedAt: str().description("ISO 8601 timestamp").required(),
      lastPlayedAt: str().description("ISO 8601 timestamp").required(),
    })
    .build(),
};
