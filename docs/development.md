# For developers

## Structure

| Path | Content |
|---|---|
| `cmd/app` | Commands `serve`, `migrate`, `import-mongo`, `healthcheck` |
| `internal/config` | Environment variables |
| `internal/db` | Migrations (goose), shared queries |
| `internal/spotify` | Web API client (token refresh, rate limits) |
| `internal/tracker` | recently-played poller and skip tracker |
| `internal/auth` | Spotify login, sessions, API keys |
| `internal/stats`, `internal/httpapi` | Statistics SQL and REST API |
| `internal/oauth`, `internal/mcpserver` | OAuth 2.1 server and MCP tools |
| `internal/importer`, `internal/export` | Import of the Spotify data exports, export as ZIP |
| `internal/playlists` | Playlist backup, clean up, Spotify top lists |
| `internal/releases` | New releases of followed artists |
| `internal/genres` | Optional MusicBrainz genre lookup |
| `internal/notify` | Notifications through Apprise |
| `internal/reports` | Listening reports: storage, ZIP upload, signed view tokens |
| `internal/metrics` | Prometheus metrics |
| `internal/mongoimport` | Takeover of the data from the your_spotify MongoDB |
| `web/` | React SPA (Vite), embedded into the binary; see [frontend.md](frontend.md) |
| `compose.yaml` | Docker Compose setup (app + PostgreSQL) |
| `docs/` | User guides. `api-cleanup-backup.md` is a developer note |

## Local development

You need Docker, the Go version of [`go.mod`](../go.mod) and the Node.js version of [`web/.nvmrc`](../web/.nvmrc).

```sh
# a throwaway database; the tests expect it on this port with these values
docker run -d --name ys-pg -p 127.0.0.1:54329:5432 -e POSTGRES_USER=dev -e POSTGRES_PASSWORD=dev -e POSTGRES_DB=your_spoti postgres:19
go test ./...                      # each test creates its own database there

# keep the same SESSION_KEY between runs: the stored Spotify logins are encrypted with it
DATABASE_URL=postgres://dev:dev@localhost:54329/your_spoti?sslmode=disable \
SPOTIFY_CLIENT_ID=... SPOTIFY_CLIENT_SECRET=... SESSION_KEY=... \
go run ./cmd/app serve

cd web && npm ci && npx vite       # in a second terminal: web UI with a proxy to :8080
```

Without a reachable database the database tests are skipped, so look for skips. Another server can be named with `TEST_DATABASE_URL`. The checks before a commit are listed in [`AGENTS.md`](../AGENTS.md).

## Security

- Report content runs in a sandbox, without access to the app, cookies or API.
- The server rejects write API requests from foreign origins with 403.
- Only admins can connect the MCP server.
- Sessions, API keys and MCP tokens are stored as HMACs; the Spotify tokens are encrypted (AES-GCM) with a key derived from `SESSION_KEY`. Share links are stored as they are, because the app shows them again.

## Image

GitHub Actions publishes the image `ghcr.io/federico-baldan/your_spoti-plusplus` (linux/amd64 and linux/arm64) after the Go and web checks have passed: every push to `main` (also an update merged by Renovate) as `:latest`. When the top of the [release notes](../web/src/changelog/CHANGELOG.md) names a dated version without a tag, that run also pushes `:X.Y.Z` and `:X.Y` and creates the tag and the GitHub release. A tag `vX.Y.Z` (from v2 on) pushed by hand publishes the same images; any other tag fails the job and publishes nothing. Pull requests build and start the image but never push it.

The runtime image is [distroless](https://github.com/GoogleContainerTools/distroless): the app, CA certificates and time zones, with no shell and no package manager. `docker compose exec app sh` does not work; run a command of the app instead (`docker compose exec app app healthcheck`) and read `docker compose logs app`.
