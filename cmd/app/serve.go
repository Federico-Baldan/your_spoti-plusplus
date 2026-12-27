package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/genres"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/httpapi"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/importer"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/mcpserver"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/metrics"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/notify"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/oauth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/playlists"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/releases"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/reports"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/tracker"
	"github.com/Federico-Baldan/your_spoti-plusplus/web"
)

func serve(ctx context.Context, cfg *config.Config, log *slog.Logger) error {
	if err := cfg.ValidateServe(); err != nil {
		return err
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if err := useDefaultTimezone(ctx, pool, cfg, log); err != nil {
		return err
	}
	unknown, err := db.RepairTimezones(ctx, pool)
	if err != nil {
		return fmt.Errorf("check account time zones: %w", err)
	}
	for _, name := range unknown {
		log.Warn("unknown time zone: pick another in the settings of the accounts that have it", "timezone", name)
	}
	db.SetTokenKey(cfg.SessionKey)
	if n, err := db.UnreadableTokens(ctx, pool); err != nil {
		return fmt.Errorf("check stored tokens: %w", err)
	} else if n > 0 {
		log.Warn("SESSION_KEY differs from the one the Spotify logins were stored with: these accounts must log in again", "accounts", n)
	}
	metrics.RegisterPool(pool)

	sp := spotify.New(cfg.SpotifyClientID, cfg.SpotifyClientSecret, &auth.TokenStore{Pool: pool, Log: log}, metrics.ObserveSpotify)
	if err := sp.KeepLimits(ctx, db.SpotifyLimits{Pool: pool}); err != nil {
		return fmt.Errorf("load Spotify request limits: %w", err)
	}
	authSvc := auth.New(cfg, pool, sp, log)
	statsSvc := stats.New(pool, cfg.DefaultTimezone)
	statsSvc.MusicBrainz = cfg.GenreLookup
	imp := importer.New(cfg, pool, sp, log)
	trk := tracker.New(cfg, pool, sp, log)
	authSvc.OnLogin = trk.Kick
	pls := playlists.New(pool, sp, log, cfg.PlaylistBackupInterval)
	oauthSrv := oauth.New(cfg, pool, authSvc, log)
	wrp := reports.New(pool, cfg.SessionKey, cfg.BaseURL)
	rel := releases.New(pool, sp, log, cfg.DefaultTimezone)
	rel.Disabled = !cfg.NewReleases

	if cfg.PlainHTTPExposed() {
		log.Warn("BASE_URL is plain http on an address other than this machine: logins and data travel unencrypted; put a reverse proxy with https in front", "base_url", cfg.BaseURL)
	}
	if cfg.ReportsURL != "" && !cfg.ReportsOwnOrigin() {
		log.Warn("REPORTS_URL shares its domain with a plain http BASE_URL: reports stay without their own origin (no embedded players); use https or another domain")
	}

	mux := http.NewServeMux()
	rt := &httpapi.Router{Mux: mux, Auth: authSvc, Pool: pool, Log: log}
	note := notify.New(pool, cfg.Apprise, log)
	note.NoReleases = !cfg.NewReleases
	note.DefaultTZ, note.BaseURL, note.SkipTracker = cfg.DefaultTimezone, cfg.BaseURL, cfg.SkipTracker
	note.Version, note.QuotaUntil = notify.LatestVersion(web.Changelog), sp.QuotaBlockedUntil
	note.ServerTZ = cfg.Location
	api := &httpapi.API{Router: rt, Cfg: cfg, Pool: pool, Spotify: sp, Auth: authSvc, Stats: statsSvc, Importer: imp, Tracker: trk, Playlists: pls, Reports: wrp, Notify: note, Releases: rel, Log: log}
	api.Register()
	oauthSrv.Register(mux)
	oauthSrv.RegisterAPI(rt)

	mcpHandler := mcpserver.New(mcpserver.Deps{Cfg: cfg, Pool: pool, Spotify: sp, Stats: statsSvc, Playlists: pls, Reports: wrp, Releases: rel, Log: log, Version: httpapi.Version})
	// reports arrive as tool arguments: more time, once the token is checked
	mux.Handle("/mcp", oauthSrv.Protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength != 0 {
			httpapi.AllowSlowBody(w, 5*time.Minute)
		}
		mcpHandler.ServeHTTP(w, r)
	})))

	mux.Handle("GET /metrics", metrics.Handler(cfg.MetricsToken))
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok")) //nolint:errcheck
	})
	mux.Handle("/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpapi.WriteJSON(w, http.StatusNotFound, &httpapi.Error{Code: "NOT_FOUND", Message: "unknown API route"})
	}))
	mux.Handle("/", spaHandler(web.Dist()))

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: httpapi.BodyDeadline(bodyTimeout,
			securityHeaders(cfg.ReportsURL, reportsHostOnly(cfg.ReportsHost(), blockCrossOriginWrites(mux)))),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	var wg sync.WaitGroup
	bg, cancelBG := context.WithCancel(ctx)
	defer cancelBG()
	if err := imp.FixRunningAtStart(ctx); err != nil {
		log.Warn("reset running imports", "err", err)
	}
	wg.Add(1)
	go func() { defer wg.Done(); trk.Run(bg) }()
	if cfg.SkipTracker {
		wg.Add(1)
		go func() { defer wg.Done(); trk.RunSkipTracker(bg) }()
	}
	go oauthSrv.Cleanup(bg)
	go imp.Cleanup(bg)
	wg.Add(1)
	go func() { defer wg.Done(); pls.Run(bg) }()
	wg.Add(1)
	go func() { defer wg.Done(); rel.Run(bg) }()
	if cfg.Apprise.Configured() {
		wg.Add(1)
		go func() { defer wg.Done(); note.Run(bg) }()
	}
	if cfg.GenreLookup {
		gen := genres.New(pool, log, httpapi.Version)
		wg.Add(1)
		go func() { defer wg.Done(); gen.Run(bg) }()
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.HTTPAddr, "base_url", cfg.BaseURL, "reports_url", cfg.ReportsURL)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	log.Info("shutting down")
	stopServer(srv, 20*time.Second)
	cancelBG()
	wg.Wait()
	return nil
}

