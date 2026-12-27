package httpapi

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
)

// A click refused for Spotify's request limit is named as such, with the wait,
// so that the web app can say it in the reader's language.
func TestSpotifyLimitIsNamed(t *testing.T) {
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(429)
		io.WriteString(w, `{"error":{"status":429,"message":"API quota exceeded","reason":"QUOTA_EXCEEDED"}}`)
	})
	e.api.Router.Handle("POST /api/spotify/play", Logged, e.api.play)
	for _, body := range []string{`{"id":"t"}`, `{"id":"a","type":"album"}`} {
		status, got := send(t, http.MethodPost, e.srv.URL+"/api/spotify/play", "application/json", strings.NewReader(body))
		wait, _ := got["retryAfter"].(float64)
		if status != 429 || got["code"] != "SPOTIFY_LIMIT" || wait < 3500 || wait > 3600 {
			t.Errorf("%s: %d %v", body, status, got)
		}
	}
}

// The song page asks for statistics and rank at once: an unknown song is
// looked up once, not twice.
func TestUnknownSongIsLookedUpOnce(t *testing.T) {
	var lookups atomic.Int32
	e := newMeServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1/tracks/"):
			lookups.Add(1)
			time.Sleep(200 * time.Millisecond)
			io.WriteString(w, `{"id":"t1","name":"One","duration_ms":1000}`)
		default:
			w.WriteHeader(404)
		}
	})
	e.api.Stats = stats.New(e.api.Pool, "Europe/Paris")
	who := &auth.Identity{User: e.user}
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if err := e.api.ensureItem(context.Background(), who, stats.KindTrack, "t1"); err != nil {
				t.Error(err)
			}
			if ok, err := e.api.Stats.Exists(context.Background(), stats.KindTrack, "t1"); !ok {
				t.Error("returned before the song was stored", err)
			}
		})
	}
	wg.Wait()
	if n := lookups.Load(); n != 1 {
		t.Errorf("%d lookups", n)
	}
}
