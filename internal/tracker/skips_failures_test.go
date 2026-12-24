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

// A failing player poll is recorded for the notifications until one works.
func TestSkipFailuresAreRecorded(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	status := http.StatusForbidden
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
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
	failures := func() (n int, since time.Time) {
		if err := pool.QueryRow(ctx, `SELECT count(*), coalesce(min(failed_at), 'epoch') FROM job_failures WHERE job = 'skips'`).Scan(&n, &since); err != nil {
			t.Fatal(err)
		}
		return n, since
	}
	tr.pollSkips(ctx, u)
	n, first := failures()
	if n != 1 {
		t.Fatalf("not recorded: %d", n)
	}
	tr.pollSkips(ctx, u)
	if _, again := failures(); !again.Equal(first) {
		t.Error("the first failure counts")
	}
	status = http.StatusNoContent
	tr.pollSkips(ctx, u)
	if n, _ := failures(); n != 0 {
		t.Error("not cleared")
	}
	// after a restart an old record is cleared by the first success
	if err := db.SetJobFailed(ctx, pool, "skips", u.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	tr = New(&config.Config{SkipPollInterval: 10 * time.Second}, pool, sp, log)
	tr.pollSkips(ctx, u)
	if n, _ := failures(); n != 0 {
		t.Error("old record not cleared")
	}
}
