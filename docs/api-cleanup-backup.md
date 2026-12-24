# API: Clean up, playlist backup, Rediscover, listening calendar

Errors as everywhere: `{"code": "...", "message": "..."}`.
Times are ISO 8601 in UTC (`2026-12-04T10:00:00.000Z`), days are `YYYY-MM-DD` in the user's time zone.

Spotify errors:
- `400 SPOTIFY_RELOGIN`: no valid Spotify token → "Reconnect Spotify".
- `400 MISSING_SCOPES`: the token lacks permissions (`message` names them) → "Reconnect Spotify".
  Needed: `playlist-read-private playlist-read-collaborative user-library-read user-library-modify playlist-modify-private playlist-modify-public`.

## Common types

```ts
// A song from Spotify (backup, Clean up), independent of the statistics catalog
type TrackRef = {
  id: string
  uri: string                      // spotify:track:<id>
  name: string
  artists: { id: string; name: string }[]
  album: { id: string; name: string; image: string | null }  // image = largest cover URL
  duration_ms: number
}

// A source or playlist. id "liked" = Liked Songs.
type PlaylistRef = {
  id: string
  name: string                     // Liked Songs: the name in the language of the request
  image: string | null
  isLiked: boolean
  owner: { id: string; name: string } | null   // null for liked
  trackCount: number
  url: string | null               // open.spotify.com link (liked: https://open.spotify.com/collection/tracks)
}
```

## Playlist backup

Spotify has no webhooks. Every `PLAYLIST_BACKUP_INTERVAL` (default 6 h) the server checks all playlists of the user:
playlists by `snapshot_id`, Liked Songs by count and first page. A new version is stored only when something changed.
Songs can be read only for own or collaborative playlists (Spotify rule since 02/2026); followed playlists have `readable: false`.
Deleted playlists are kept with all their versions (`deleted: true`).

### `GET /api/backups` (Logged)
```ts
{
  running: boolean                 // a backup is running
  failed: boolean                  // the last run since the server started did not succeed
  lastRunAt: string | null
  nextRunAt: string | null
  missingScopes: string[]          // empty = all fine
  playlists: (PlaylistRef & {
    readable: boolean
    deleted: boolean
    versions: number               // number of stored versions
    writable: boolean              // the user may change the playlist (own, collaborative, liked) → only then "Add removed songs again"
    lastCheckedAt: string | null
    lastChangedAt: string | null   // time of the newest version
  })[]                             // liked first, then own, then followed; each by name
}
```

### `POST /api/backups/run` (Logged)
Starts a backup of all playlists in the background. `202 {"code": "BACKUP_STARTED"}`; when one is running already: `202 {"code": "BACKUP_RUNNING"}`.
Then poll `GET /api/backups` until `running` is false.

### `GET /api/backups/{playlistId}` (Logged)
```ts
{
  playlist: /* as one entry of GET /api/backups */
  versions: {
    id: number
    takenAt: string
    name: string                   // name of the playlist at that time
    trackCount: number
    durationMs: number
    added: number                  // songs added since the version before
    removed: number                // songs removed since the version before
    first: boolean                 // first stored version (added/removed = 0)
    meta: {                        // metadata at that time; {} for versions from before 00003
      description?: string; public?: boolean | null; collaborative?: boolean; image?: string | null
      ownerId?: string; ownerName?: string
      otherItems?: { uri?: string; name?: string; type?: string; added_at?: string; added_by?: string }[]
                                   // entries that are no normal songs (local, episode, removed)
    }                              // a version with added = removed = 0 means: only name, description, image or visibility changed
  }[]                              // newest first
}
```
404 `NOT_FOUND` when there is no backup.

### `GET /api/backups/{playlistId}/versions/{versionId}` (Logged)
```ts
{
  version: /* as above */
  tracks: { position: number; addedAt: string | null; track: TrackRef }[]   // order of the playlist, position 0 = top
  added: TrackRef[]                // compared with the version before (empty for the first)
  removed: TrackRef[]
}
```

### `POST /api/backups/{playlistId}/versions/{versionId}/restore` (Logged)
Body `{"mode": "new"}`: creates a new private playlist "<name> (backup <date>)" with exactly the songs of that version.
Answer `{"playlist": PlaylistRef}`.

