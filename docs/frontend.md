# Frontend (web/)

React single-page app. The Go binary embeds the build output (`web/embed.go`, `//go:embed all:dist`).

## Stack

- React 19, TypeScript, Vite, Tailwind v4 (`@tailwindcss/vite`), shadcn/ui on `radix-ui`
- TanStack Query for server state, react-router for routing, Recharts for charts
- lucide-react icons, sonner toasts, vitest + Testing Library

## Commands (in `web/`)

| Command | What it does |
|---|---|
| `npm run dev` | Vite dev server; proxies `/api`, `/mcp`, `/oauth`, `/.well-known`, `/report-view`, `/r/` to `http://localhost:8080` |
| `npm run typecheck` | `tsc -b` |
| `npm run lint` | oxlint |
| `npm test` | vitest (unit tests for intervals, stats, selection, skips, format, API client, share link) |
| `npm run build` | `tsc -b && vite build` into `web/dist` (`emptyOutDir`; `dist/.gitkeep` comes back from `public/.gitkeep`) |

## Structure

```
web/src
  api/          client.ts (fetch, token, errors), endpoints.ts (all API calls), types.ts (response types)
  context/      app-context (user, guest, interval, dark mode), playlist-context (playlist dialog)
  hooks/        use-play, use-infinite-list, use-interval-query, use-entities, use-media-query
  lib/          date, intervals, stats, format, selection, skips, share, auth (pure functions, tested)
  components/   layout (AppShell, Header, BottomBar, AccountMenu, nav), charts (chart-kit, TimeSeriesChart,
                HourClock, RowChart, ...), ui (shadcn), shared pieces (PageHeader, Section, Kpi, RankRow, Ledger,
                States, Cover, OpenSpotify, Attribution, IntervalSelector, SearchDialog, PlaylistDialog,
                TrackSelection, InfiniteSentinel)
  pages/        one file per route, settings/ for the settings tabs
```

## Conventions

