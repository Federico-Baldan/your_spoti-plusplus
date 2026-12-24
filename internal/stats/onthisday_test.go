package stats_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
)

// days renders the answer as "year:plays:tracks:artists:new".
func days(r *stats.OnThisDay) string {
	var out []string
	for _, y := range r.Years {
		var tracks, artists, fresh []string
		for _, x := range y.Tracks {
			tracks = append(tracks, fmt.Sprintf("%s*%d", x.ID, x.Count))
		}
		for _, x := range y.Artists {
			artists = append(artists, fmt.Sprintf("%s*%d", x.ID, x.Count))
		}
		for _, x := range y.NewArtists {
			fresh = append(fresh, x.ID)
		}
		out = append(out, fmt.Sprintf("%d:%d:%s:%s:%s", y.Year, y.Plays, strings.Join(tracks, ","), strings.Join(artists, ","), strings.Join(fresh, ",")))
	}
	return strings.Join(out, " ")
}

func TestOnThisDay(t *testing.T) {
	s, pool, u := setup(t) // Europe/Paris
	other := newUser(t, pool, "u2")
	// 10 May 2023 in Paris; the last one is already the 11th there.
	play(t, pool, u, "t1", utc("2023-05-09T22:30:00Z"))
	play(t, pool, u, "t1", utc("2023-05-10T10:00:00Z"))
	play(t, pool, u, "t2", utc("2023-05-10T11:00:00Z"))
	play(t, pool, u, "t3", utc("2023-05-10T21:59:59Z"))
	play(t, pool, u, "t4", utc("2023-05-10T22:00:00Z"))
	// Nothing in 2024; 2025: ar1 is known, ar3 is heard for the first time.
	play(t, pool, u, "t4", utc("2025-05-10T10:00:00Z"))
	play(t, pool, u, "t1", utc("2025-05-10T11:00:00Z"))
	// This year is not "earlier".
	play(t, pool, u, "t1", utc("2026-05-10T10:00:00Z"))
	play(t, pool, other, "t3", utc("2025-05-10T10:00:00Z"))
	if _, err := pool.Exec(ctx, `UPDATE plays SET blacklisted = true WHERE user_id = $1 AND played_at = '2023-05-10T11:00:00Z'`, u.ID); err != nil {
		t.Fatal(err)
	}

	// Today is the 10th in Paris, still the 9th in UTC.
	r, err := s.OnThisDay(ctx, u, "", utc("2026-05-09T23:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Date != "05-10" || r.Timezone != "Europe/Paris" || r.Since == nil || *r.Since != "2023-05-10" || !r.HasFullYear {
		t.Errorf("%+v", r)
	}
	// ar3 was first heard on 11 May 2023 (not this day), so not new in 2025.
	want := "2025:2:t1*1,t4*1:ar1*1,ar3*1: 2023:3:t1*2,t3*1:ar1*2,ar2*1:ar1,ar2"
	if got := days(r); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	y := r.Years[1]
	if y.Date != "2023-05-10" || y.YearsAgo != 3 || y.DurationMs != 700000 || strings.Join(y.TrackIDs, ",") != "t1,t3" {
		t.Errorf("%+v", y)
	}
	if x := y.Tracks[0]; x.Name != "Song One" || len(x.Artists) != 1 || x.Artists[0].Name != "Alpha 100%" || x.Album.Name != "First Album" {
		t.Errorf("track %+v", x)
	}
	if x := y.Artists[0]; x.Name != "Alpha 100%" || y.NewArtists[1].Name != "Beta_x" {
		t.Errorf("artists %+v", y)
	}

	// Another day can be asked for.
	r, err = s.OnThisDay(ctx, u, "05-11", utc("2026-05-09T23:00:00Z"))
	if err != nil || days(r) != "2023:1:t4*1:ar3*1:ar3" {
		t.Errorf("%v %s", err, days(r))
	}
	for _, bad := range []string{"5-10", "13-01", "02-30", "2026-05-10", "x"} {
		if _, err := s.OnThisDay(ctx, u, bad, utc("2026-05-09T23:00:00Z")); err != stats.ErrBadDate {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestOnThisDayLeapDay(t *testing.T) {
	s, pool, u := setup(t)
	play(t, pool, u, "t1", utc("2023-02-28T10:00:00Z")) // no 29th: the 28th
	play(t, pool, u, "t2", utc("2024-02-28T10:00:00Z"))
	play(t, pool, u, "t3", utc("2024-02-29T10:00:00Z"))
	play(t, pool, u, "t4", utc("2025-03-01T10:00:00Z"))
	r, err := s.OnThisDay(ctx, u, "02-29", utc("2028-02-29T10:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, y := range r.Years {
		got = append(got, y.Date)
	}
	if strings.Join(got, " ") != "2024-02-29 2023-02-28" {
		t.Errorf("%v", got)
	}
}

func TestOnThisDayYoungHistory(t *testing.T) {
	s, pool, u := setup(t)
	now := utc("2026-05-10T12:00:00Z")
	r, err := s.OnThisDay(ctx, u, "", now)
	if err != nil || r.Since != nil || r.HasFullYear || r.Years == nil || len(r.Years) != 0 {
		t.Fatalf("no history: %v %+v", err, r)
	}
	play(t, pool, u, "t1", utc("2025-05-11T12:00:00Z"))
	r, err = s.OnThisDay(ctx, u, "", now)
	if err != nil || *r.Since != "2025-05-11" || r.HasFullYear || len(r.Years) != 0 {
		t.Fatalf("less than a year: %v %+v", err, r)
	}
}
