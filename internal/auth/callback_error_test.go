package auth

import (
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/metrics"
)

// The ?error= value of the callback is chosen by the caller (who also writes
// the state cookie): it must never become a metric label or grow anything.
func TestCallbackErrorIsNotCopiedIntoMetrics(t *testing.T) {
	cfg := &config.Config{BaseURL: "http://localhost:8080", SessionKey: strings.Repeat("k", 32)}
	s := New(cfg, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	state := &http.Cookie{Name: "ys_oauth", Value: base64.RawURLEncoding.EncodeToString([]byte(`{"s":"x","n":""}`))}

	for _, c := range []struct{ raw, want string }{
		{"access_denied", "spotify_access_denied"},
		{"server_error", "spotify_other"},
		{strings.Repeat("A", 100_000), "spotify_other"},
		{"\xff", "spotify_other"}, // not UTF-8: must not panic
	} {
		req := httptest.NewRequest("GET", "/api/oauth/spotify/callback?state=x&error="+url.QueryEscape(c.raw), nil)
		req.AddCookie(state)
		rec := httptest.NewRecorder()
		s.HandleCallback(rec, req)
		if loc := rec.Header().Get("Location"); loc != "/login?error="+c.want {
			t.Errorf("error=%.20q: redirect %.60q, want %q", c.raw, loc, c.want)
		}
	}

	families, err := metrics.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range families {
		if f.GetName() != "your_spoti_logins_total" {
			continue
		}
		found = true
		for _, m := range f.GetMetric() {
			for _, l := range m.GetLabel() {
				if v := l.GetValue(); len(v) > 40 || strings.Contains(v, "server_error") {
					t.Errorf("label from request data: %.60q (%d bytes)", v, len(v))
				}
			}
		}
	}
	if !found {
		t.Error("the login counter is not registered")
	}
}
