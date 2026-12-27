<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/wordmark-on-dark.svg">
    <img src="docs/wordmark-on-light.svg" alt="your_spoti++" width="440">
  </picture>
</p>

<p align="center"><b>Self-hosted listening statistics for your Spotify account, stored in your own PostgreSQL database.</b></p>

<p align="center">
  <a href="https://github.com/Federico-Baldan/your_spoti-plusplus/actions/workflows/ci.yml"><img src="https://github.com/Federico-Baldan/your_spoti-plusplus/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI status"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0-0a6064" alt="License: GPL-3.0"></a>
</p>

https://github.com/user-attachments/assets/6d4e7c50-22d5-4b9a-b720-e24f85cb2788

<p align="center"><sub>45-second tour. The video and screenshots show invented demo data.</sub></p>

Your server records what you play and keeps all of it. One container plus PostgreSQL, a web app in English, German and Italian, no telemetry.

## What you get

- **Statistics:** top songs, artists, albums and genres for any period, listening time, streaks, a listening calendar, podcasts, and a slide-by-slide listening story
- **What Spotify doesn't keep:** skips, where each play was started from, and your top lists over time
- **Your library:** versioned playlist backups, clean up with undo, forgotten favorites, new releases
- **More:** several accounts, public share links, CSV and JSON export, [notifications](#notifications), an [MCP server](#connect-an-ai-assistant-mcp), a [read API](docs/api-keys.md) and Prometheus metrics

## Screenshots

<table>
  <tr>
    <td width="50%">
      <img src="docs/screenshots/top-songs.webp" alt="Top songs ranked by plays, listening time and share" width="100%">
      <p align="center"><b>Top songs</b><br>Your most played tracks for any period</p>
    </td>
    <td width="50%">
      <img src="docs/screenshots/calendar.webp" alt="Listening calendar with daily activity and streaks" width="100%">
      <p align="center"><b>Listening calendar</b><br>Every day of the year, and your streaks</p>
    </td>
  </tr>
  <tr>
    <td width="50%">
      <img src="docs/screenshots/skips.webp" alt="Skip rate and average listening time for each song" width="100%">
      <p align="center"><b>Skips</b><br>What you skip, and how soon</p>
    </td>
    <td width="50%">
      <img src="docs/screenshots/playlist-backup.webp" alt="Playlist backup with saved versions and restore and export actions" width="100%">
      <p align="center"><b>Playlist backups</b><br>Every version, ready to restore</p>
    </td>
  </tr>
</table>

<img src="docs/screenshots/story.webp" alt="Four slides of the listening story: hours of music, favorite hour, top artists and top genres" width="100%">

<p align="center"><b>Listening story</b><br>Your period, slide by slide</p>

<p align="center">
  <img src="docs/screenshots/phone-home.webp" alt="Home page on a phone" width="30%">&nbsp;&nbsp;
  <img src="docs/screenshots/phone-top-artists.webp" alt="Top artists on a phone" width="30%">&nbsp;&nbsp;
  <img src="docs/screenshots/phone-new-releases.webp" alt="New releases on a phone" width="30%">
</p>

<p align="center"><b>On your phone</b><br>Home, top artists and new releases</p>

## Quick start

You need Docker with Compose (`amd64` or `arm64`) and a Spotify **Premium** account for the owner of the Spotify app.

### 1. Create your Spotify app

1. In the [Spotify Developer Dashboard](https://developer.spotify.com/dashboard), click **Create app** and select **Web API**.
2. Add the redirect URI: your address followed by `/api/oauth/spotify/callback`. Use HTTPS on your own domain, or `http://127.0.0.1:8080` (Spotify refuses `localhost` and LAN addresses).
3. Copy the **Client ID** and **Client secret**.
4. Will other people log in too? Add their Spotify email under **User Management**. A new app allows five accounts besides yours.

### 2. Fill in `.env`

```sh
mkdir your_spoti-plusplus && cd your_spoti-plusplus
curl -fLO https://raw.githubusercontent.com/Federico-Baldan/your_spoti-plusplus/main/compose.yaml
curl -fL -o .env https://raw.githubusercontent.com/Federico-Baldan/your_spoti-plusplus/main/.env.example
chmod 600 .env   # it will hold your secrets
```

| Variable | Value |
|---|---|
| `SPOTIFY_CLIENT_ID`, `SPOTIFY_CLIENT_SECRET` | From step 1 |
| `SESSION_KEY` | `openssl rand -hex 32`. Keep it: it encrypts the stored Spotify logins |
| `POSTGRES_PASSWORD` | Another one from the same command |
| `BASE_URL` | Your address from step 1, without a trailing slash |

### 3. Start

```sh
docker compose up -d
```

The app listens on `127.0.0.1:8080` only. For other machines, use a reverse proxy or set `BIND_ADDRESS` in `.env`.

### 4. Log in

Open `BASE_URL` and log in with Spotify. **The first account becomes the admin**, so do it before others can reach the server. You can close registrations under **Settings → Admin**.

Spotify only hands out your last 50 plays, so older history needs an import. A Spotify login lasts six months; the app warns you before it ends.

Stuck? See [common problems](docs/troubleshooting.md). No Docker? [Build from source](docs/install-without-docker.md).

## Configuration

Everything is set in `.env`; run `docker compose up -d` after a change. Time zone (`TZ`, default `Europe/Rome`), background jobs, metrics and the rest are in the [configuration reference](docs/configuration.md).

## Import and export

### Import your old history

Request your **extended streaming history** on Spotify's [privacy page](https://www.spotify.com/account/privacy/), then upload the JSON files under **Settings → Account → Import data**. Coming from your_spotify? [Copy its database](docs/configuration.md#moving-from-your_spotify) instead.

### Export

**Settings → Account → Data export** gives you a ZIP of CSV or JSON. It can't be imported back, so it doesn't replace a database backup.

## Notifications

Point `APPRISE_API_URL` at an [Apprise API](https://github.com/caronc/apprise-api) you run (it isn't bundled) to hear about broken connections, failed backups, new releases and weekly recaps. The [notification guide](docs/notifications.md) has the settings and every event.

## Connect an AI assistant (MCP)

Add `BASE_URL/mcp` as a connector in Claude or another MCP client and log in with Spotify. The [MCP guide](docs/mcp.md) has the steps and the tools.

A connected assistant can read your history, change playlists and control playback. Only admins can connect, and you can revoke access under **Settings → MCP**. Note that Spotify's [Developer Policy](https://developer.spotify.com/policy) (section III) forbids AI assistants that control Spotify and feeding Spotify content into AI models, effective 7 January 2027 for existing developers and at sign-up for new ones. The app registration is yours, so connecting an assistant is your responsibility.

## Backup and upgrade

Your listening history and settings are stored in PostgreSQL, in the `db-data` volume of `compose.yaml`. **The app container needs no data volume.** The only files it keeps on disk are uploaded data exports, which wait in `IMPORT_DIR` (default `/tmp/imports`, inside the container) until their import is done. Recreating the container, for example to update, deletes them. To keep them, mount a volume on that folder that user `99:100` can write to.

```sh
# back up (the file holds your Spotify tokens: keep it private)
(umask 077; docker compose exec -T db pg_dump -U your_spoti -Fc your_spoti > your_spoti.dump)

# update
docker compose pull && docker compose up -d
```

See [how to restore](docs/postgres-upgrade.md#restore-a-backup). Never just raise the PostgreSQL major version in `compose.yaml`: [dump and restore](docs/postgres-upgrade.md).

## Development

[docs/development.md](docs/development.md) covers running from source, the tests and the layout of the code.

## License and credits

[GPL-3.0](LICENSE); copyright and changes are in [NOTICE](NOTICE). your_spoti++ is a modified version of [YourSpotify-extended](https://github.com/niclas3332/YourSpotify-extended) by niclas3332, who rewrote [your_spotify](https://github.com/Yooooomi/your_spotify) by Yooooomi and contributors in Go and PostgreSQL. [Release notes](web/src/changelog/CHANGELOG.md).

**Independent project**, not affiliated with, endorsed or sponsored by Spotify or Yooooomi/your_spotify. Spotify is a trademark of Spotify AB.
