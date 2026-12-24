package httpapi

import (
	"context"
	"strings"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
)

const podcastRange = "start=2000-01-01&end=2100-01-01"

func TestPodcastRoutes(t *testing.T) {
	e := newMeServer(t, nil)
	ctx := context.Background()
	other := &db.User{ID: db.NewID(), SpotifyID: "s2", Username: "Other", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, e.api.Pool, other); err != nil {
		t.Fatal(err)
	}
	if _, err := e.api.Pool.Exec(ctx, `UPDATE users SET public_token = 'share' WHERE id = $1`, e.user.ID); err != nil {
		t.Fatal(err)
	}
	for user, who := range map[string]string{e.user.ID: "MINE", other.ID: "THEIRS"} {
		if _, err := e.api.Pool.Exec(ctx, `INSERT INTO streaming_history (user_id, format, ts, ms_played, item_type, uri, episode_name, show_name, raw)
			VALUES ($1, 'full-privacy', '2026-01-01', 60000, 'episode', 'spotify:episode:' || $2, $2 || '-ep', $2 || '-show', '{}')`,
			user, who); err != nil {
			t.Fatal(err)
		}
	}
	e.api.Stats = stats.New(e.api.Pool, "Europe/Paris")
	e.api.registerPodcasts()

	paths := []string{"summary?", "time_per?timeSplit=month&", "shows?nb=10&", "episodes?nb=10&", "episodes?nb=10&show=MINE-show&"}
	for _, p := range paths {
		url := e.srv.URL + "/api/podcasts/" + p + podcastRange
		for name, c := range map[string]struct {
			url    string
			cookie bool
		}{"owner": {url, true}, "public link": {url + "&token=share", false}} {
			resp, body := get(t, c.url, c.cookie)
			if resp.StatusCode != 200 || strings.Contains(body, "THEIRS") {
				t.Errorf("%s %s: %d %s", name, p, resp.StatusCode, body)
			}
		}
		for _, u := range []string{url, url + "&token=wrong"} {
			if resp, body := get(t, u, false); resp.StatusCode != 401 {
				t.Errorf("no session %s: %d %s", u, resp.StatusCode, body)
			}
		}
	}
	for p, want := range map[string]string{
		"summary?":                         `"ms":60000`,
		"shows?nb=10&":                     `"name":"MINE-show"`,
		"episodes?nb=10&":                  `"url":"https://open.spotify.com/episode/MINE"`,
		"episodes?nb=10&show=THEIRS-show&": `[]`,
		"time_per?timeSplit=month&":        `"count": 60000`,
	} {
		_, body := get(t, e.srv.URL+"/api/podcasts/"+p+podcastRange, true)
		if !strings.Contains(strings.ReplaceAll(body, " ", ""), strings.ReplaceAll(want, " ", "")) {
			t.Errorf("%s: %s", p, body)
		}
	}
	for _, p := range []string{"summary?kind=track&", "shows?", "shows?nb=0&", "shows?nb=101&", "episodes?nb=10&offset=-1&",
		"episodes?nb=10&show=" + strings.Repeat("x", 501) + "&", "time_per?timeSplit=minute&"} {
		if resp, body := get(t, e.srv.URL+"/api/podcasts/"+p+podcastRange, true); resp.StatusCode != 400 {
			t.Errorf("%.40s: %d %s", p, resp.StatusCode, body)
		}
	}
	if resp, _ := get(t, e.srv.URL+"/api/podcasts/summary", true); resp.StatusCode != 400 {
		t.Errorf("start missing: %d", resp.StatusCode)
	}
}
