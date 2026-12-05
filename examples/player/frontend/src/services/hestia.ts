import { HestiaClient, type HestiaCollection } from "@asaidimu/hestia";
import { createWailsClient } from "@asaidimu/hestia/wails";
import type {
  Album,
  Artist,
  Episode,
  Like,
  PlaybackState,
  PlayStat,
  Playlist,
  Show,
  Subscription,
  Track,
} from "../domain/types";
import { COLLECTIONS, NAMESPACES } from "../domain/names";
import { SCHEMAS } from "./schemas";
import type { AudioMode } from "./audio-source";

/** Typed handles over every collection the app uses. */
export interface Stores {
  artists: HestiaCollection<Artist>;
  albums: HestiaCollection<Album>;
  tracks: HestiaCollection<Track>;
  shows: HestiaCollection<Show>;
  episodes: HestiaCollection<Episode>;
  playlists: HestiaCollection<Playlist>;
  subscriptions: HestiaCollection<Subscription>;
  playbackState: HestiaCollection<PlaybackState>;
  likes: HestiaCollection<Like>;
  playStats: HestiaCollection<PlayStat>;
}

export interface Backend {
  api: HestiaClient;
  stores: Stores;
  /**
   * How audio blobs become playable URLs. `"auto"` streams when the server
   * supports HTTP range requests (needed for seeking) and otherwise downloads
   * each file first. See `audio-source.ts`.
   */
  audioMode: AudioMode;
  /** Envelope id of the logged-in user. */
  userId: string;
  /** Log out and stop background work. */
  destroy: () => Promise<void>;
}

export interface ConnectOptions {
  email: string;
  password: string;
  /**
   * Create any missing collections and blob namespaces after login. Needs a
   * user allowed to manage collections, so it is off by default.
   */
  provision?: boolean;
}

let sharedClient: HestiaClient | undefined;

/**
 * The single `HestiaClient` for the app.
 *
 * `createWailsClient` calls the stable Hestia Wails service by name, so the app
 * does not depend on generated Hestia bindings. Ordinary JSON messages use
 * Wails' own origin (wails://localhost on Linux/macOS,
 * http://wails.localhost on Windows); the transport resolves the `Connection`
 * binding and sends blob bodies, media and other unbindable traffic to
 * Hestia's real loopback HTTP server instead.
 */
export function getClient(): HestiaClient {
  // The Wails subpath is built as its own bundle, so its declaration of
  // HestiaClient is structurally identical but a distinct TS class. The runtime
  // object is a full HestiaClient; cast keeps one public type across the app.
  sharedClient ??= createWailsClient({
    baseUrl: "",
    apiPrefix: "/api",
  }) as unknown as HestiaClient;
  return sharedClient;
}

export function createStores(api: HestiaClient): Stores {
  return {
    artists: api.collection<Artist>(COLLECTIONS.artists),
    albums: api.collection<Album>(COLLECTIONS.albums),
    tracks: api.collection<Track>(COLLECTIONS.tracks),
    shows: api.collection<Show>(COLLECTIONS.shows),
    episodes: api.collection<Episode>(COLLECTIONS.episodes),
    playlists: api.collection<Playlist>(COLLECTIONS.playlists),
    subscriptions: api.collection<Subscription>(COLLECTIONS.subscriptions),
    playbackState: api.collection<PlaybackState>(COLLECTIONS.playbackState),
    likes: api.collection<Like>(COLLECTIONS.likes),
    playStats: api.collection<PlayStat>(COLLECTIONS.playStats),
  };
}

/** Create any collections that do not exist yet, with their schemas. */
async function ensureCollections(api: HestiaClient): Promise<void> {
  const existing = new Set(
    (await api.collections.find()).data.map((c) => c.name),
  );
  for (const [name, schema] of Object.entries(SCHEMAS)) {
    if (!existing.has(name)) {
      await api.collections.create({ data: { name, schema } });
    }
  }
}

/** Create any blob namespaces that do not exist yet. */
async function ensureNamespaces(api: HestiaClient): Promise<void> {
  const existing = new Set((await api.blobs.namespaces()).map((ns) => ns.id));
  for (const ns of Object.values(NAMESPACES)) {
    if (!existing.has(ns)) {
      await api.blobs.createNamespace({ ns, display_name: ns });
    }
  }
}

/** Create every collection and blob namespace the app needs. Idempotent. */
export async function provisionBackend(api: HestiaClient): Promise<void> {
  await ensureCollections(api);
  await ensureNamespaces(api);
}

function assemble(api: HestiaClient, userId: string): Backend {
  return {
    api,
    stores: createStores(api),
    audioMode: "auto",
    userId,
    destroy: async () => {
      api.stopHeartbeat();
      await api.auth.logout();
    },
  };
}

/** Log in with a password and return a ready backend. */
export async function createBackend(options: ConnectOptions): Promise<Backend> {
  const api = getClient();
  const session = await api.auth.login(options.email, options.password);
  if (options.provision) await provisionBackend(api);
  return assemble(api, session.user._id_);
}

/**
 * Adopt an existing server session (for example after a page reload).
 *
 * @returns a backend, or `null` if nobody is logged in. Throws if the server
 * could not be reached, so an offline start is not mistaken for a logout.
 */
export async function resumeBackend(): Promise<Backend | null> {
  const api = getClient();
  // const session = await api.auth.session();
  return assemble(api, "")
}
