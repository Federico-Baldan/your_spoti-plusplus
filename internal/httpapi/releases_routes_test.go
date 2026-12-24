package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/releases"
)

func TestNewReleasesRoutes(t *testing.T) {
	var mu sync.Mutex
	var played []string
	e := newMeServer(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		b, _ := io.ReadAll(r.Body)
		played = append(played, r.URL.Path+" "+string(b))
		w.WriteHeader(http.StatusNoContent)
	})
	ctx := context.Background()
	other := &db.User{ID: db.NewID(), SpotifyID: "s2", Username: "Other", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, e.api.Pool, other); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.api.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE users SET public_token = 'share' WHERE id = $1`, e.user.ID)
	for user, id := range map[string]string{e.user.ID: "MINE", other.ID: "THEIRS"} {
		exec(`INSERT INTO releases (id, name, release_date, release_date_precision, sort_date, discovered_at)
			VALUES ($1, $1 || '-name', '2026-01-01', 'day', current_date, now())`, id)
		exec(`INSERT INTO artist_releases (artist_id, release_id, album_group) VALUES ($1, $1, 'album')`, id)
		exec(`INSERT INTO followed_artists (user_id, artist_id) VALUES ($1, $2)`, user, id)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	e.api.Releases = releases.New(e.api.Pool, e.api.Spotify, log, "Europe/Paris")
	e.api.registerReleases()
	e.api.registerStats()
	base := e.srv.URL + "/api/new-releases"

	resp, body := get(t, base, true)
	if resp.StatusCode != 200 || !strings.Contains(body, `"MINE"`) || strings.Contains(body, "THEIRS") {
		t.Fatalf("own: %d %s", resp.StatusCode, body)
	}
	// Only the logged in account: no public link, no "view as".
	for _, u := range []string{base, base + "?token=share"} {
		if resp, body := get(t, u, false); resp.StatusCode != 401 {
			t.Errorf("%s without session: %d %s", u, resp.StatusCode, body)
		}
	}
	if resp, body := get(t, base+"?viewAs="+url.QueryEscape(other.ID), true); strings.Contains(body, "THEIRS") {
		t.Errorf("viewAs: %d %s", resp.StatusCode, body)
	}
	if resp, body := get(t, base+"?since=2020-01-01T00:00:00.000001%2B01:00", true); resp.StatusCode != 200 || !strings.Contains(body, `"isNew":true`) {
		t.Errorf("since: %d %s", resp.StatusCode, body)
	}
	for _, q := range []string{"?type=compilation", "?nb=0", "?nb=101", "?offset=-1", "?since=yesterday"} {
		if resp, _ := get(t, base+q, true); resp.StatusCode != 400 {
			t.Errorf("%s: %d", q, resp.StatusCode)
		}
	}
	if resp, body := get(t, base+"?type=single", true); resp.StatusCode != 200 || strings.Contains(body, "MINE") {
		t.Errorf("singles: %d %s", resp.StatusCode, body)
	}

	// Writes: session only.
	for _, u := range []string{base + "/seen", base + "/refresh"} {
		req, _ := http.NewRequest(http.MethodPost, u+"?token=share", nil)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 401 {
			t.Errorf("%s without session: %d", u, res.StatusCode)
		}
	}
	if code, m := send(t, http.MethodPost, base+"/seen", "", nil); code != 204 {
		t.Errorf("seen: %d %v", code, m)
	}
	if code, m := send(t, http.MethodPost, base+"/refresh", "", nil); code != 202 || m["refreshAt"] == nil {
		t.Errorf("refresh: %d %v", code, m)
	}
	if code, m := send(t, http.MethodPost, base+"/refresh", "", nil); code != 429 || m["code"] != "REFRESH_COOLDOWN" {
		t.Errorf("cooldown: %d %v", code, m)
	}
	var states int
	if err := e.api.Pool.QueryRow(ctx, `SELECT count(*) FROM release_state WHERE user_id <> $1`, e.user.ID).Scan(&states); err != nil || states != 0 {
		t.Errorf("state of others written: %v %d", err, states)
	}
	exec(`UPDATE users SET scopes = 'user-read-recently-played' WHERE id = $1`, e.user.ID)
	exec(`UPDATE release_state SET refreshed_at = NULL`)
	if code, m := send(t, http.MethodPost, base+"/refresh", "", nil); code != 400 || m["code"] != "MISSING_SCOPES" {
		t.Errorf("refresh without the permission: %d %v", code, m)
	}
	if _, body := get(t, base, true); !strings.Contains(body, `"missingScope":true`) {
		t.Errorf("missing scope: %s", body)
	}

	// An album is played as a whole.
	code, m := send(t, http.MethodPost, e.srv.URL+"/api/spotify/play", "application/json", strings.NewReader(`{"id":"MINE","type":"album"}`))
	mu.Lock()
	defer mu.Unlock()
	if code >= 300 || len(played) != 1 || !strings.Contains(played[0], `"context_uri":"spotify:album:MINE"`) {
		t.Errorf("play: %d %v %v", code, m, played)
	}
}

// Switched off: saved with the settings, and no refresh can be queued.
func TestNewReleasesOffRoutes(t *testing.T) {
	e := newMeServer(t, nil)
	e.api.Releases = releases.New(e.api.Pool, e.api.Spotify, slog.New(slog.DiscardHandler), "Europe/Paris")
	e.api.registerReleases()
	base := e.srv.URL + "/api/new-releases"

	if code, body := request(t, "POST", e.srv.URL+"/api/settings", "tok", `{"releasesTracking":"no"}`); code != 400 {
		t.Errorf("not a boolean: %d %s", code, body)
	}
	if code, body := request(t, "POST", e.srv.URL+"/api/settings", "tok", `{"releasesTracking":false}`); code != 204 {
		t.Fatalf("%d %s", code, body)
	}
	if got := e.me(t)["settings"].(map[string]any)["releasesTracking"]; got != false {
		t.Errorf("setting: %v", got)
	}
	if code, body := request(t, "GET", base, "tok", ""); code != 200 || !strings.Contains(body, `"off":"account"`) {
		t.Errorf("list: %d %s", code, body)
	}
	if code, body := request(t, "POST", base+"/refresh", "tok", ""); code != 409 || !strings.Contains(body, "RELEASES_OFF") {
		t.Errorf("refresh: %d %s", code, body)
	}
	e.api.Releases.Disabled = true
	if code, body := request(t, "GET", base, "tok", ""); code != 200 || !strings.Contains(body, `"off":"server"`) {
		t.Errorf("server off: %d %s", code, body)
	}
}