Body `{"mode": "readd"}`: adds the songs that were removed with that version (`removed`) to the current playlist again
(Liked Songs: likes them again). Songs that are there already are skipped. Answer `{"added": number}`.
For a deleted playlist or one of somebody else: 400 `NOT_WRITABLE`.

### `GET /api/backups/{playlistId}/versions/{versionId}/export?format=csv|json` (Logged)
File download (`Content-Disposition: attachment`). CSV columns: `position,added_at,track,artists,album,duration_ms,uri`.

## Clean up

Before every analysis the server backs the source up (a new version if something changed). Cleaning up means moving songs
into an archive playlist (first add, then remove from the source). Every action is stored and can be undone.

### `GET /api/cleanup/sources` (Logged)
`PlaylistRef[]`: Liked Songs first, then own and collaborative playlists (only those the user may change), by name.

### `GET /api/cleanup/{sourceId}/tracks` (Logged)
Loads the source live (Liked Songs with more than 1000 songs take a few seconds).
```ts
{
  source: PlaylistRef
  tracks: {
    position: number               // 0 = top
    addedAt: string | null
    track: TrackRef
    plays: number                  // all plays of this song (history, imports too)
    playsSinceAdded: number        // plays since addedAt
    lastPlayedAt: string | null
    skips: number                  // measured skips (skip tracker), anywhere
    skipEvents: number             // measured playbacks (skip tracker), anywhere
    contextSkips: number           // only when played from this source
    contextEvents: number
    duplicateOf: number | null     // position of the first occurrence, when the song is there twice
    // Source of the plays (stored only since contextSince, only live plays from then on):
    sourcePlays: number            // plays started from this source
    otherPlays: number             // plays from other sources (other playlist, album, search, single track)
    otherEvents: number            // skip tracker playbacks outside this source
    otherSkips: number
    historyEvents: number          // entries of the Spotify data export (also < 30 s)
    historySkips: number           // of these skipped (skipped or next button); the export has NO source → always over all sources
    likedElsewhere: boolean        // skipped here >= 2 times and in >= half of the playbacks, heard elsewhere >= 2 times
    playable: boolean              // false: not playable in the country of the Spotify account (Spotify is_playable)
                                   // → suggest "move to another playlist" instead of deleting
  }[]
  skipTrackerSince: string | null  // first measured playback of the user (no skip data before)
  contextSince: string | null      // the source of plays is known from here on
}
```

