package httpapi

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
)

func TestOnThisDayRoute(t *testing.T) {
	e := newMeServer(t, nil)
	ctx := context.Background()
	other := &db.User{ID: db.NewID(), SpotifyID: "s2", Username: "Other", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, e.api.Pool, other); err != nil {
		t.Fatal(err)
	}
	if _, err := e.api.Pool.Exec(ctx, `UPDATE users SET public_token = 'share' WHERE id = $1`, e.user.ID); err != nil {
		t.Fatal(err)
	}
	at := time.Date(time.Now().Year()-2, 5, 10, 12, 0, 0, 0, time.UTC)
	for user, track := range map[string]string{e.user.ID: "MINE", other.ID: "THEIRS"} {
		if _, err := db.InsertPlays(ctx, e.api.Pool, []db.Play{{UserID: user, TrackID: track, AlbumID: track, PrimaryArtistID: track,
			ArtistIDs: []string{track}, PlayedAt: at, DurationMs: 1000, Source: "live"}}); err != nil {
			t.Fatal(err)
		}
	}
	e.api.Stats = stats.New(e.api.Pool, "Europe/Paris")
	e.api.registerOnThisDay()
	url := e.srv.URL + "/api/on-this-day?date=05-10"

	for name, c := range map[string]struct {
		url    string
		cookie bool
	}{"owner": {url, true}, "public link": {url + "&token=share", false}} {
		resp, body := get(t, c.url, c.cookie)
		if resp.StatusCode != 200 || !strings.Contains(body, `"MINE"`) || strings.Contains(body, "THEIRS") {
			t.Errorf("%s: %d %s", name, resp.StatusCode, body)
		}
	}
	for _, u := range []string{url, url + "&token=wrong"} {
		if resp, body := get(t, u, false); resp.StatusCode != 401 {
			t.Errorf("no session: %d %s", resp.StatusCode, body)
		}
	}
	if resp, body := get(t, e.srv.URL+"/api/on-this-day?date=2026-05-10", true); resp.StatusCode != 400 {
		t.Errorf("bad date: %d %s", resp.StatusCode, body)
	}
	if resp, body := get(t, e.srv.URL+"/api/on-this-day", true); resp.StatusCode != 200 || !strings.Contains(body, `"since"`) {
		t.Errorf("today: %d %s", resp.StatusCode, body)
	}
}
