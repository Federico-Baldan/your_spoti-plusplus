package mcpserver

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// "try again in a few minutes" would be wrong for a pause of hours.
func TestToolErrorNamesTheEndOfAPause(t *testing.T) {
	tl := &tools{d: Deps{Cfg: &config.Config{}}}
	got := tl.toolError(context.Background(), "x", &spotify.Error{Status: 429, Reason: "QUOTA_EXCEEDED", RetryAfter: 3 * time.Hour}).Error()
	until := time.Now().Add(3 * time.Hour).UTC().Format("2006-01-02T15")
	if !strings.Contains(got, until) || !strings.Contains(got, "Do not retry") {
		t.Fatalf("%q", got)
	}
}

// The app's own daily budget is not Spotify's limit: an assistant must not
// report that Spotify refused.
func TestToolErrorNamesTheAppsOwnBudget(t *testing.T) {
	tl := &tools{d: Deps{Cfg: &config.Config{}}}
	got := tl.toolError(context.Background(), "x", &spotify.Error{Status: 429, Reason: spotify.ReasonBudget, RetryAfter: 3 * time.Hour}).Error()
	until := time.Now().Add(3 * time.Hour).UTC().Format("2006-01-02T15")
	if !strings.Contains(got, until) || !strings.Contains(got, "daily budget") || strings.Contains(got, "Spotify request limit reached") {
		t.Fatalf("%q", got)
	}
}
