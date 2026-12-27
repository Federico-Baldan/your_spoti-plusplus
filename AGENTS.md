# your_spoti++ – project rules

Derived from YourSpotify-extended (niclas3332, GPL-3.0; see `NOTICE`), a Go rebuild of your_spotify (PostgreSQL, a React/Vite SPA embedded in the binary, MCP with OAuth).

- The licence stays GPL-3.0. Do not remove `LICENSE` or the copyright notices in `NOTICE`.
- The Go module path is `github.com/Federico-Baldan/your_spoti-plusplus`; `-ldflags "-X github.com/Federico-Baldan/your_spoti-plusplus/internal/httpapi.Version=…"` depends on it. Changes taken over from the `upstream` remote use other import paths and names: adapt them when merging.
- `upstream` is only read, never pushed to. Do not push upstream tags (`v1.x`) to this repository.
- Migrations are append-only: never change an existing file in `internal/db/migrations/`.
- The app sends no telemetry. Do not add calls to servers other than Spotify (and services the user configured).
- The repository is public and in English: code, comments, docs and commit messages.

## Checks before finishing

- Go: `go vet ./...`, `go test ./...` and `govulncheck ./...`. The tests need a local PostgreSQL in Docker (`TEST_DATABASE_URL`), never the production database. Without a database they are **skipped**: aim for 0 skips.
- Web (`web/`): `npx tsc -b`, `npx oxlint`, `npx vitest run`, `npm run format:check`, `npm run build`. Afterwards leave only `.gitkeep` in `web/dist`.
- Format only with `npm run format` (Prettier, configured in `web/.prettierrc.json`). Never run Prettier with your own options or on single files outside it.
- CI (`.github/workflows/ci.yml`) runs the same checks and builds the image.

## Languages (English, German, Italian)

- The web UI is translated (i18next). No visible text is hard-coded: every new text goes into `web/src/i18n/locales/en/<namespace>.json`, `de/<namespace>.json` **and** `it/<namespace>.json` with the same key. `src/i18n/locales.test.ts` fails when keys are missing or empty.
- Components: `useTranslation("<namespace>")`, shared texts from `common`. Outside React (`lib/*.ts`): call `i18n.t(...)` when the text is needed, never in module level constants (they would not be translated again when the language changes).
- Amounts use `_one`/`_other` and `count`.
- Numbers go through `formatNumber`/`numberLocale()` from `lib/format.ts`, never a fixed locale.
- The web tests run in German (`src/test/setup.ts`).
- Server rendered pages (OAuth, the shared report page) choose the language with `httpapi.Lang(r)` (Accept-Language). MCP tool texts are English.
- README and user docs are English only (`README.md`, `docs/`). Do not add translated copies.

## UI

- Links: either the whole element is a link (for example a list entry with no other action, with an arrow on the right) or only the text is. Never empty space next to the text. No `block`, `flex-1` or `w-full` on `<a>`/`<Link>`; `block truncate` belongs on a surrounding `<span>`, the link stays inline.
- Artists, songs and albums are linked everywhere (`TrackLink`, `ArtistLink`, `ArtistLinks`, `AlbumLink` from `components/Links.tsx`).
- No `select-none`: text has to stay copyable.
- Cleanup page: links (for example song titles) open in a new tab (`target="_blank" rel="noreferrer"`), so that the selection and the filters are kept. Everywhere else in the same tab.
- Cleanup selection: a click selects or deselects one song (toggle), Shift+click selects a range.
- The "Unavailable" filter is off by default.

## Data

- The catalogue (`tracks`, `albums`, `artists`) holds only what was listened to. The song and artist pages fetch a missing entry from Spotify once (`ensureItem` in `internal/httpapi/catalog_routes.go`, only for requests with exactly one id).
- Track relinking: in playlists and Liked Songs Spotify stores a catalogue id that may not be playable in the account's country. With `market=from_token` the playable id comes back plus `linked_from` (the stored id).
  - Display, statistics and playback use the playable id.
  - Removing from a playlist or the library uses the stored id.
  - Backups keep the stored id in `id` and the playable one in `play_id`.
  - Plays from recently-played always have the playable id.
  - Availability depends on the country of the Spotify account (`/me` → `country`), not on the location.
- Never merge songs by name or ISRC: the same name does not mean the same song.
- Sources (the context of a play):
  - All Liked Songs contexts count as one source `collection`, including the generated "Liked Songs" playlist (`37i9dQZF…`).
  - "Unknown" (no context stored, for example before the start or imported) differs from "no source" (`none`: search, single song, radio).
  - Skips always count per source in which they happened.

## Privacy

- The name of a private playlist is shown only to the account that has it in its own Spotify, never to guests or other accounts (`internal/playlists/contexts.go`, `internal/stats/sources.go`).
- Affinity is opt-in per account: an account appears to others only if it turned sharing on.

## MCP authorization server

- The protocol is `authelia.com/provider/oauth2`. `internal/oauth` only has what the library leaves to the app: storage, consent page, session, registration limits, metadata. Do not write protocol checks of our own; change the configuration.
- `flow_test.go` describes the server from outside, `stricter_test.go` what it refuses. After an update of the library both must pass unchanged.

## Listening reports

- Features are not named after Spotify trademarks or words with a similar meaning (Developer Policy VI.3): the recaps are "listening reports". In visible texts the feature is called "Listening reports" (German "Hörberichte"), not "Wrapped", "Rewind" or the like. Internal names (Go package, tables, `/api/reports`, `/report-view/`, i18n namespace) say "reports" too.
- AI-built pages (HTML/JS/assets) come from `save_listening_report` or a ZIP upload. Their content is served only under `/report-view/<signed view token>/…` (valid 24 h), publicly only through `/r/<share_token>`.
- The content is always sandboxed (CSP `sandbox` plus the iframe `sandbox`). `allow-same-origin` only on the separate `REPORTS_URL` domain, never under `BASE_URL`. On the reports host the server only answers `/report-view/`.
- Writing `/api/` requests from other origins are blocked by `blockCrossOriginWrites` (`cmd/app/serve.go`); do not remove it, or a report on the reports domain could act with the Lax cookie.
- Reports can be deleted only in the app, not through MCP.
- Every new MCP tool belongs in `allTools` in `internal/mcpserver/e2e_test.go`.

## Versions and releases

- Small commits, one topic each. Push and release only when the owner asks.
- Semantic Versioning, git tags `vX.Y.Z` (from 2.0.0), plus a GitHub release.
- CI: a push to `main` publishes `ghcr.io/federico-baldan/your_spoti-plusplus:latest`, which `compose.yaml` pulls, so whatever is pushed to `main` reaches users. No other image tags than `latest` and version numbers. Pull requests build the image but never push it.
- **A new version heading on `main` is the release.** When the top of `web/src/changelog/CHANGELOG.md` is `## vX.Y.Z · YYYY-MM-DD` and that tag does not exist, the same CI run publishes `:X.Y.Z`, `:X.Y` and `:latest` and creates the tag and the GitHub release from that section. So add the heading only when the owner asks for a release, and do not tag by hand. A heading without a date releases nothing.
- Release notes: every release has its section there (English only, newest first; `changelog.test.ts` checks it). The app shows it when the version number is clicked.
- If the job `release` fails (GitHub refuses when `main` has moved meanwhile and its workflows changed), the run of the newer commit releases it. A tag `vX.Y.Z` pushed by hand still publishes the images; its GitHub release is then made by hand.
- Renovate updates the dependencies (`renovate.json`). A new PostgreSQL major needs a dump and restore (see `docs/postgres-upgrade.md`).
