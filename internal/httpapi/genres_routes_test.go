package httpapi

import (
	"context"
	"strings"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
)

func TestGenreRoutes(t *testing.T) {
	e := newMeServer(t, nil)
	ctx := context.Background()
	other := &db.User{ID: db.NewID(), SpotifyID: "s2", Username: "Other", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, e.api.Pool, other); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`UPDATE users SET public_token = 'share' WHERE username = 'Alex'`,
		`INSERT INTO artists (id, name, genres) VALUES ('mine', 'MINE-artist', '{MINE-genre}'), ('theirs', 'THEIRS-artist', '{THEIRS-genre}')`,
	} {
		if _, err := e.api.Pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	for user, artist := range map[string]string{e.user.ID: "mine", other.ID: "theirs"} {
		if _, err := e.api.Pool.Exec(ctx, `INSERT INTO plays (user_id, track_id, album_id, primary_artist_id, artist_ids, played_at, duration_ms, source)
			VALUES ($1, $2, 'al', $2, ARRAY[$2], '2026-01-05', 1000, 'live')`, user, artist); err != nil {
			t.Fatal(err)
		}
	}
	e.api.Stats = stats.New(e.api.Pool, "Europe/Paris")
	e.api.registerGenres()

	const span = "start=2000-01-01&end=2100-01-01"
	paths := []string{"top?nb=10&", "timeline?timeSplit=month&", "artists?genre=MINE-genre&", "artists?genre=THEIRS-genre&"}
	for _, p := range paths {
		url := e.srv.URL + "/api/genres/" + p + span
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
		"top?nb=10&":                  `"genre":"MINE-genre"`,
		"timeline?timeSplit=month&":   `"MINE-genre":1`,
		"artists?genre=MINE-genre&":   `"name":"MINE-artist"`,
		"artists?genre=THEIRS-genre&": `[]`,
	} {
		_, body := get(t, e.srv.URL+"/api/genres/"+p+span, true)
		if !strings.Contains(strings.ReplaceAll(body, " ", ""), want) {
			t.Errorf("%s: %s", p, body)
		}
	}
	for _, p := range []string{"top?", "top?nb=0&", "top?nb=101&", "top?nb=10&offset=-1&", "artists?",
		"artists?genre=" + strings.Repeat("x", 101) + "&", "timeline?timeSplit=minute&"} {
		if resp, body := get(t, e.srv.URL+"/api/genres/"+p+span, true); resp.StatusCode != 400 {
			t.Errorf("%.40s: %d %s", p, resp.StatusCode, body)
		}
	}
}
