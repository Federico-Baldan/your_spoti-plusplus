# Configuration reference

The app reads environment variables. With Docker Compose they go in `.env` (template: [`.env.example`](../.env.example)); run `docker compose up -d` after a change. A wrong value stops the start with a message in `docker compose logs app`.

## Required

| Variable | Meaning |
|---|---|
| `SPOTIFY_CLIENT_ID`, `SPOTIFY_CLIENT_SECRET` | Credentials of your app in the Spotify Developer Dashboard ([how to create it](../README.md#1-create-your-spotify-app)). |
| `SESSION_KEY` | At least 32 characters, for example from `openssl rand -hex 32`. It is mixed into the stored hashes of sessions and API keys, MCP tokens are signed and the Spotify tokens of the accounts are encrypted with keys derived from it. Keep it: after a change all of those are invalid, and each account has to log in again before its listening is recorded. |
| `DATABASE_URL` | PostgreSQL connection string. Compose builds it from `POSTGRES_PASSWORD`; set it yourself only without Compose. |

## Address and time

| Variable | Default | Meaning |
|---|---|---|
| `BASE_URL` | `http://127.0.0.1:8080` (Compose requires you to set it) | The address people open, without a trailing slash. The Spotify redirect URI is `BASE_URL/api/oauth/spotify/callback`. With `https://` the cookies are marked secure and named `__Host-…`, so no other host of your domain can set them. Plain `http://` on an address other than `127.0.0.1` or `localhost` works, but the app warns at startup: nothing is encrypted. |
| `HTTP_ADDR` | `:8080` | Address the app listens on inside the container or on the host. |
| `TZ` | `Europe/Rome` | Time zone of the log times, of quiet hours, and the default zone for statistics (an IANA name such as `America/New_York`). An old name such as `US/Eastern` or `Asia/Calcutta` counts as the zone it stands for; an unknown name stops the app at start. With Docker Compose the database also takes this zone for its own log, when it is first created. |
| `REPORTS_URL` | empty | A second host name for listening reports, pointing to the same app. Best on its own domain (for example `https://music-reports.example.net` for an app on `music.example.com`); a sibling subdomain works with `https://` only. It must have another host name than `BASE_URL` (another port is not enough) and no path. Over plain `http://` with a related host name, reports do not keep their own origin, so embedded players do not work. Embedded Spotify players inside a report need it in Chrome. A reverse proxy must pass the `Host` header on (nginx: `proxy_set_header Host $host;`), otherwise reports stay empty. |

## What the server does in the background

Intervals are written like `30s`, `2m` or `6h`.

| Variable | Default | Meaning |
|---|---|---|
| `POLL_INTERVAL` | `10m` | How often recently played songs are fetched. With the skip tracker on they are also fetched shortly after a song ends (at most every 4 minutes). Spotify limits these requests per day: reading every 2 minutes used up the quota. With several accounts both pauses are multiplied by their number, because the quota is shared. |
| `SKIP_TRACKER` | `true` | Watches the player to detect skips. Each account can also turn it off under **Settings → Statistics**. |
| `SKIP_POLL_INTERVAL` | `10s` | How often the player is checked in the first 30 seconds of a song, where most skips happen. Later it is three times as long (at most 30 s), and around the end of the song it is shorter again (3 to 10 s with the default), to see the next one start; with nothing playing, once a minute. A value above 30 s is used as it is. A day with 8 hours of music takes about 2,400 requests per account. Spotify limits requests per developer account, across all its apps. |
| `NEW_RELEASES` | `true` | Looks up releases of followed artists, slowly: up to 30 artists a day, so with more of them a round takes several days. Each account can also turn it off under **Settings → Statistics**. |
| `PLAYLIST_BACKUP_INTERVAL` | `6h` | How often playlists and Liked Songs are backed up. |
| `GENRE_LOOKUP` | `off` | `musicbrainz` asks musicbrainz.org for the genres of artists Spotify gives none for. Only the Spotify addresses of those artists are sent. MusicBrainz genre data is licensed [CC BY-NC-SA 3.0](https://musicbrainz.org/doc/MusicBrainz_Database). |

### Spotify request limits

Spotify gives an app in Development Mode a daily quota per group of requests, shared by all apps of the developer account, and publishes no numbers. So that it is not used up, everything the app does on its own (and every MCP call) has a budget per group over 24 hours and is spaced out; when a budget is spent, that job waits. Clicks in the web app and play, pause and skip commands are never held back. The player state has a budget per account. The counters and any pause Spotify demands are kept in the database across restarts.

Large imports are slow because of this: they use at most half of a budget, 200 lookups a day shared by songs, albums and artists (some 65 to 100 new songs), and wait for the rest. Until it ends, that account cannot start another import. A restart marks a running import as failed; **retry** takes it up from the same place.

The limits are chosen with a margin, but Spotify can change them, and other apps on your developer account use the same quota.

## Notifications

`APPRISE_API_URL`, `APPRISE_CONFIG_KEY`, `APPRISE_URLS` and `APPRISE_TAG`: see [Notifications](notifications.md).

## Other

| Variable | Default | Meaning |
|---|---|---|
| `MCP_REGISTRATION` | `true` | Whether new [MCP clients](mcp.md) can register, which is open to everyone who reaches the server. `false` closes it; clients already connected keep working. |
| `METRICS_TOKEN` | empty | Turns on `/metrics` in Prometheus format. Scrapers send the token as a bearer token. Without it the address answers 404. |
| `IMPORT_DIR` | `/tmp/imports` | Where uploaded data export files wait until the import is done. One upload is at most 500 MB (20 MB per file, 64 KB per entry; real entries are about 1 KB). The files of a failed import are kept for a retry and removed after 7 days, and with the account. Per account, failed imports keep at most 500 MB: the oldest beyond that lose their files when another import fails or starts. With one upload running, an account uses about 1 GB here (more for a short while if the server restarted during an import). |
| `MONGO_URI` | empty | Only for `app import-mongo`, below. |

## Compose only

The app itself does not read these two.

| Variable | Default | Meaning |
|---|---|---|
| `POSTGRES_PASSWORD` | required | Password of the bundled database. Letters and digits only, because it goes into a connection string. PostgreSQL applies it when the volume is created; changing it later does not change the password in the database. |
| `PORT` | `8080` | Port published on the host, a number only. |
| `BIND_ADDRESS` | `127.0.0.1` | Address of the host the port is published on. The default is reachable from the machine itself only; `0.0.0.0` publishes it on every interface. |

## Moving from your_spotify

The app can copy accounts, plays and catalog from the MongoDB of a [your_spotify](https://github.com/Yooooomi/your_spotify) installation. It only reads from MongoDB, and you can run it again: what already exists is kept. The app container has to reach the database.

```sh
docker compose exec app app import-mongo --mongo mongodb://HOST:27017/your_spotify
```
