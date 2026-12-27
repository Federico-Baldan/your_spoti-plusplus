package spotify

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Spotify sends a "next" page even when nothing follows. Asking for it doubles
// every read of recently-played, which has a daily quota.
func TestRecentlyPlayedStopsAtAShortPage(t *testing.T) {
	item := `{"played_at":"2026-06-10T12:00:00Z","track":{"id":"t"}}`
	for items, want := range map[int]int{1: 1, 50: 2} {
		c, calls := scripted(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("after") == "2" {
				io.WriteString(w, `{"items":[]}`)
				return
			}
			io.WriteString(w, `{"items":[`+strings.TrimSuffix(strings.Repeat(item+",", items), ",")+
				`],"next":"more","cursors":{"after":"2"}}`)
		})
		got, err := c.RecentlyPlayed(context.Background(), "u", time.UnixMilli(1))
		if err != nil || len(got) != items || len(calls()) != want {
			t.Errorf("%d items: %d read with %d requests, %v", items, len(got), len(calls()), err)
		}
	}
}
