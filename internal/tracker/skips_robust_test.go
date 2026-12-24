package tracker

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// A paused player that stays paused is one playback, not one every 30 minutes.
func TestSkipStatePausedPlayerIsNotPlayedAgain(t *testing.T) {
	const iv = 30 * time.Second
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for name, playedFirst := range map[string]bool{"paused after playing": true, "paused when first seen": false} {
		t.Run(name, func(t *testing.T) {
			s := &skipState{}
			var events []PlaybackEvent
			now := t0
			if playedFirst {
				events = append(events, s.observe(now, state("a", 200_000, 60_000, true), iv)...)
			}
			for range 24 * 60 * 2 {
				now = now.Add(iv)
				events = append(events, s.observe(now, state("a", 200_000, 60_000, false), iv)...)
			}
			want := 0
			if playedFirst {
				want = 1
			}
			if len(events) != want || s.cur != nil {
				t.Fatalf("%d playbacks (want %d), running %+v", len(events), want, s.cur)
			}
			// resuming starts a new playback
			s.observe(now.Add(iv), state("a", 200_000, 61_000, true), iv)
			if s.cur == nil || s.cur.TrackID != "a" {
				t.Fatalf("resumed: %+v", s.cur)
			}
		})
	}
}

// playerEnv: one user and a player that shows the track returned by current.
func playerEnv(t *testing.T, current func() string) (*Tracker, *pgxpool.Pool, *db.User) {
	t.Helper()
	pool := dbtest.New(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/me/player" {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"is_playing":true,"progress_ms":20000,"currently_playing_type":"track",`+
			`"item":{"id":"`+current()+`","type":"track","duration_ms":200000},"device":{"name":"d"}}`)
	}))
	t.Cleanup(srv.Close)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sp := spotify.New("id", "secret", &auth.TokenStore{Pool: pool, Log: log}, nil)
	sp.SetBaseURLs(srv.URL+"/v1", srv.URL)
	exp := time.Now().Add(time.Hour)
	u := &db.User{ID: db.NewID(), SpotifyID: "sp", Username: "n", Settings: db.DefaultSettings(), AccessToken: "a",
		RefreshToken: "r", TokenExpiresAt: &exp, Scopes: strings.Join(spotify.Scopes, " ")}
	if err := db.InsertUser(context.Background(), pool, u); err != nil {
		t.Fatal(err)
	}
	return New(&config.Config{SkipPollInterval: time.Second}, pool, sp, log), pool, u
}

func stored(t *testing.T, pool *pgxpool.Pool, track string) (n int) {
	t.Helper()
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM playback_events WHERE track_id = $1`, track).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A finished playback that cannot be stored is kept for the next poll.
func TestFinishedPlaybackSurvivesAFailedInsert(t *testing.T) {
	var track atomic.Value
	track.Store("a")
	tr, pool, u := playerEnv(t, func() string { return track.Load().(string) })
	ctx := context.Background()
	tr.pollSkips(ctx, u)
	exec := func(sql string) {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`ALTER TABLE playback_events RENAME TO gone`)
	track.Store("b")
	tr.pollSkips(ctx, u)
	exec(`ALTER TABLE gone RENAME TO playback_events`)
	tr.pollSkips(ctx, u)
	if n := stored(t, pool, "a"); n != 1 {
		t.Fatalf("the playback of a is stored %d times", n)
	}
}

// Shutting down waits for a poll that is storing a playback.
func TestShutdownWaitsForTheRunningSave(t *testing.T) {
	var calls atomic.Int32
	var track atomic.Value
	track.Store("a")
	tr, pool, _ := playerEnv(t, func() string { calls.Add(1); return track.Load().(string) })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { tr.RunSkipTracker(ctx); close(done) }()
	wait := func(n int32) {
		for deadline := time.Now().Add(10 * time.Second); calls.Load() < n; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("poll %d never came", n)
			}
		}
	}
	wait(1)
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(context.Background(), `LOCK TABLE playback_events IN EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	track.Store("b")
	wait(2)
	time.Sleep(300 * time.Millisecond) // the insert of "a" now waits for the lock
	cancel()
	select {
	case <-done:
		t.Error("returned while a playback was being stored")
	case <-time.After(500 * time.Millisecond):
	}
	if err := tx.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	<-done
	if a, b := stored(t, pool, "a"), stored(t, pool, "b"); a != 1 || b != 1 {
		t.Fatalf("stored a %d times, b %d times", a, b)
	}
}

type countingHandler struct {
	slog.Handler
	mu sync.Mutex
	n  int
}

func (h *countingHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *countingHandler) Handle(_ context.Context, r slog.Record) error {
	if r.Level >= slog.LevelError {
		h.mu.Lock()
		h.n++
		h.mu.Unlock()
	}
	return nil
}

// While the database is down the user list is not asked for every second.
func TestSkipTrackerWaitsAfterADatabaseError(t *testing.T) {
	pool := dbtest.New(t)
	down, err := pgxpool.NewWithConfig(context.Background(), pool.Config())
	if err != nil {
		t.Fatal(err)
	}
	down.Close()
	h := &countingHandler{Handler: slog.DiscardHandler}
	tr := New(&config.Config{SkipPollInterval: time.Second}, down, spotify.New("id", "secret", nil, nil), slog.New(h))
	ctx, cancel := context.WithTimeout(context.Background(), 4500*time.Millisecond)
	defer cancel()
	tr.RunSkipTracker(ctx)
	if h.n != 1 {
		t.Fatalf("%d errors logged in 4.5 s", h.n)
	}
}
