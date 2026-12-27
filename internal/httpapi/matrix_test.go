package httpapi

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/playlists"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/reports"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
)

// levels is who may call each route. A new route must be added here.
var levels = map[Access][]string{
	Public: {
		"GET /api/oauth/spotify", "GET /api/oauth/spotify/callback", "POST /api/logout",
		"GET /api/version", "GET /api/global/preferences",
		"GET /report-view/{token}/{file...}", "GET /r/{token}",
	},
	Optional: {"GET /api/me"},
	LoggedOrGuest: {
		"GET /api/accounts", "GET /api/artist/{ids}", "GET /api/artist/{id}/{sub}", "GET /api/album/{ids}",
		"GET /api/album/{id}/{sub}", "GET /api/track/{ids}", "GET /api/track/{id}/{sub}", "GET /api/search/{query}",
		"GET /api/genres/top", "GET /api/genres/timeline", "GET /api/genres/artists",
		"GET /api/rediscover", "GET /api/calendar", "GET /api/sources", "GET /api/sources/detail",
		"GET /api/track/{id}/sources", "GET /api/spotify-top", "GET /api/on-this-day", "GET /api/skips",
		"GET /api/podcasts/summary", "GET /api/podcasts/time_per", "GET /api/podcasts/shows", "GET /api/podcasts/episodes",
		"GET /api/spotify/gethistory", "GET /api/spotify/listened_to", "GET /api/spotify/songs_per",
		"GET /api/spotify/time_per", "GET /api/spotify/feat_ratio", "GET /api/spotify/album_date_ratio",
		"GET /api/spotify/most_listened_artist", "GET /api/spotify/best_artists_per",
		"GET /api/spotify/different_artists_per", "GET /api/spotify/time_per_hour_of_day",
		"GET /api/spotify/top/songs", "GET /api/spotify/top/albums", "GET /api/spotify/top/artists",
		"GET /api/spotify/top/hour-repartition/songs", "GET /api/spotify/top/hour-repartition/albums",
		"GET /api/spotify/top/hour-repartition/artists", "GET /api/spotify/top/sessions",
	},
	Affinity: {
		"GET /api/spotify/collaborative/top/songs", "GET /api/spotify/collaborative/top/albums",
		"GET /api/spotify/collaborative/top/artists",
	},
	Logged: {
		"GET /api/oauth/spotify/me", "POST /api/settings", "POST /api/generate-public-token",
		"POST /api/delete-public-token", "PUT /api/rename",
		"POST /api/artist/blacklist/{id}", "POST /api/artist/unblacklist/{id}", "GET /api/export",
		"GET /api/api-keys", "POST /api/api-keys", "DELETE /api/api-keys/{id}",
		"POST /api/import/privacy", "POST /api/import/full-privacy", "POST /api/import/retry",
		"DELETE /api/import/clean/{id}", "GET /api/imports",
		"GET /api/backups", "POST /api/backups/run", "GET /api/backups/{playlistId}",
		"GET /api/backups/{playlistId}/versions/{versionId}",
		"POST /api/backups/{playlistId}/versions/{versionId}/restore",
		"GET /api/backups/{playlistId}/versions/{versionId}/export",
		"GET /api/cleanup/sources", "GET /api/cleanup/actions", "POST /api/cleanup/actions/{id}/undo",
		"GET /api/cleanup/{sourceId}/tracks", "POST /api/cleanup/{sourceId}/apply", "POST /api/cleanup/{sourceId}/dedupe",
		"GET /api/notifications", "PUT /api/notifications",
		"GET /api/new-releases", "POST /api/new-releases/seen", "POST /api/new-releases/refresh",
		"GET /api/reports", "GET /api/reports/{id}", "POST /api/reports/{id}/share", "DELETE /api/reports/{id}",
		"POST /api/reports/upload",
		"POST /api/spotify/play", "GET /api/spotify/playlists", "POST /api/spotify/playlist/create",
		"GET /api/superlikes", "GET /api/track/{id}/local", "GET /api/contexts", "GET /api/contexts/tracks",
		"POST /api/track/{id}/superlike", "DELETE /api/track/{id}/superlike",
		"POST /api/track/{id}/context", "DELETE /api/track/{id}/context",
	},
	Admin: {
		"PUT /api/admin/{id}", "DELETE /api/account/{id}", "POST /api/global/preferences",
		"PUT /api/notifications/instance", "POST /api/notifications/test",
	},
	APIKey: {
		"GET /api/ext/v1/playlists", "GET /api/ext/v1/playlists/{playlistId}", "POST /api/ext/v1/backups/run",
	},
}

var pathParam = regexp.MustCompile(`\{[^}]*\}`)

// The list above names every route the package registers.
func TestAccessLevelsListEveryRoute(t *testing.T) {
	var listed []string
	for _, routes := range levels {
		listed = append(listed, routes...)
	}
	files, err := filepath.Glob("*_routes.go")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	// "GET /api/x" or "GET /api/x/"+name (+ "/{id}"), then the level
	register := regexp.MustCompile(`Handle\("([A-Z]+ [^"]*)"(?:\+name(?:\+"([^"]*)")?)?, (\w+)`)
	found := 0
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range register.FindAllStringSubmatch(string(src), -1) {
			found++
			loop := strings.HasSuffix(m[1], "/")
			pattern := m[1]
			if loop {
				pattern = regexp.QuoteMeta(m[1]) + `[a-z_-]+` + regexp.QuoteMeta(m[2])
			} else {
				pattern = regexp.QuoteMeta(pattern)
			}
			re := regexp.MustCompile("^" + pattern + "$")
			ok := false
			for level, routes := range levels {
				for _, route := range routes {
					if re.MatchString(route) && levelName(level) == m[3] {
						ok = true
					}
				}
			}
			if !ok {
				t.Errorf("%s: %q (%s) is not listed with this level", f, m[1]+m[2], m[3])
			}
		}
	}
	if want := strings.Count(readAll(t, files), "Handle(\""); found != want {
		t.Errorf("read %d of %d registrations", found, want)
	}
}