- UI text comes from `src/i18n/locales/{en,de,it}` (one namespace per file), sentence case, no ALL-CAPS labels (only the "Open Spotify" link follows Spotify's own capitals).
- Dates go through `DateFormatter` (`lib/date.ts`); the locale is `settings.dateFormat` (`default` = browser locale).
- Interval-bound data uses `useIntervalQuery` (query key contains the interval and the metric; previous data stays visible while loading).
- Paged lists use `useInfiniteList` with `PAGE_SIZE = 20`.
- Guest view: `?token=` is read once, kept in memory and `sessionStorage`, and added to every API request.
- API errors are `{code, message}`; `ApiError.code` is used for Spotify messages (`NO_ACTIVE_DEVICE`, `PREMIUM_REQUIRED`, `SPOTIFY_RELOGIN`).
- The global interval is read once from `gname` / `gtype` + `gstart` + `gend` and then removed from the URL. Affinity results use the prefix `c`.

## Design

One flat, editorial layout ("Annual report, deep water"): deep teal in the dark theme, pale sea mist in the light one. Neither uses pure black or pure white.

- Tokens live in `web/src/index.css`. Two colours carry meaning and do not swap jobs: teal (`--primary`) acts (buttons, switches, checkboxes, progress), sand (`--signal`, `--signal-fill`, `--signal-soft`) marks only what is selected or current (section tab, page, period, picked row or day, the running column). `--ring` (dusty blue) is focus and the quiet highlight ("new", banner icons). In the light theme sand lines and text use a deep bronze (`--signal`), filled choices a pale sand (`--signal-fill`).
- Contrast: text is at least 4.5:1, focus rings, outlines of controls and chart marks at least 3:1, in both themes. Do not put `text-primary` on a popover in the dark theme (below 4.5:1); use `text-ring`.
- Page content is not boxed: a `Section` opens with a 2px rule, rows are split by hairlines. Only floating things (menus, dialogs, toasts, selection bar) have a surface and a shadow. Side by side sections go in `cols cols-2|cols-3|cols-wide`.
- Figures: `KpiRow`/`Kpi` for headline numbers, `RankRow` for ranked lists, `Ledger` for tables that stay readable on phones.
- Font: Schibsted Grotesk Variable from `@fontsource-variable/schibsted-grotesk` (self-hosted, OFL-1.1), weight axis only: 800 page headlines, 750 section titles and figures, 650 names and buttons (`font-semibold`), 400 text. Do not use `tabular-nums`: the font widens `.`, `,` and `:` with it. Numeric columns are right aligned; the `tabular` utility sets lining figures. Sizes: `text-display`, `text-title`, `text-section`, `text-figure-lg`, `text-figure`, `text-ui`, `text-meta`.
- Artwork: never cropped, never covered by controls, radius 4px (8px above 232px). Spotify content is credited with the official logo and links back (`Attribution`, `OpenSpotify`).
- Touch targets are at least 44px; keyboard focus is visible; motion respects `prefers-reduced-motion`.
- Chart colors: `--series-1` … `--series-8` (fixed categorical order, own steps for the dark theme), `--series-other` for the "Other" group, `--bar-lo` and `--bar-hi` for the two ends of the scale that colours columns by height, `--bar` for single lines and marks, `--ghost` for the fill of the period before, `--track` behind a share line, `--grid`, `--axis`. The categorical order was checked for colour blindness in both themes against `--background`; check again after changing a value.
- Chart forms: columns over time with an average line, the period before as its own outlined column on the left of this one, or a mark at its height where two columns do not fit (`TimeSeriesChart`, `compare-layout.ts`), a 24 hour dial (`HourClock`), one row per artist, album, song or genre on a shared scale (`RowChart`), a figure with its trend line (`TrendTile`), a share as a thin line under a name (`ShareLine`), and month strips or a list of days for the calendar (`components/calendar`). Hand drawn charts share `useMarks`: one tab stop, arrows move, a tooltip for the active mark.
- Listening story (`/story`, `pages/Story.tsx`, `components/story`): full screen slides for the selected period, the same colours in both themes. Each slide has a ground (`components/story/context.ts`), and each ground its ink, mark and highlight (`.story[data-ground]`); grounds up to three slides apart differ. `lib/story.ts` decides which slides exist (a slide without data is left out); the statistics queue two at a time (`lib/story-load.ts`) to stay inside the server's read limit. It moves on by itself unless the browser asks for reduced motion. Artwork stays whole and links back to Spotify.
- The pages the server renders itself (OAuth consent, shared report) take the same look from `web/serverpage.go`; change the colors there too when they change in `index.css`. `index.html`, `public/theme.js`, `context/app-context.tsx` (theme colour) and `public/site.webmanifest` hold the two grounds as well.

## Symbol and icons

The symbol beside the name (a note cut out of a guitar pick) is `web/src/assets/brand/symbol.svg`: square viewBox with the drawing centred in it, no background tile. Its gradients have ids, so a page may inline it only once; the app shows it through `<img>` (`components/layout/Logo.tsx`), the server pages inline it in their header (`web/serverpage.go`). `favicon.svg` beside it is the same pick with a single layer, which stays legible in a browser tab. To change them, replace the two files, check `TILE` in `web/scripts/brand.py` (the background of the touch and maskable icons) and run `python3 web/scripts/brand.py` (needs Playwright and Pillow). The script writes `web/public/` (favicons from `favicon.svg`; touch icon and PWA icons, the maskable one included, from `symbol.svg`) and the README header `docs/wordmark-on-{light,dark}.svg`. The name in that header comes from `web/src/assets/brand/wordmark.svg` (outlined paths).

The symbol is centred on the lowercase letters of the name, not on its box, which also holds the ascenders and descenders: the HTML lockups move the name up by `0.12em`, and `header()` in `brand.py` places the symbol's centre on the middle of the x-height. Keep the two in step.
