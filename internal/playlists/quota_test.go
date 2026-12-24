package playlists

import (
	"io"
	"net/http"
	"testing"
)

// quotaError answers like Spotify when the developer quota is used up.
func quotaError(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "3600")
	w.WriteHeader(429)
	io.WriteString(w, `{"error":{"status":429,"message":"API quota exceeded","reason":"QUOTA_EXCEEDED"}}`)
}

// A quota error says nothing about the playlist: its name is not recorded as
// failed (that would postpone the next try by 7 days).
func TestContextNamesStopAtQuota(t *testing.T) {
	s, f, u := setup(t)
	for _, uri := range []string{"spotify:playlist:q1", "spotify:playlist:q2"} {
		if _, err := s.pool.Exec(ctx, `INSERT INTO playback_events (user_id, track_id, started_at, ended_at, progress_ms, duration_ms,
			skipped, end_reason, context_uri) VALUES ($1, 'l2', now(), now(), 5000, 180000, false, 'track_change', $2)`, u.ID, uri); err != nil {
			t.Fatal(err)
		}
	}
	f.fail = func(w http.ResponseWriter, _ *http.Request) bool { quotaError(w); return true }
	if err := s.ResolveContextNames(ctx, u, 50); err == nil {
		t.Fatal("quota error expected")
	}
	var n int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM context_names`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("stored %d names, %v", n, err)
	}
	if len(f.calls) != 1 {
		t.Fatalf("calls %v", f.calls)
	}
}