func readAll(t *testing.T, files []string) string {
	t.Helper()
	var all strings.Builder
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		all.Write(src)
	}
	return all.String()
}

func levelName(a Access) string {
	return map[Access]string{Public: "Public", Optional: "Optional", LoggedOrGuest: "LoggedOrGuest",
		Logged: "Logged", Admin: "Admin", Affinity: "Affinity", APIKey: "APIKey"}[a]
}

// matrixEnv serves every REST route. "Alex" (not an admin) has a share link and
// an API key; "Other" owns a report and an API key.
func matrixEnv(t *testing.T) (e *meEnv, apiKey, otherReport string, otherKey int64) {
	t.Helper()
	e, other, _ := accessEnv(t)
	ctx := context.Background()
	a := e.api
	a.Stats = stats.New(a.Pool, "Europe/Paris")
	a.Playlists = playlists.New(a.Pool, a.Spotify, a.Log, time.Hour)
	a.Reports = reports.New(a.Pool, a.Cfg.SessionKey, a.Cfg.BaseURL)
	// accessEnv has registered the user, stats and catalog routes already.
	a.registerImport()
	a.registerSkips()
	a.registerLibrary()
	a.registerReports()
	a.registerSuperlikes()
	a.registerExt()
	a.registerExport()
	a.registerPodcasts()
	a.registerOnThisDay()
	a.registerReleases()
	a.registerGenres()
	a.registerNotifications()

	apiKey = auth.APIKeyPrefix + auth.RandomToken(32)
	if _, err := db.InsertAPIKey(ctx, a.Pool, e.user.ID, "k", "ysk_", auth.HashToken(a.Cfg.SessionKey, apiKey)); err != nil {
		t.Fatal(err)
	}
	theirs, err := db.InsertAPIKey(ctx, a.Pool, other.ID, "k", "ysk_", auth.HashToken(a.Cfg.SessionKey, "x"))
	if err != nil {
		t.Fatal(err)
	}
	report, err := a.Reports.Save(ctx, other.ID, "", reports.Meta{Title: "theirs"},
		[]reports.File{{Path: "index.html", Data: []byte("private")}}, false)
	if err != nil {
		t.Fatal(err)
	}
	return e, apiKey, report.ID, theirs.ID
}

func matrixCall(t *testing.T, e *meEnv, route, query string, cookie bool, bearer string) (int, string) {
	t.Helper()
	method, path, _ := strings.Cut(route, " ")
	req, err := http.NewRequest(method, e.srv.URL+pathParam.ReplaceAllString(path, "1")+query, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if cookie {
		req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "tok"})
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestAccessMatrix(t *testing.T) {
	e, apiKey, _, _ := matrixEnv(t)
	// Only calls that must be refused are made: an allowed one would run the route.
	refused := func(who, route, query string, cookie bool, bearer string, want int) {
		t.Helper()
		if status, body := matrixCall(t, e, route, query, cookie, bearer); status != want {
			t.Errorf("%s %s: %d %s, want %d", who, route, status, body, want)
		}
	}
	for level, routes := range levels {
		for _, route := range routes {
			switch level {
			case Public, Optional:
				continue
			case APIKey:
				refused("anonymous", route, "", false, "", 401)
				refused("guest", route, "?token=share", false, "", 401)
				refused("session", route, "", true, "", 401)
				refused("oauth token", route, "", false, "not-an-api-key", 401)
				continue
			}
			refused("anonymous", route, "", false, "", 401)
			// An API key or an MCP token opens nothing outside /api/ext.
			refused("api key", route, "", false, apiKey, 401)
			refused("wrong share link", route, "?token=nope", false, "", 401)
			// viewAs is for admins; the session stays the user's own otherwise.
			refused("anonymous viewAs", route, "?viewAs="+e.user.ID, false, "", 401)
			if level != LoggedOrGuest {
				refused("guest", route, "?token=share", false, "", 401)
			}
			if level == Admin {
				refused("user", route, "", true, "", 403)
			}
		}
	}
}

// An account id in the path gives nothing of another account.
func TestForeignIDs(t *testing.T) {
	e, _, report, key := matrixEnv(t)
	for _, route := range []string{"GET /api/reports/" + report, "DELETE /api/reports/" + report} {
		if status, body := matrixCall(t, e, route, "", true, ""); status != 404 || strings.Contains(body, "theirs") {
			t.Errorf("%s: %d %s", route, status, body)
		}
	}
	if status, body := matrixCall(t, e, "POST /api/reports/"+report+"/share", "", true, ""); status != 404 {
		t.Errorf("share: %d %s", status, body)
	}
	matrixCall(t, e, "DELETE /api/api-keys/"+strconv.FormatInt(key, 10), "", true, "")
	var left int
	if err := e.api.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM api_keys WHERE id = $1 AND revoked_at IS NULL`, key).Scan(&left); err != nil || left != 1 {
		t.Errorf("the other account's API key: %d %v", left, err)
	}
}
