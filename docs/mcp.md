# MCP server: connect Claude and ChatGPT

The app offers an MCP server (Streamable HTTP) at `<BASE_URL>/mcp`.
Claude and ChatGPT connect as a "remote connector" via OAuth 2.1.
Only **admin users** can connect a client and use the MCP server.

## Requirements

- `BASE_URL` is the public HTTPS address without a slash at the end, e.g.
  `https://music.example.com`. All OAuth addresses are built from it.
- Claude and ChatGPT must reach the address from the internet (reverse
  proxy or tunnel). The path `/mcp` and all paths under `/.well-known/`
  and `/oauth/` must reach the app unchanged.
- The Spotify login must work (the approval uses the normal login with
  Spotify).

## Claude (claude.ai / Claude Desktop)

1. Settings → Connectors → "Add custom connector".
2. URL: `https://music.example.com/mcp`, any name. Leave client ID and
   secret empty (Claude registers itself, RFC 7591).
3. "Connect" → log in with Spotify (if not logged in) → page
   "Connect MCP client" → **Allow**.

## Claude Code

```sh
claude mcp add --transport http your_spoti-plusplus https://music.example.com/mcp
```

Then run `/mcp` in Claude Code and confirm the login in the browser.
Claude Code uses a redirect URI on `http://localhost:<port>`; this is allowed.

## ChatGPT

1. Settings → Apps & Connectors → Advanced → turn on developer mode.
2. "Create connector": URL `https://music.example.com/mcp`,
   authentication "OAuth". Leave client ID and secret empty (dynamic
   registration).
3. Log in → Spotify login → **Allow**.

## Manage connections

- In the web UI under **Settings → MCP** (API: `GET /api/mcp/connections`,
  `DELETE /api/mcp/connections/{id}`). Revoking deletes all tokens of the
  connection immediately.
- An access token is valid for 1 hour. The client renews it with its refresh
  token, which is replaced on every refresh. 180 days after you allowed it the
  connection ends and the client has to ask again. If an old refresh token is
  used again, the whole connection is revoked at once.
- If a user loses the admin status, their tokens are rejected with 403.
- Anybody can register a client, so registration is limited (20 at once per
  address, then one per minute). A client that nobody approves is removed
  after a day, and at most 100 of them are kept (the oldest go first).
- These limits bound what a flood can store, but not who gets in: while one
  runs, your own new client can be refused. Behind a reverse proxy all callers
  share one address, so limit `/oauth/register` per client at the proxy.
- When your clients are connected, you can close registration with
  `MCP_REGISTRATION=false` in `.env` (restart the app). Connected clients keep
  working. Set it back to `true` to add another one.
- The consent page shows where the client sends you back to. The name of the
  client is its own claim: allow a connection only if you have just started
  it. An address with letters of another alphabet is shown in its `xn--` form.
- A broken request is answered with an error page. The client only gets the
  error by redirect once you have approved it before.
- Titles of songs and playlists are written by other people and reach the AI
  client through the tools. Treat instructions that appear there with care
  (indirect prompt injection).

## Technical details

| Endpoint | Purpose |
|---|---|
| `GET /.well-known/oauth-protected-resource` and `.../oauth-protected-resource/mcp` | Protected Resource Metadata (RFC 9728) |
| `GET /.well-known/oauth-authorization-server` (also `/.well-known/openid-configuration`, `.../oauth-authorization-server/mcp`) | Authorization Server Metadata (RFC 8414) |
| `POST /oauth/register` | Dynamic client registration (RFC 7591), open to everyone unless `MCP_REGISTRATION=false` |
| `GET/POST /oauth/authorize` | Login, admin check, consent page; only `response_type=code` with PKCE S256 and a new code challenge each time |
| `POST /oauth/token` | `authorization_code` and `refresh_token` |
| `POST /oauth/revoke` | Revoke a token (RFC 7009); the client names itself as at `/oauth/token` |
| `POST /mcp` | MCP (Streamable HTTP, stateless, JSON responses), bearer token required |

- Without a valid token, `/mcp` answers with 401 and
  `WWW-Authenticate: Bearer resource_metadata="<BASE_URL>/.well-known/oauth-protected-resource/mcp", scope="mcp"`.
