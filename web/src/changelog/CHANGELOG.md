# Release notes

Newest version first. your_spoti++ ([GitHub](https://github.com/Federico-Baldan/your_spoti-plusplus/releases)) is derived from [YourSpotify-extended](https://github.com/niclas3332/YourSpotify-extended) by niclas3332, whose releases up to 1.3.0 are listed [there](https://github.com/niclas3332/YourSpotify-extended/releases).

## v2.0.3 · 2026-12-27

Skip tracking needs about a third fewer requests to Spotify.

### Changed

- The skip tracker asks Spotify what is playing every 10 seconds at the start of a song, where most skips happen, every 30 seconds later, and more often again around its end. In a simulation a day with 8 hours of music takes about 2,400 requests instead of 3,600, and about as many skips are found.
- A song counts as skipped only when more than 13 seconds of it are left (before: 10), so that crossfade does not make finished songs look skipped.
- With Automix or a mixed playlist, or after jumping forward inside a song, a finished song can still look skipped.

### Fixed

- A song that played to its end could be counted as skipped when a request to Spotify failed.
- A position that Spotify leaves frozen, or does not send, no longer produces a skip or a restart.

## v2.0.2 · 2026-12-27

Security fixes and fewer requests to Spotify. Updating is recommended.

### Security

- The PostgreSQL driver is updated for its security fixes (pgx 5.14.1).
- Logging in again ends the session the browser had before.
- Guests of a share link no longer receive the account's Spotify id and login expiry.
- Saving the instance settings twice at once can no longer undo one of the changes.
- Deleting an account no longer removes songs that other accounts have marked.
- The MCP consent page lists everything a connected app can do, and the tools that overwrite data are marked as destructive: an assistant may now ask before saving a report or changing a playlist.
- A download of a report that stalls is ended.
- Stronger protection against formulas in CSV exports.

### Fixed

- Two accounts importing at the same time could crash the server.
- A short rate limit of Spotify now holds back the other requests too.
- An answer of Spotify that was cut off could be read as an empty list, and the playlist backup then took every playlist for deleted.
- An import takes songs the app already knows from its own catalogue, and the same song, artist or search is no longer asked twice.
- A backup stopped by Spotify's request limit is no longer shown as failed.
- A waiting import says until when. Playing a song and opening the playlist list answer with the limit after 15 seconds at most, instead of waiting for minutes.
- Playlist names looked up for a page, and the followed artists, stay within the daily budget. A used up budget no longer holds back new releases of the artists already known.
- Backups started with an API key stay within the daily budget.
- A new login is no longer lost when an older one is refused by Spotify at the same moment.
- A rejected Spotify request no longer logs you out of the web app.
- Text the database cannot store is answered with a clear error, and a report with a very long file name can be uploaded.

## v2.0.1 · 2026-12-27

Fixes "Spotify accepts no requests from your app until …" after a few songs: the app's own jobs used up the daily request quota of Spotify.

### Fixed

- New releases asked for the albums of every followed artist at once. It now reads at most 30 artists a day; with many followed artists a round takes several days.
- Recently played songs were fetched every 2 minutes. Now every 10 minutes (`POLL_INTERVAL`), and shortly after a song ends. With several accounts, less often each.
- A song that ran out after a short pause could be recorded as skipped.
- A short page of recently played songs no longer costs a second request.
- The skip tracker no longer asks Spotify for a song that the player state already contained, and checks an idle player every minute.

### New

- A daily request budget per kind of request for everything the app does on its own, including MCP calls, kept across restarts together with the pauses Spotify demands. Clicks in the app and player commands are never held back.
- Large imports use at most half of a budget and wait instead of failing. A large history now takes days or weeks.

### Upgrading

- If you set `POLL_INTERVAL` yourself, remove it or keep it at `10m` or more.
- The image tags `edge` and `<commit>` are no longer published: use `latest` or a version number. `latest` now also gets the updates merged between releases.

## v2.0.0 · 2026-12-24

The first release of your_spoti++, derived from YourSpotify-extended 1.3.0. Compared with it:

### New

- A new design, dark and light, also on phones.
- Listening story: the selected period as full screen slides, started from Home or All stats.
- A warning in the last 30 days before the Spotify login expires (Spotify ends it after 6 months), and a notice while Spotify accepts no requests.
- Data export: download your plays, imported history, skip tracker measurements, superlikes, song contexts and Spotify top lists as a ZIP of CSV or JSON files, everything or only a period (**Settings → Account**).
- Podcast and audiobook statistics: a new page with time listened, top shows and top episodes, apart from the music.
- Notifications through your own Apprise API (off until set up): problems, security, new releases, playlist changes, recaps and more, each switchable, with quiet hours, a daily maximum and a test button.
- Top genres: a ranking and a timeline of the genres you listen to, also as an MCP tool. For artists Spotify gives no genres, the server can look them up at MusicBrainz (off by default, `GENRE_LOOKUP=musicbrainz`).
- On this day: what you listened to on the same day in earlier years, on its own page and on the home page.
- New releases: new albums and singles of the artists you follow on Spotify.
- New releases can be switched off: per account (**Settings → Statistics**) or for the whole server (`NEW_RELEASES=false`).
- The interface is also available in Italian (**Settings → Account**).
- One time zone setting, `TZ` (default `Europe/Rome`), for the log times and the statistics of accounts that did not pick their own. Compose passes it to the database too, which takes it over when it creates the database.
- Old time zone names such as `Asia/Calcutta` or `US/Pacific`, which browsers still list, count as their current name, in the account settings and in `TZ`.
- A small image: the app runs on distroless, with no shell and no package manager. `docker compose exec app sh` does not work; `docker compose exec app app healthcheck` and the logs do.
- PostgreSQL 19, Go 1.27, Node.js 26 and current libraries. PostgreSQL holds everything the app stores.

### Fixed

- Cleanup: removing duplicates or songs can no longer lose tracks. Every change is recorded first and can be undone, also after an error; repeating an undo adds nothing twice. Local files and podcast episodes no longer shift positions.
- Listening is stored even when Spotify does not answer for album or artist details.
- A gap in the player polling no longer counts a finished song as skipped.
- Importing a data export keeps two different songs played within a minute of each other; before, only the first was stored.
- Listening reports with their own scripts, styles or images also load in Safari on a server without HTTPS.
- Writes to Spotify are not sent twice, and a used up quota is respected.
- Security and privacy: redirect after the login, affinity playlists when affinity is disabled, public links (no account list, no Spotify lookups), shared reports after unsharing, formulas in CSV exports.
- Login error messages, "protect recently added" with duplicates, average release year, and periods such as "today" when your browser is in another time zone than your statistics.
- The default `BASE_URL` is `http://127.0.0.1:8080`; Spotify does not accept `localhost`.

### Security and privacy

- Affinity is now off for every account until the account allows it (**Settings → Account**), where it also says what others will see.
- The names of private playlists are shown only to their owner.
- Compose publishes the app on `127.0.0.1` only. To open it to other machines set `BIND_ADDRESS` in `.env`. `PORT` is a number only.
- `REPORTS_URL` needs a host name of its own, another port is not enough.
- The stored Spotify logins are encrypted with `SESSION_KEY`. Keep it: after a change every account has to log in again before its listening is recorded.
- New limits: statistics requests per account and share link, 48 MB per statistics answer, 500 MB per import upload (64 KB per entry), 500 MB of files kept from failed imports per account, and the registration of MCP clients (unused registrations expire after a day; `MCP_REGISTRATION=false` closes it).
- MCP: the OAuth server is built on a maintained library ([authelia.com/provider/oauth2](https://github.com/authelia/oauth2-provider)) instead of our own code, and a connection ends 180 days after you allowed it.
- A listening session lists its first 1000 songs; its duration and song count are those of the whole session.
- The app sends no telemetry.