// useDefaultTimezone checks TZ. An old name the database does not have, such as
// US/Pacific, is replaced by the zone it stands for, as in the account settings.
func useDefaultTimezone(ctx context.Context, q db.Querier, cfg *config.Config, log *slog.Logger) error {
	zone, err := db.ResolveTimezone(ctx, q, cfg.DefaultTimezone)
	if err != nil {
		return fmt.Errorf("TZ %q: %w", cfg.DefaultTimezone, err)
	}
	if zone != cfg.DefaultTimezone {
		log.Info("TZ is an old name, statistics use the current one", "tz", cfg.DefaultTimezone, "zone", zone)
		cfg.DefaultTimezone = zone
	}
	return nil
}

// bodyTimeout is how long a request body may take to arrive; the uploads and
// the MCP endpoint allow more.
const bodyTimeout = 30 * time.Second

// stopServer waits grace for the running requests and then cuts off the rest
// (an export download), which would keep its database connection.
func stopServer(srv *http.Server, grace time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		_ = srv.Close()
	}
}

// securityHeaders sets headers for every answer: nothing may be framed, and
// pages load scripts, styles and data from the app only. Handlers with other
// needs replace them (the consent page, the share page, the report content).
// reportsURL is the separate origin the app frames reports from, or "".
func securityHeaders(reportsURL string, next http.Handler) http.Handler {
	frames := "'self'"
	if reportsURL != "" {
		frames += " " + reportsURL
	}
	// Covers come from several Spotify hosts (img-src https:); inline styles
	// are set by the charts and the toasts.
	csp := "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' https: data:; " +
		"font-src 'self'; connect-src 'self'; frame-src " + frames + "; object-src 'none'; base-uri 'none'; " +
		"form-action 'self'; frame-ancestors 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", csp)
		next.ServeHTTP(w, r)
	})
}

// reportsHostOnly answers only report content on the reports host
// (REPORTS_URL): no web UI, API, MCP or OAuth on that origin.
func reportsHostOnly(host string, next http.Handler) http.Handler {
	if host == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.EqualFold(r.Host, host) && !strings.HasPrefix(r.URL.Path, "/report-view/") {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// blockCrossOriginWrites rejects changing API requests (POST, PUT, PATCH,
// DELETE) that a browser sends from another origin (Sec-Fetch-Site, else
// Origin against the requested host; requests with neither come from no
// browser). The session cookie is SameSite=Lax, so a page on another
// subdomain of the same site (e.g. the reports host) would send it along.
func blockCrossOriginWrites(next http.Handler) http.Handler {
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpapi.WriteJSON(w, http.StatusForbidden, &httpapi.Error{Code: "CROSS_ORIGIN", Message: "request from another origin blocked"})
	}))
	protected := cop.Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			protected.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// spaHandler serves the built web UI; unknown paths get index.html
// (client-side routing). Hashed assets are cached for a year.
func spaHandler(dist fs.FS) http.Handler {
	// Not in Go's built-in table, and not every system has /etc/mime.types.
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
	files := http.FileServer(http.FS(dist))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p == "" {
			p = "index.html"
		}
		if st, err := fs.Stat(dist, p); err != nil || st.IsDir() {
			index, err := fs.ReadFile(dist, "index.html")
			if err != nil {
				http.Error(w, "web UI not built", http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			w.Write(index) //nolint:errcheck
			return
		}
		if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

// healthcheck is used by the Docker HEALTHCHECK.
func healthcheck(cfg *config.Config) error {
	addr := cfg.HTTPAddr
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	c := &http.Client{Timeout: 5 * time.Second}
	resp, err := c.Get("http://" + addr + "/api/health")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "status", resp.StatusCode)
		return fmt.Errorf("unhealthy: %d", resp.StatusCode)
	}
	return nil
}