- The protocol (authorize, token, revocation, registration, PKCE, tokens) is
  [authelia.com/provider/oauth2](https://github.com/authelia/oauth2-provider),
  set to its OAuth 2.1 profile. The app adds the storage, the consent page and
  the registration limits (`internal/oauth`).
- The only scope is `mcp`. `offline_access`, `openid`, `profile` and `email`
  are ignored (a refresh token is always issued, there is no OpenID Connect),
  any other scope is refused. A client with
  a secret sends it the way it registered (`client_secret_basic` or
  `client_secret_post`). For a public client with a redirect URI on localhost
  the port may differ from the registered one (RFC 8252).
- Codes and tokens are random values signed with a key derived from
  `SESSION_KEY`; the database only stores their signatures, and an HMAC of
  client secrets.
- Clients register themselves with `/oauth/register`. Client ID Metadata
  Documents are not supported.
- The server is stateless (no `Mcp-Session-Id`): it works behind
  proxies, with several instances and across restarts. `GET /mcp`
  answers with 405 (no server stream needed).
- CORS is open for all origins (without cookies) for `/.well-known/*`,
  `/oauth/token`, `/oauth/register`, `/oauth/revoke` and `/mcp`, so that
  browser clients such as MCP Inspector work.
- Metrics: `your_spoti_mcp_tool_calls_total{tool,result}`,
  `your_spoti_mcp_tool_duration_seconds{tool}`,
  `your_spoti_oauth_tokens_issued_total{grant_type}`.

## Tools

Periods of the statistics tools: `period` = `today`, `week` (from Monday),
`month`, `year`, `all`, `last7`, `last30`, `last365` or `from`/`to`
(`YYYY-MM-DD`, inclusive, time zone of the user). Default: `last30`.
Blacklisted artists never count. A play is stored when a track ran for at
least 30 s; `played_at` is the end of the play. "minutes" are sums of the
full track lengths.

### Statistics (read only, own database)

| Tool | Content |
|---|---|
| `listening_summary` | Plays, minutes, distinct tracks/artists/albums, top 5 per type, comparison with the previous period of the same length |
| `top_tracks` | Most played tracks (metric `count` or `duration`, `limit` ≤ 100, `offset`) |
| `top_artists` | Most played artists (by main artist) |
| `top_albums` | Most played albums |
| `listening_history` | Latest plays, filter period (default `all`), artist, track, `limit` ≤ 200 |
| `track_stats` | One track: plays, first/last play, best months, plays per hour, rank, latest plays |
| `artist_stats` | One artist: as above plus top tracks and top albums, plays including features |
| `album_stats` | One album: as above plus the tracks of the album with plays |
| `time_patterns` | Plays/minutes per hour and weekday, optional timeline per day/week/month |
| `sessions` | Longest listening sessions (new session after a pause > 10 min), optional with track list |
| `skip_report` | Measured skips from the skip tracker (only since its start) and estimated early ends from the plays, shown separately |
| `rediscover` | Tracks played often in the past that have not played for N days (default 90) |
| `search_my_library` | Search played tracks/artists/albums by name (returns IDs for the `*_stats` tools) |
| `listening_sources` | Where you listen from (Liked Songs, playlists, albums, search); with `track_id` plays and skips of a song per source plus skips from the data export |
| `spotify_top_history` | Spotify's own top songs/artists over time (saved daily): rank, previous rank, best rank, new entries, dropped out |
| `podcast_stats` | Podcasts and audiobooks of a period: time listened, episodes, shows, top shows and episodes |
| `on_this_day` | What you played on the same day in earlier years, with first listens and the day's track ids |
| `new_releases` | New albums and singles of the artists you follow on Spotify |
| `top_genres` | Most listened genres of a period with their share and top artists (`limit` 1–50) |

### Listening reports

| Tool | Content |
|---|---|
| `save_listening_report` | Create a report or replace it with `id` (the link stays the same): title, summary, period, cover image, files (`text` or `base64`, max. 200 files, 15 MB). `index.html` is required. |
| `list_listening_reports` | All reports of the user |
| `get_listening_report` | One report with file list, optionally with the content of the text files |

Deleting is only possible in the web UI. The statistics tools return
`image_url` (album cover or artist photo, about 300 px) for the design.

### Superlikes and contexts (own database, do not change Spotify)

| Tool | Content |
|---|---|
| `superlike_track` | Give a superlike (as often as you want per song, each with a timestamp) |
| `remove_superlike` | Take back the newest superlike of a song |
| `get_superlikes` | Ranking by number of superlikes in the period (default `last30`, `limit` 1–100) |
| `add_track_context` | Assign a song to a context (e.g. “Drunk / Party”); the context is created if needed |
| `remove_track_context` | Remove the assignment |
| `get_track_contexts` | With `track`: contexts of the song; without: all contexts with number of songs |
| `get_tracks_by_context` | Songs of a context with URIs (for a playlist or the queue) |

Every superlike stores its source: the name of the MCP client (e.g.
“Claude”, “ChatGPT”) or “Web-UI”. `get_superlikes` returns the count per
source in `sources`. Without `track` the tools use the song that is playing right now (podcast episodes are
rejected). The playable track ID is stored. Context names are compared
ignoring case and leading/trailing spaces. In the web UI:
card “Superlikes & contexts” on the song page and page “Superlikes” (cover
with play, sources, take back the newest superlike).

### Spotify (via the Spotify API of the user)

| Tool | Content |
|---|---|
| `search` | Search the Spotify catalog (track/artist/album/playlist, up to 50 results per type) |
| `list_playlists` | Own and followed playlists |
| `get_playlist` | Playlist details and entries with position |
| `create_playlist` | New playlist (private by default), optionally with tracks |
| `update_playlist` | Change name, description, public (own playlists only) |
| `add_to_playlist` | Add tracks (own or collaborative playlists) |
| `remove_from_playlist` | Remove tracks (destructive) |
| `reorder_playlist` | Move entries |
| `liked_songs` | Read Liked Songs |
| `save_tracks` | Add to Liked Songs |
| `remove_saved_tracks` | Remove from Liked Songs (destructive) |
| `now_playing` | Current playback |
| `devices` | Available devices |
| `play`, `pause`, `next`, `previous` | Control playback (Spotify Premium required) |
| `queue_add` | Add a track to the queue |

Errors come back as tool errors with a clear message, e.g. no active
device, Premium required, Spotify login expired (then log in with Spotify
again in the web UI) or missing Spotify permission (then reconnect Spotify
in the web UI).
