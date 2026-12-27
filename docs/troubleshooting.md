# Common problems

| Problem | Solution |
|---|---|
| Spotify reports “INVALID_CLIENT: Invalid redirect URI” | The redirect URI in the Spotify dashboard must be exactly `BASE_URL` + `/api/oauth/spotify/callback`. Watch out for `http`/`https` and the `/` at the end. Spotify does not accept `localhost`. |
| “The login has expired or was started in another tab” every time | Open the app at exactly the `BASE_URL` address. A different host name (for example `localhost` instead of `127.0.0.1`) loses the login cookie. |
| “Spotify refused to share the profile of this account” | The owner of the Spotify app needs Premium. Everyone else must be listed in the Spotify dashboard under **User Management**, with the exact email of their account. |
| A second person cannot log in | A Personal app allows five accounts besides the owner. New sign-ups can also be turned off in the app under **Settings → Admin**. |
| “Spotify accepts no requests from your app until …” | The daily request quota of your developer account is used up; the app waits until the time shown. All apps of the account share it. If you set `POLL_INTERVAL` below `10m`, remove it and run `docker compose up -d`. |
| “No active device” when playing | Open Spotify on a device once and play something briefly. Play/pause needs Spotify Premium. |
| Claude or ChatGPT cannot reach the MCP server | `BASE_URL` must be reachable from the internet via HTTPS, and the paths `/mcp`, `/oauth/` and `/.well-known/` must reach the app unchanged. |
| Statistics are almost empty | Normal at the start: Spotify only hands out the last 50 plays. [Import your old history](../README.md#import-your-old-history). |
| Many artists have no genre | Spotify gives none for them. See `GENRE_LOOKUP` in the [configuration reference](configuration.md). |
| The app is not reachable from another machine | Compose publishes on `127.0.0.1` by default. Use a reverse proxy on the same machine, or set `BIND_ADDRESS=0.0.0.0` in `.env`. `PORT` takes a number only. |
| “Reconnect Spotify” for every account after changing `.env` | `SESSION_KEY` changed: the stored Spotify logins are encrypted with it. Put the old value back, or let every account log in again. |
| A statistics page answers “too many requests” or a timeout | Only a few statistics queries run at once (the pages and “create playlist from statistics”): 4 per account (its share link included) and 2 per share link with the default database pool. Each has 30 seconds, and its answer must be received within a minute. Choose a shorter period or wait for the other pages to finish. |
| “Too much data for one answer” (`ANSWER_TOO_LARGE`) | A list of more than 48 MB is refused, for example an hour or day split over several years asked through the API. The pages pick the split from the period and normally stay far below it. Choose a shorter period. |
| Something else | `docker compose logs app` |
