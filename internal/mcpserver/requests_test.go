package mcpserver_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// A track of the catalogue is not asked from Spotify again: an assistant may
// tag many songs, out of a small daily quota.
func TestKnownTrackIsNotAskedAgain(t *testing.T) {
	var lookups atomic.Int32
	spotifyAPI := localSpotify()
	fs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/tracks/") || strings.HasPrefix(r.URL.Path, "/v1/tracks/") {
			lookups.Add(1)
		}
		spotifyAPI.ServeHTTP(w, r)
	}))
	defer fs.Close()
	e := newEnv(t, fs.URL)
	_, access, _ := e.authorize(e.session(e.admin.ID))
	s := e.mcpSession(access)

	mustOK(t, s, "superlike_track", map[string]any{"track": "t2"})
	first := lookups.Load()
	if first != 1 {
		t.Fatalf("%d lookups for a new track", first)
	}
	mustOK(t, s, "superlike_track", map[string]any{"track": "t2"})
	mustOK(t, s, "add_track_context", map[string]any{"track": "t2", "context": "gym"})
	if n := lookups.Load() - first; n != 0 {
		t.Errorf("%d lookups for a known track", n)
	}
}
