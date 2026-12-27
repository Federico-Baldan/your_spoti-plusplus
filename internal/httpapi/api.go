package httpapi

import (
	"log/slog"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/importer"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/notify"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/playlists"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/ratelimit"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/releases"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/reports"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/tracker"
)

// API holds the dependencies of all REST routes.
type API struct {
	Router   *Router
	Cfg      *config.Config
	Pool     *pgxpool.Pool
	Spotify  *spotify.Client
	Auth     *auth.Service
	Stats    *stats.Service
	Importer *importer.Service
	Tracker  *tracker.Tracker
	// Playlists runs playlist backups and cleanups.
	Playlists *playlists.Service
	// Reports stores the AI-made report pages.
	Reports *reports.Service
	// Releases lists the new releases of followed artists.
	Releases *releases.Service
	// Notify sends notifications through the owner's Apprise.
	Notify *notify.Service
	Log    *slog.Logger

	exports     exportLimit
	notifyTests testLimit
	lookupOnce  sync.Once
	lookupLimit *ratelimit.Keyed // on-demand catalog lookups per account
	loading     sync.Map         // lookups under way → chan closed at their end
}

// Register adds all REST routes to the router.
func (a *API) Register() {
	a.registerUser()          // user_routes.go: login, me, settings, accounts, admin, preferences
	a.registerImport()        // import_routes.go: data export imports
	a.registerStats()         // stats_routes.go: /api/spotify/* (stats, play, playlists)
	a.registerCatalog()       // catalog_routes.go: artist/album/track pages, search, blacklist
	a.registerSkips()         // skips_routes.go: skip report
	a.registerLibrary()       // library_routes.go: backups, cleanup, rediscover, calendar
	a.registerReports()       // report_routes.go: report pages, sandboxed content, share page
	a.registerSuperlikes()    // superlikes_routes.go: local superlikes and song contexts
	a.registerExt()           // ext_routes.go: API keys and read API for other programs
	a.registerExport()        // export_routes.go: download of the own data
	a.registerPodcasts()      // podcasts_routes.go: podcast and audiobook statistics
	a.registerOnThisDay()     // onthisday_routes.go: the same day in earlier years
	a.registerReleases()      // releases_routes.go: new releases of followed artists
	a.registerGenres()        // genres_routes.go: top genres
	a.registerNotifications() // notification_routes.go: Apprise notifications
}
