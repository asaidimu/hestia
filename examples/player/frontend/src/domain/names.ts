/** Collection names, kept in one place so they are never typo'd. */
export const COLLECTIONS = {
  artists: "artists",
  albums: "albums",
  tracks: "tracks",
  shows: "shows",
  episodes: "episodes",
  playlists: "playlists",
  subscriptions: "subscriptions",
  playbackState: "playback_state",
  likes: "likes",
  playStats: "play_stats",
} as const;

/** Blob namespaces. */
export const NAMESPACES = {
  audio: "audio",
  artwork: "artwork",
} as const;
