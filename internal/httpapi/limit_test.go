package httpapi

import (
	"io"
	"net/http"
	"strings"
	"testing"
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
