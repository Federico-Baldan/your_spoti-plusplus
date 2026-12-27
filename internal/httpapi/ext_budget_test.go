package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/playlists"
)

// spentBudgets are saved request counters with the day's budgets used up.
type spentBudgets struct{}

func (spentBudgets) LoadLimits(context.Context) (string, error) {
	hour := time.Now().Unix() / 3600
	counts := map[string]map[int64]int{}
	for _, group := range []string{"library", "playlists"} {
		counts[group] = map[int64]int{hour: 100000}
	}
	b, err := json.Marshal(map[string]any{"counts": counts})
	return string(b), err
}

func (spentBudgets) SaveLimits(context.Context, string) error { return nil }

// A backup started by a program with an API key is a job like the app's own: it
// keeps to the daily request budget. A click in the web app is never held back.
func TestBackupsStartedByAPIKeyKeepToTheBudget(t *testing.T) {
	var calls atomic.Int32
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		io.WriteString(w, `{"items":[],"total":0}`)
	})
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	e.api.Playlists = playlists.New(e.api.Pool, e.api.Spotify, log, time.Hour)
	e.api.registerLibrary()
	e.api.registerExt()
	if err := e.api.Spotify.KeepLimits(ctx, spentBudgets{}); err != nil {
		t.Fatal(err)
	}
	key, shown := auth.NewAPIKey()
	if _, err := db.InsertAPIKey(ctx, e.api.Pool, e.user.ID, "dl", shown, auth.HashToken(testSessionKey, key)); err != nil {
		t.Fatal(err)
	}
	run := func(path string, set func(*http.Request)) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, e.srv.URL+path, strings.NewReader(""))
		set(req)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusAccepted {
			t.Fatalf("%s: %d", path, resp.StatusCode)
		}
		for deadline := time.Now().Add(10 * time.Second); e.api.Playlists.Running(e.user.ID); {
			if time.Now().After(deadline) {
				t.Fatal("the backup does not end")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}

	run("/api/ext/v1/backups/run", func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+key) })
	if n := calls.Load(); n != 0 {
		t.Fatalf("a key caused %d Spotify requests beyond the budget", n)
	}
	run("/api/backups/run", func(r *http.Request) { r.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "tok"}) })
	if calls.Load() == 0 {
		t.Fatal("a click in the web app must still be served")
	}
}
