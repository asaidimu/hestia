import type { CollectionMeta } from "@asaidimu/hestia";
import { COLLECTIONS } from "../domain/names";

/**
 * Hestia requires a collection to exist, with a schema, before documents can
 * be stored in it. This module declares one schema per collection.
 *
 * The SDK does not re-export its schema types, so they are derived from
 * `CollectionMeta` rather than imported from a transitive dependency.
 */
export type SchemaDefinition = CollectionMeta["schema"];
type FieldDefinition = SchemaDefinition["fields"][string];

/** The field kinds this app needs. */
type Kind =
  | "string"
  | "integer"
  | "number"
  | "boolean"
  | "blobRef"
  | "stringArray";

interface FieldSpec {
  kind: Kind;
  /** Fields are required unless marked optional. */
  optional?: boolean;
  description?: string;
}

const req = (kind: Kind, description?: string): FieldSpec => ({ kind, description });
const opt = (kind: Kind, description?: string): FieldSpec => ({
  kind,
  optional: true,
  description,
});

function toField(name: string, spec: FieldSpec): FieldDefinition {
  const base = {
    name,
    required: !spec.optional,
    ...(spec.description ? { description: spec.description } : {}),
  };
  switch (spec.kind) {
    case "string":
    case "integer":
    case "number":
    case "boolean":
      return { ...base, type: spec.kind };
    case "blobRef":
      return { ...base, type: "object", schema: { id: "blobRef" } };
    case "stringArray":
      return { ...base, type: "array", schema: { type: "string" } };
  }
}

/** Nested schema shared by every field that points at a blob. */
const BLOB_REF_SCHEMA: NonNullable<SchemaDefinition["schemas"]>[string] = {
  name: "blobRef",
  description: "Pointer to a blob: namespace plus key.",
  fields: {
    namespace: { name: "namespace", type: "string", required: true },
    key: { name: "key", type: "string", required: true },
  },
};

function define(
  name: string,
  description: string,
  fields: Record<string, FieldSpec>,
): SchemaDefinition {
  const usesBlobRef = Object.values(fields).some((f) => f.kind === "blobRef");
  return {
    name,
    description,
    version: "1.0.0",
    fields: Object.fromEntries(
      Object.entries(fields).map(([fieldName, spec]) => [
        fieldName,
        toField(fieldName, spec),
      ]),
    ),
    ...(usesBlobRef ? { schemas: { blobRef: BLOB_REF_SCHEMA } } : {}),
  };
}

/** Schema for every collection, keyed by collection name. */
export const SCHEMAS: Record<string, SchemaDefinition> = {
  [COLLECTIONS.artists]: define(COLLECTIONS.artists, "Music artists", {
    name: req("string"),
    bio: opt("string"),
    image: opt("blobRef"),
  }),

  [COLLECTIONS.albums]: define(COLLECTIONS.albums, "Music albums", {
    title: req("string"),
    artistId: req("string", "Envelope id of the artist"),
    year: req("integer"),
    cover: opt("blobRef"),
  }),

  [COLLECTIONS.tracks]: define(COLLECTIONS.tracks, "Music tracks", {
    title: req("string"),
    artistId: req("string", "Envelope id of the artist"),
    albumId: req("string", "Envelope id of the album"),
    trackNumber: req("integer"),
    durationSec: req("number"),
    genre: opt("string"),
    audio: req("blobRef"),
    playCount: req("integer"),
  }),

  [COLLECTIONS.shows]: define(COLLECTIONS.shows, "Podcast shows", {
    title: req("string"),
    author: req("string"),
    description: req("string"),
    language: req("string", "BCP 47 language tag"),
    category: req("string"),
    cover: opt("blobRef"),
    feedUrl: opt("string", "Source RSS feed, if imported"),
  }),

  [COLLECTIONS.episodes]: define(COLLECTIONS.episodes, "Podcast episodes", {
    showId: req("string", "Envelope id of the show"),
    title: req("string"),
    description: req("string"),
    publishedAt: req("string", "ISO 8601 timestamp"),
    durationSec: req("number"),
    season: opt("integer"),
    episodeNumber: opt("integer"),
    audio: req("blobRef"),
  }),

  [COLLECTIONS.playlists]: define(COLLECTIONS.playlists, "User playlists", {
    name: req("string"),
    description: opt("string"),
    ownerId: req("string", "Envelope id of the owning user"),
    isPublic: req("boolean"),
    trackIds: req("stringArray", "Ordered track ids"),
  }),

  [COLLECTIONS.subscriptions]: define(
    COLLECTIONS.subscriptions,
    "User podcast subscriptions",
    {
      userId: req("string"),
      showId: req("string"),
      subscribedAt: req("string", "ISO 8601 timestamp"),
    },
  ),

  [COLLECTIONS.playbackState]: define(
    COLLECTIONS.playbackState,
    "Per-user resume points",
    {
      userId: req("string"),
      mediaKind: req("string", '"track" or "episode"'),
      mediaId: req("string"),
      positionSec: req("number"),
      durationSec: req("number"),
      completed: req("boolean"),
      updatedAt: req("string", "ISO 8601 timestamp"),
    },
  ),

  [COLLECTIONS.likes]: define(COLLECTIONS.likes, "Per-user liked tracks", {
    userId: req("string"),
    trackId: req("string", "Envelope id of the track"),
    likedAt: req("string", "ISO 8601 timestamp"),
  }),

  [COLLECTIONS.playStats]: define(COLLECTIONS.playStats, "Per-user play counts", {
    userId: req("string"),
    mediaKind: req("string", '"track" or "episode"'),
    mediaId: req("string"),
    playCount: req("integer"),
    firstPlayedAt: req("string", "ISO 8601 timestamp"),
    lastPlayedAt: req("string", "ISO 8601 timestamp"),
  }),
};
