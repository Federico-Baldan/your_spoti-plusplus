package stats_test

import (
	"encoding/json"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// genreSeed: ar1 has Spotify genres (and MusicBrainz ones that must lose),
// ar2 only MusicBrainz ones (four, three count), ar3 none.
func genreSeed(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	for _, sql := range []string{
		`UPDATE artists SET genres = '{rock,pop}' WHERE id = 'ar1'`,
		`INSERT INTO artist_genres (artist_id, genre, weight) VALUES ('ar1', 'ignored', 99),
			('ar2', 'jazz', 9), ('ar2', 'rock', 5), ('ar2', 'soul', 5), ('ar2', 'fourth', 1)`,
	} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTopGenres(t *testing.T) {
	s, pool, u := setup(t)
	genreSeed(t, pool)
	play(t, pool, u, "t1", utc("2026-01-10T10:00:00Z")) // ar1, 200 s
	play(t, pool, u, "t2", utc("2026-01-11T10:00:00Z")) // ar1, 100 s
	play(t, pool, u, "t3", utc("2026-02-10T10:00:00Z")) // ar2, 300 s
	play(t, pool, u, "t4", utc("2026-02-11T10:00:00Z")) // ar3, 60 s: no genre
	play(t, pool, u, "t3", utc("2026-02-12T10:00:00Z"))
	if _, err := pool.Exec(ctx, `UPDATE plays SET blacklisted = true WHERE played_at = '2026-02-12T10:00:00Z'`); err != nil {
		t.Fatal(err)
	}
	other := newUser(t, pool, "other")
	play(t, pool, other, "t3", utc("2026-01-10T10:00:00Z"))

	s.MusicBrainz = true
	r, err := s.TopGenres(ctx, u, allTime[0], allTime[1], 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	// each play counts once in every genre of its primary artist
	var got []any
	for _, g := range r.Genres {
		got = append(got, []any{g.Genre, g.Count, g.DurationMs, len(g.Artists), g.Artists[0].Name})
	}
	want := `[["rock",3,600000,2,"Alpha 100%"],["pop",2,300000,1,"Alpha 100%"],["jazz",1,300000,1,"Beta_x"],["soul",1,300000,1,"Beta_x"]]`
	if jsonOf(t, got) != want {
		t.Errorf("genres: %s", jsonOf(t, got))
	}
	if r.Total.Count != 4 || r.Total.DurationMs != 660000 || r.Covered.Count != 3 || r.Covered.DurationMs != 600000 ||
		r.GenreCount != 4 || !r.MusicBrainz || r.Pending != 2 {
		t.Errorf("totals: %s", jsonOf(t, r))
	}

	// paging, sorted by listening time when that is the metric
	u.Settings.MetricUsed = "duration"
	page, err := s.TopGenres(ctx, u, allTime[0], allTime[1], 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Genres) != 2 || page.Genres[0].Genre != "jazz" || page.Genres[1].Genre != "pop" || page.GenreCount != 4 {
		t.Errorf("by duration, second page: %s", jsonOf(t, page.Genres))
	}

	// without the option only Spotify's genres count
	s.MusicBrainz = false
	r, err = s.TopGenres(ctx, u, allTime[0], allTime[1], 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if r.GenreCount != 2 || r.Covered.Count != 2 || r.MusicBrainz || r.Pending != 0 {
		t.Errorf("off: %s", jsonOf(t, r))
	}
	empty, err := s.TopGenres(ctx, newUser(t, pool, "new"), allTime[0], allTime[1], 10, 0)
	if err != nil || jsonOf(t, empty.Genres) != `[]` || empty.Total.Count != 0 {
		t.Errorf("no plays: %v %s", err, jsonOf(t, empty))
	}
}

func TestGenreTimelineAndArtists(t *testing.T) {
	s, pool, u := setup(t)
	genreSeed(t, pool)
	s.MusicBrainz = true
	// 23:30 UTC on 31 January is February in Paris
	play(t, pool, u, "t1", utc("2026-01-31T23:30:00Z"))
	play(t, pool, u, "t4", utc("2026-02-02T10:00:00Z"))
	play(t, pool, u, "t3", utc("2026-03-02T10:00:00Z"))

	rows := decode(t)(s.GenreTimeline(ctx, u, allTime[0], allTime[1], "month"))
	want := `[{"_id":{"month":2,"year":2026},"genres":{"pop":1,"rock":1},"total":2},` +
		`{"_id":{"month":3,"year":2026},"genres":{"jazz":1,"rock":1,"soul":1},"total":1}]`
	if jsonOf(t, rows) != want {
		t.Errorf("timeline: %s", jsonOf(t, rows))
	}

	artists, err := s.GenreArtists(ctx, u, "rock", allTime[0], allTime[1], 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(artists) != 2 || artists[0].ID != "ar1" || artists[1].ID != "ar2" || artists[0].Count != 1 {
		t.Errorf("artists: %s", jsonOf(t, artists))
	}
	none, err := s.GenreArtists(ctx, u, "unheard", allTime[0], allTime[1], 10)
	if err != nil || jsonOf(t, none) != `[]` {
		t.Errorf("unknown genre: %v %s", err, jsonOf(t, none))
	}
}
