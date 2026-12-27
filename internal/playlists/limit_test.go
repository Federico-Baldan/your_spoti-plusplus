package playlists

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// A backup stopped by Spotify's request limit is not a failed one, and after
// the first refusal it leaves the other playlists alone.
func TestBackupStoppedByTheLimitIsNotFailed(t *testing.T) {
	s, f, u := setup(t)
	f.lists["mine2"] = &fakeList{id: "mine2", name: "Zweite", owner: "me", tracks: []string{"a"}}
	f.order = append(f.order, "mine2")
	var asked []string
	f.fail = func(w http.ResponseWriter, r *http.Request) bool {
		if !strings.HasPrefix(r.URL.Path, "/v1/playlists/") {
			return false
		}
		asked = append(asked, r.URL.Path)
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(429)
		io.WriteString(w, `{"error":{"status":429,"message":"Too many requests"}}`)
		return true
	}
	if !s.lock(u.ID) {
		t.Fatal("locked")
	}
	s.runUser(ctx, u)
	for _, path := range asked {
		if path != asked[0] {
			t.Errorf("went on to %s after the refusal", path)
			break
		}
	}
	o, err := s.List(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	if o.Failed || !o.Limited {
		t.Errorf("failed %v, limited %v", o.Failed, o.Limited)
	}
	var deleted int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM playlist_backups WHERE deleted_at IS NOT NULL`).Scan(&deleted); err != nil || deleted != 0 {
		t.Errorf("%d playlists marked deleted, %v", deleted, err)
	}

	// the next good run clears the notice
	f.fail = nil
	s.lock(u.ID)
	s.runUser(ctx, u)
	if o, err = s.List(ctx, u); err != nil || o.Limited || o.Failed {
		t.Errorf("after a good run: %+v %v", o, err)
	}
}

// Names looked up while a page loads are the app's own errand, not a click:
// they are paced and count against the budget like the jobs' requests.
func TestContextNamesOfAPageAreNotAClick(t *testing.T) {
	s, f, u := setup(t)
	for i := range 5 {
		if _, err := s.pool.Exec(ctx, `INSERT INTO playback_events (user_id, track_id, started_at, ended_at, progress_ms, duration_ms, skipped, end_reason, context_uri)
			VALUES ($1, 't', now() - $2 * interval '1 minute', now(), 1, 2, false, 'x', 'spotify:playlist:p' || $2::text)`, u.ID, i); err != nil {
			t.Fatal(err)
		}
	}
	s.sp.SetPace(time.Hour, 2)
	start := time.Now()
	s.ResolveQuick(ctx, u)
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) != 2 || time.Since(start) > 4*time.Second {
		t.Errorf("%d requests after %v: %v", len(f.calls), time.Since(start), f.calls)
	}
}
