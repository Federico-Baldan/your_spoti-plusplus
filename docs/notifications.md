# Notifications

your_spoti++ sends notifications through an [Apprise API](https://github.com/caronc/apprise-api) instance that you run yourself. Apprise forwards them to Telegram, ntfy, email and [many other services](https://github.com/caronc/apprise#supported-notifications). The app talks to your Apprise and to nothing else for this. Apprise is not part of `compose.yaml`.

Notifications are off until you set the variables below. They are built from data the server already has, so they cause no extra requests to Spotify.

## Setup

Add to `.env`:

```sh
APPRISE_API_URL=http://apprise.example.lan:8000

# Either the key of a configuration saved in Apprise ...
APPRISE_CONFIG_KEY=spotify
# ... or the service URLs themselves, separated by spaces. Never both.
# APPRISE_URLS=ntfy://ntfy.sh/a-topic-only-you-know

# Optional, only with APPRISE_CONFIG_KEY
# APPRISE_TAG=phone
```

Then run `docker compose up -d`, open **Settings → Notifications** and press **Test**.

The address must be reachable **from inside the app container**: `127.0.0.1` there is the container itself. A host name such as `http://apprise:8000` works if both containers share a Docker network. Private and loopback addresses are allowed; link-local addresses (including cloud metadata services) are refused, and redirects are not followed.

These values are secrets. The app does not show them, store them or write them to its logs.

## Tags

Tags only work with a stored configuration (`APPRISE_CONFIG_KEY`). Apprise delivers a tagged message only to services with that tag, and an untagged message only to services without one. Under **Settings → Notifications** an admin can set a tag per category; `APPRISE_TAG` is the fallback.

## Who decides what

Admins switch the server events (problems, security, system) and set the delivery: quiet hours in server time, the time of the daily and periodic messages, the maximum per day (20 unless changed) and the tags. Every account switches the events about its own music.

All messages go to the one destination the server owner configured, so **the owner can read the messages about other accounts**. A private playlist of another account is therefore not named: the message says "a private playlist" and links to the list of backups. It is named when the account is the only one, or the only admin (the person who runs the server).

## Events

| Category | Events | On by default |
|---|---|---|
| Problems | Spotify connection lost; login expires in 14 and in 3 days; quota used up; no sync for 6 hours; skip tracker failing; playlist backup failed; cleanup did not finish; import failed | yes |
| Security | First login of a new account; app connected through MCP; new API key; public link turned on | yes |
| New music | New releases of followed artists (daily list); an artist you newly listen to a lot | only new releases, and only for admins |
| Playlists and library | Songs gone from a playlist; songs added by others; new duplicates; songs you often skip | no |
| Recaps | Week, month, year in review, on this day, changes in your Spotify top artists | no |
| System | Import finished; app updated | no |

Messages are written in the language saved for the account.

## When something does not arrive

The settings page shows why the last delivery failed, for example that Apprise is not reachable, that it does not know the configuration key, or that no service has the tag.
