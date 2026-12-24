package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/playlists"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// The apply route takes the selected rows and removes nothing else.
func TestCleanupApplyRoute(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &config.Config{SessionKey: testSessionKey}
	scopes := strings.Join(spotify.Scopes, " ")
	exp := time.Now().Add(time.Hour)
	u := &db.User{ID: db.NewID(), SpotifyID: "s1", Username: "me", Settings: db.DefaultSettings(),
		AccessToken: "a", RefreshToken: "r", TokenExpiresAt: &exp, Scopes: scopes}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		auth.HashToken(testSessionKey, "tok"), u.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	list := []string{"x", "y", "x"}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var body struct {
			URIs     []string
			Position int
			Items    []struct{ URI string }
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/playlists/p1":
			_, _ = w.Write([]byte(`{"id": "p1", "name": "Mine", "owner": {"id": "s1"}}`))
		case "GET /v1/playlists/p1/items":
			items := []any{}
			for _, id := range list {
				items = append(items, map[string]any{"item": map[string]any{"id": id, "name": id, "uri": "spotify:track:" + id, "type": "track"}})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "total": len(list)})
		case "DELETE /v1/playlists/p1/items":
			for _, it := range body.Items {
				list = slices.DeleteFunc(list, func(id string) bool { return "spotify:track:"+id == it.URI })
			}
			_, _ = w.Write([]byte(`{"snapshot_id": "s"}`))
		case "POST /v1/playlists/p1/items":
			list = slices.Insert(list, body.Position, strings.TrimPrefix(body.URIs[0], "spotify:track:"))
			_, _ = w.Write([]byte(`{"snapshot_id": "s"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(fake.Close)
	sp := spotify.New("id", "secret", &auth.TokenStore{Pool: pool, Log: log}, nil)
	sp.SetBaseURLs(fake.URL+"/v1", fake.URL)

	mux := http.NewServeMux()
	authSvc := auth.New(cfg, pool, sp, log)
	a := &API{Router: &Router{Mux: mux, Auth: authSvc, Pool: pool, Log: log}, Cfg: cfg, Pool: pool,
		Spotify: sp, Auth: authSvc, Playlists: playlists.New(pool, sp, log, time.Hour), Log: log}
	a.registerLibrary()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	apply := func(body string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest("POST", srv.URL+"/api/cleanup/p1/apply", bytes.NewReader([]byte(body)))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "tok"})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(data)
	}
	got := func() string {
		mu.Lock()
		defer mu.Unlock()
		return strings.Join(list, ",")
	}

	if status, body := apply(`{"trackIds":["x"],"archive":null}`); status != 409 || !strings.Contains(body, "SOURCE_CHANGED") || got() != "x,y,x" {
		t.Fatalf("ids of a duplicated song: %d %s, list %s", status, body, got())
	}
	for _, body := range []string{`{}`, `{"trackIds":["y"],"entries":[{"id":"x","position":0,"copies":2}]}`} {
		if status, out := apply(body); status != 400 {
			t.Errorf("%s: %d %s", body, status, out)
		}
	}
	if status, body := apply(`{"entries":[{"id":"x","position":2,"copies":2}],"archive":null}`); status != 200 || got() != "x,y" {
		t.Fatalf("one of two copies: %d %s, list %s", status, body, got())
	}
}
