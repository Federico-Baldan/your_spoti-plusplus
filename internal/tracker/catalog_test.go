package tracker

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// A failing album or artist lookup must not lose plays: they are stored with
// the names from recently-played, and the details are fetched later.
func TestCatalogErrorDoesNotLosePlays(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	var calls int32
	healthy := fakeSpotify(t, &calls)
	defer healthy.Close()
	blocked := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1/albums/") || strings.HasPrefix(r.URL.Path, "/v1/artists/") {
			w.Header().Set("Retry-After", "3600")
			w.WriteHeader(429)
			io.WriteString(w, `{"error":{"status":429,"message":"quota","reason":"QUOTA_EXCEEDED"}}`)
			return
		}
		healthy.Config.Handler.ServeHTTP(w, r)
	}))
	defer blocked.Close()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	newTracker := func(srv *httptest.Server) *Tracker {
		sp := spotify.New("id", "secret", &auth.TokenStore{Pool: pool, Log: log}, nil)
		sp.SetBaseURLs(srv.URL+"/v1", srv.URL)
		return New(&config.Config{PollInterval: time.Minute}, pool, sp, log)
	}
	exp := time.Now().Add(time.Hour)
	last := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	u := &db.User{ID: db.NewID(), SpotifyID: "sp", Username: "n", Settings: db.DefaultSettings(), AccessToken: "tok",
		RefreshToken: "ref", TokenExpiresAt: &exp, LastTimestamp: &last}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}

	n, err := newTracker(blocked).SyncUser(ctx, u)
	if err != nil || n != 2 {
		t.Fatalf("plays must be stored: n=%d err=%v", n, err)
	}
	row := func() (album, released, artist string, genres int) {
		err := pool.QueryRow(ctx, `SELECT al.name, al.release_date, ar.name, cardinality(ar.genres)
			FROM plays p JOIN albums al ON al.id = p.album_id JOIN artists ar ON ar.id = p.primary_artist_id
			WHERE p.track_id = 't1'`).Scan(&album, &released, &artist, &genres)
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	if album, _, artist, genres := row(); album != "Album" || artist != "A" || genres != 0 {
		t.Fatalf("placeholder: %q %q %d", album, artist, genres)
	}

	// Later, with Spotify answering again, the details arrive.
	u2, err := db.GetUser(ctx, pool, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	tr := newTracker(healthy)
	if _, err := tr.SyncUser(ctx, u2); err != nil {
		t.Fatal(err)
	}
	if album, released, artist, genres := row(); album != "Album al1" || released != "2020-01-01" || artist != "Artist ar1" || genres != 1 {
		t.Fatalf("enriched: %q %q %q %d", album, released, artist, genres)
	}
	before := atomic.LoadInt32(&calls)
	if _, err := tr.SyncUser(ctx, u2); err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt32(&calls) - before; got != 1 {
		t.Fatalf("nothing left to fetch, made %d calls", got)
	}
}
