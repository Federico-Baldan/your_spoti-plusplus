export type SpotifyKind = "track" | "artist" | "album" | "playlist";

/** Page of an item on open.spotify.com. */
export function spotifyUrl(kind: SpotifyKind, id: string): string {
  return `https://open.spotify.com/${kind}/${encodeURIComponent(id)}`;
}
