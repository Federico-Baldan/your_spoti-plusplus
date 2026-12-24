package tracker

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// A rate limit is no failure of the skip tracker, and the next poll waits for
// the end of the pause.
func TestSkipPollerKeepsAShortRateLimit(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Retry-After", "100")
		w.WriteHeader(429)
	}))
	defer srv.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sp := spotify.New("id", "secret", &auth.TokenStore{Pool: pool, Log: log}, nil)
	sp.SetBaseURLs(srv.URL+"/v1", srv.URL)
	exp := time.Now().Add(time.Hour)
	u := &db.User{ID: db.NewID(), SpotifyID: "sp", Username: "n", Settings: db.DefaultSettings(), AccessToken: "a",
		RefreshToken: "r", TokenExpiresAt: &exp}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	tr := New(&config.Config{SkipPollInterval: 10 * time.Second}, pool, sp, log)
	start := time.Now()
	next := tr.pollSkips(ctx, u)
	var failures int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM job_failures WHERE job = 'skips'`).Scan(&failures); err != nil {
		t.Fatal(err)
	}
	if failures != 0 || next < 90*time.Second || time.Since(start) > 2*time.Second {
		t.Fatalf("failures %d, next poll in %v, took %v", failures, next, time.Since(start))
	}
	tr.pollSkips(ctx, u)
	if calls != 1 {
		t.Fatalf("%d requests during the pause", calls)
	}
}
