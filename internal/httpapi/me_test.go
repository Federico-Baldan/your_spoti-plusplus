package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

type meEnv struct {
	srv  *httptest.Server
	user *db.User
	api  *API
}

// newMeServer serves the user routes for one user with a session, and a
// Spotify API answered by handle.
func newMeServer(t *testing.T, handle http.HandlerFunc) *meEnv {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	fake := httptest.NewServer(handle)
	t.Cleanup(fake.Close)
	cfg := &config.Config{SessionKey: testSessionKey, DefaultTimezone: "Europe/Paris", BaseURL: srv.URL}
	exp := time.Now().Add(time.Hour)
	u := &db.User{ID: db.NewID(), SpotifyID: "s1", Username: "Alex", Settings: db.DefaultSettings(),
		AccessToken: "a", RefreshToken: "r", TokenExpiresAt: &exp, Scopes: strings.Join(spotify.Scopes, " ")}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		auth.HashToken(testSessionKey, "tok"), u.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	sp := spotify.New("id", "secret", &auth.TokenStore{Pool: pool, Log: log}, nil)
	sp.SetBaseURLs(fake.URL+"/v1", fake.URL)
	authSvc := auth.New(cfg, pool, sp, log)
	a := &API{Router: &Router{Mux: mux, Auth: authSvc, Pool: pool, Log: log}, Cfg: cfg, Pool: pool, Auth: authSvc, Spotify: sp, Log: log}
	a.registerUser()
	return &meEnv{srv: srv, user: u, api: a}
}

func (e *meEnv) me(t *testing.T) map[string]any {
	t.Helper()
	resp, body := get(t, e.srv.URL+"/api/me", true)
	var out struct{ User map[string]any }
	if err := json.Unmarshal([]byte(body), &out); err != nil || resp.StatusCode != 200 {
		t.Fatalf("me: %d %s", resp.StatusCode, body)
	}
	return out.User
}

func TestMeReportsSpotifyPause(t *testing.T) {
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(429)
		io.WriteString(w, `{"error":{"status":429,"message":"API quota exceeded","reason":"QUOTA_EXCEEDED"}}`)
	})
	if v := e.me(t)["spotifyBlockedUntil"]; v != nil {
		t.Fatalf("not blocked yet: %v", v)
	}
	if _, err := e.api.Spotify.GetTrack(context.Background(), e.user.ID, "t"); err == nil {
		t.Fatal("quota error expected")
	}
	ms, ok := e.me(t)["spotifyBlockedUntil"].(float64)
	if in := time.Until(time.UnixMilli(int64(ms))); !ok || in < 59*time.Minute || in > time.Hour {
		t.Fatalf("spotifyBlockedUntil %v", ms)
	}
}

// The web app computes interval bounds in the zone the statistics use.
func TestMeReportsStatisticsTimezone(t *testing.T) {
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) })
	if got := e.me(t)["effectiveTimezone"]; got != "Europe/Paris" {
		t.Fatalf("server default: %v", got)
	}
	if _, err := e.api.Pool.Exec(context.Background(),
		`UPDATE users SET settings = settings || '{"timezone":"Asia/Tokyo"}' WHERE id = $1`, e.user.ID); err != nil {
		t.Fatal(err)
	}
	if got := e.me(t)["effectiveTimezone"]; got != "Asia/Tokyo" {
		t.Fatalf("own setting: %v", got)
	}
}

func TestMeReportsSpotifyLoginExpiry(t *testing.T) {
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) })
	// Unknown for accounts from before this was stored.
	if v, ok := e.me(t)["spotifyLoginExpiresAt"]; !ok || v != nil {
		t.Fatalf("unknown: %v %v", v, ok)
	}
	at := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	if _, err := e.api.Pool.Exec(context.Background(), `UPDATE users SET authorized_at = $2 WHERE id = $1`, e.user.ID, at); err != nil {
		t.Fatal(err)
	}
	want := at.AddDate(0, 0, 180).UnixMilli()
	if got, _ := e.me(t)["spotifyLoginExpiresAt"].(float64); int64(got) != want {
		t.Fatalf("expiry: %v, want %d", got, want)
	}
}