### `POST /api/cleanup/{sourceId}/apply` (Logged)
```ts
// Body: entries or trackIds, not both; 1 to 10000
{
  entries: {                       // the selected rows
    id: string                     // track.id of the row
    position: number               // position of the row
    copies: number                 // how many rows of the list have this id
  }[]
  trackIds: string[]               // ids only; refused for a song that is in the source more than once
  archive: { playlistId: string } | { createName: string } | null   // null = only remove
}
// Answer
{ actionId: number; archived: number; removed: number; archive: PlaylistRef | null }
```
Only the selected rows leave the source. Spotify removes a song by URI, so every copy of it: when only some copies are
selected, the song is removed and the other copies are added again at their places (they get a new date added).
New archive playlists are private. Songs already in the archive are not added twice.
Errors: 400 `NOT_WRITABLE` (source or archive is not the user's), 400 `MALFORMED` (empty list, archive = source),
409 `SOURCE_CHANGED` (the source is not as the list showed it, or the request does not say which copy is meant;
nothing was changed).

### `POST /api/cleanup/{sourceId}/dedupe` (Logged)
Body `{"trackIds": string[]}`: every song stays exactly once (at the position of its first occurrence). Answer `{"fixed": number}`.
Only for playlists (Liked Songs have no duplicates).

### `GET /api/cleanup/actions` (Logged)
```ts
{
  id: number
  createdAt: string
  source: PlaylistRef              // as at the time of the action (trackCount = 0)
  archive: PlaylistRef | null
  tracks: TrackRef[]
  undoneAt: string | null
  incomplete?: boolean             // the action was interrupted; Undo puts back what is missing
}[]                                // newest first, at most 50
```

### `POST /api/cleanup/actions/{id}/undo` (Logged)
Inserts the songs at their old positions again (Liked Songs: likes them again; Spotify sets the date added anew, so they
are on top) and removes them from the archive. Answer `{"restored": number}`. Undone already: 400 `ALREADY_UNDONE`.

## Rediscover

### `GET /api/rediscover?days=90&minPlays=5&nb=50&offset=0` (LoggedOrGuest)
Songs with at least `minPlays` plays but none in the last `days` days. Sorted by plays.
Limits: days 1–3650, minPlays 1–100000, nb 1–100.
Answer: an array of entries in the format of `GET /api/spotify/top/songs` (`TopSong` in `web/src/api/types.ts`:
`_id, count, duration_ms, track, album, artist, ...`) plus `firstPlayedAt: string` and `lastPlayedAt: string`.
To save it as a playlist use the existing route `POST /api/spotify/playlist/create` with `type: "specific"`.

## Listening calendar

### `GET /api/calendar?year=2026` (LoggedOrGuest)
```ts
{
  year: number
  timezone: string
  years: number[]                  // years with plays, ascending
  days: { date: string; count: number; durationMs: number }[]   // only days with plays, in that year
  totals: { count: number; durationMs: number; activeDays: number }
  topDay: { date: string; count: number; durationMs: number } | null   // in the year, by count
  longestStreak: { start: string; end: string; days: number } | null   // in the year
  longestStreakEver: { start: string; end: string; days: number } | null
  currentStreak: { start: string; end: string; days: number } | null   // ends today or yesterday
}
```
A day counts when at least one play (not blacklisted) falls on it.
Click on a day → the existing `GET /api/spotify/gethistory` with start and end of that day.

## Listening sources ("Where do you listen from?")

The source of a play comes from `recently-played` (field `context`) or, when that is missing, from the skip tracker
(player state during playback). `recently-played` often gives no context (for example for Spotify mixes), the player does.
Stored since migration 00003; `contextSince` = first play with a known source.
Older plays, imports and plays without context and without a skip tracker playback are "unknown".
Types: `collection` (Liked Songs), `playlist`, `album`, `artist`, `show`, `none` (the player had no context: search, single track, radio or autoplay).

```ts
type SourceRef = {
  uri: string                      // "none" for plays without context; "collection" for all Liked Songs contexts
                                   // (spotify:user:<id>:collection and the Spotify playlist "Liked Songs"
                                   //  37i9dQZF… some clients use) = one source
  type: string
  id: string | null                // playlist, album or artist id
  name: string | null              // Liked Songs for collection; null for none or an unknown playlist
  image: string | null
}
```

### `GET /api/sources?start&end&split=month&nb=30` (LoggedOrGuest)
`split`: day | week | month | year (time axis). start/end as for /api/skips (default: everything).
```ts
{
  contextSince: string | null
  totals: { plays: number; known: number; unknown: number }
  byType: { type: string; count: number; durationMs: number }[]           // by count, descending
  sources: (SourceRef & {
    count: number; durationMs: number
    share: number                  // share of totals.known (0..1)
    events: number; skips: number  // skip tracker playbacks in this source (same period)
  })[]                             // top nb by count
  timeline: { date: string; counts: Record<string, number> }[]            // date = start of the period YYYY-MM-DD (weeks start on Monday), counts per type
                                   // periods without plays are missing
}
```

### `GET /api/track/{id}/sources` (LoggedOrGuest)
For the song page: where the song is heard and where it is skipped.
```ts
{
  contextSince: string | null
  skipTrackerSince: string | null
  unknownPlays: number             // plays without a known source
  sources: (SourceRef & { plays: number; events: number; skips: number })[]
  history: {                       // Spotify data export (streaming_history), all time
    entries: number; skips: number
    chosen: number; chosenSkips: number      // started on purpose (reason_start clickrow)
    passive: number; passiveSkips: number    // went on by itself (trackdone, fwdbtn)
  }
}
```

### Extension of `GET /api/skips`
- `songs[].sources: (SourceRef & { events: number; skips: number })[]`: playbacks and skips of the song per source in the period.
- `historyRange: { first: string; last: string } | null`: period of the imported data export (null = no export).
- `historyTotals`: like `history` above, for the period.
- All `skipRate` values are shares 0..1.
- `history: { trackId, trackName, artistName, skipRate, entries, skips, chosen, chosenSkips, passive, passiveSkips,
  track, album, artist }[]`: songs with skips in the data export (also plays < 30 s), nb/offset as for `songs`.
  `track/album/artist` are null when the song is not in the catalog; show `trackName`/`artistName` from the export then.

## Spotify top lists over time

Spotify shows only the current top lists (`/me/top`). The server stores them once a day
(songs and artists, each `short_term` ≈ 4 weeks, `medium_term` ≈ 6 months, `long_term` ≈ 1 year).
A new snapshot is made only when the list changed; `lastCheckedAt` shows until when it stayed the same.
Needs the scope `user-top-read`.

### `GET /api/spotify-top?kind=tracks|artists&range=short_term|medium_term|long_term&snapshot=<id>` (LoggedOrGuest)
Leave `snapshot` out = the newest.
```ts
type TopEntry = {
  rank: number                     // 1 = first place
  id: string; uri: string; name: string
  artists: string[]                // tracks only
  image: string | null
  previousRank: number | null      // place in the snapshot before; null = new in the list
  bestRank: number                 // best place up to this snapshot
  firstSeenAt: string              // first snapshot with this entry
}
{
  kind: string; timeRange: string
  missingScopes: string[]          // not empty → "Reconnect Spotify"
  snapshots: { id: number; takenAt: string; lastCheckedAt: string; count: number }[]   // newest first
  current: { id: number; takenAt: string; lastCheckedAt: string; count: number } | null // null = none stored yet
  entries: TopEntry[]              // in rank order
  dropped: TopEntry[]              // in the snapshot before, not any more (rank = old place)
}
```
404 `NOT_FOUND` for an unknown `snapshot`.

## Track relinking (playable id)

Without `market` Spotify returns Liked Songs and playlists with the id stored in the list. When that version cannot be
played in the user's country (for example `4VUxfs0iuo9AN9vRDKfTjl`, "this song could not be played"), with
`market=from_token` there is a playable version (`4xtgEsu86GVlUmWj8bgn90`) and the stored id is in `linked_from`.
Plays from `recently-played` always have the playable id.

- Backup and Clean up load with `market=from_token`.
- Backup versions still store the **stored** id (`id`), plus `play_id` when Spotify redirects.
  So the version history shows no changes that are none.
- Clean up: `track.id`/`track.uri` are the **playable** id; plays, skips and export entries count the playable and the
  stored id. `apply`/`dedupe` accept both ids and always write to Spotify with the stored id (according to Spotify,
  removing works only with the original URI from `linked_from`).
- The MCP tools `liked_songs`/`get_playlist` still load without `market` (the ids fit `remove_*`).

The answer of `GET /api/cleanup/{id}/tracks` also has `country` (country of the Spotify account, for example `"PH"`,
or `null`). Availability (`playable`, playable id) depends on this country, not on the location.

## Playing

`POST /api/spotify/play` `{ "id": "<track id>" }` asks Spotify with `market=from_token` for the version that is playable
in the account's country and plays that one (also for songs that are not in the app's catalog). Not playable →
400 with `code: "NOT_PLAYABLE"`. `{ "id": "<artist id>", "type": "artist" }` plays an artist,
`"type": "album"` an album.

## One listening source in detail

`GET /api/sources/detail?uri=<uri from /api/sources>&start&end&split=day|week|month|year&nb=1..500` (default 100)

```ts
{
  source: { uri, type, id, name, image, count, durationMs, share, events, skips } // as in /api/sources
  contextSince: string | null
  firstPlayedAt: string | null, lastPlayedAt: string | null   // in the period
  tracks: number                                              // different songs from the source
  timeline: { date: string, count: number }[]
  hours: number[]                                             // 24 values, plays per hour (user's time zone)
  songs: SourceSong[]        // most played first, also songs only the skip tracker measured
  mostSkipped: SourceSong[]  // from 2 playbacks on, highest skip rate first (at most 20)
  artists: { artist: LightArtist, plays: number }[]           // top 10
}
SourceSong = { track, album, artist (light docs or null), trackId, plays, events, skips, lastPlayedAt }
```
