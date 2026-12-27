package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

// Two changes of the instance settings that overlap must both be kept: closing
// the registration is not undone by a save of another switch.
func TestOverlappingPreferenceSavesKeepBoth(t *testing.T) {
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) })
	ctx := context.Background()
	if _, err := e.api.Pool.Exec(ctx, `UPDATE users SET admin = true WHERE id = $1`, e.user.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveGlobalPreferences(ctx, e.api.Pool, db.GlobalPreferences{AllowRegistrations: true, AllowAffinity: true}); err != nil {
		t.Fatal(err)
	}
	// The first change closes the registration and is not committed yet.
	tx, err := e.api.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `UPDATE global_preferences SET allow_registrations = false WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	second := make(chan int, 1)
	go func() {
		req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/global/preferences", strings.NewReader(`{"allowAffinity":false}`))
		req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "tok"})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Error(err)
			second <- 0
			return
		}
		resp.Body.Close()
		second <- resp.StatusCode
	}()
	// Wait until the second one waits for the first.
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		var waiting bool
		if err := e.api.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock')`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the second save never reached the row")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if code := <-second; code != http.StatusOK {
		t.Fatal(code)
	}
	p, err := db.GetGlobalPreferences(ctx, e.api.Pool)
	if err != nil {
		t.Fatal(err)
	}
	if p.AllowRegistrations || p.AllowAffinity {
		t.Fatalf("both switches must be off: %+v", p)
	}
}
