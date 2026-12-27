package httpapi

import (
	"strings"
	"testing"
)

// A share link shows statistics, not which Spotify account is behind them.
func TestShareLinkHidesTheSpotifyAccount(t *testing.T) {
	e, _, _ := accessEnv(t)
	_, body := get(t, e.srv.URL+"/api/me?token=share", false)
	if !strings.Contains(body, `"username":"Alex"`) || !strings.Contains(body, `"guest":true`) {
		t.Fatalf("guest view: %s", body)
	}
	for _, field := range []string{`"spotifyId"`, `"expiresIn"`, `"publicToken"`, `"missingScopes"`} {
		if strings.Contains(body, field) {
			t.Errorf("a guest receives %s: %s", field, body)
		}
	}
	if _, body := get(t, e.srv.URL+"/api/me", true); !strings.Contains(body, `"spotifyId":"s1"`) {
		t.Errorf("the owner still sees it: %s", body)
	}
}
