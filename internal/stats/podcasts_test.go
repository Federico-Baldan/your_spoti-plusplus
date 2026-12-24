package stats_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
)

// imported stores one row of a Spotify data export.
func imported(t *testing.T, pool *pgxpool.Pool, u *db.User, format, typ, uri, name, show string, ts time.Time, played time.Duration) {
	t.Helper()
	if _, err := pool.Exec(ctx, `INSERT INTO streaming_history (user_id, format, ts, ms_played, item_type, uri, episode_name, show_name, raw)
		VALUES ($1, $2, $3, $4, $5, nullif($6, ''), nullif($7, ''), nullif($8, ''), '{}')`,
		u.ID, format, ts, played.Milliseconds(), typ, uri, name, show); err != nil {
		t.Fatal(err)
	}
}

// listening is a playback the skip tracker saw: first at firstSeen at the
// position from, until the position to, observed for seen.
type listening struct {
	typ, id, name, show string
	firstSeen           time.Time
	from, to, seen      time.Duration
	paused              time.Duration
}

func live(t *testing.T, pool *pgxpool.Pool, u *db.User, l listening) {
	t.Helper()
	if l.typ == "" {
		l.typ = "episode"
	}
	state := fmt.Sprintf(`{"progress_ms": %d, "item": {"name": %q, "show": {"name": %q}}}`, l.from.Milliseconds(), l.name, l.show)
	if _, err := pool.Exec(ctx, `INSERT INTO playback_events (user_id, track_id, item_type, started_at, ended_at, progress_ms,
		duration_ms, skipped, end_reason, paused_ms, state_start) VALUES ($1, $2, $3, $4, $5, $6, 7200000, false, 'stopped', $7, $8::jsonb)`,
		u.ID, l.id, l.typ, l.firstSeen.Add(-l.from), l.firstSeen.Add(l.seen), l.to.Milliseconds(), l.paused.Milliseconds(), state); err != nil {
		t.Fatal(err)
	}
}

var allTime = [2]time.Time{utc("2000-01-01T00:00:00Z"), utc("2100-01-01T00:00:00Z")}

func summary(t *testing.T, s *stats.Service, u *db.User, kind string) *stats.SpokenSummary {
	t.Helper()
	r, err := s.SpokenSummary(ctx, u, allTime[0], allTime[1], kind)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// The tracker's positions are not listened time: a resumed episode starts in
// the middle, pauses and seeks move the position without listening.
func TestSpokenLiveListenedTime(t *testing.T) {
	const m = time.Minute
	at := utc("2026-05-01T10:00:00Z")
	for _, c := range []struct {
		name string
		l    listening
		want time.Duration
	}{
		{"from the start", listening{from: 0, to: 30 * m, seen: 30 * m}, 30 * m},
		{"resumed at 40:00", listening{from: 40 * m, to: 45 * m, seen: 5 * m}, 5 * m},
		{"paused", listening{from: 0, to: 6 * m, seen: 20 * m, paused: 15 * m}, 5 * m},
		{"seeked forward", listening{from: 0, to: 50 * m, seen: 10 * m}, 10 * m},
		{"seeked back", listening{from: 40 * m, to: 40 * m, seen: 10 * m}, 0},
		{"opened again paused (no time)", listening{from: 20 * m, to: 20 * m, seen: 0}, 0},
		{"more paused than seen", listening{from: 0, to: m, seen: m, paused: 2 * m}, 0},
	} {
		s, pool, u := setup(t)
		c.l.id, c.l.name, c.l.show, c.l.firstSeen = "e1", "Episode", "Show", at
		live(t, pool, u, c.l)
		r := summary(t, s, u, "")
		if got := time.Duration(r.Ms) * time.Millisecond; got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
		if wantN := min(1, int(c.want)); r.Episodes != wantN || r.Shows != wantN {
			t.Errorf("%s: episodes %d shows %d", c.name, r.Episodes, r.Shows)
		}
	}
}

// Imported rows count up to the newest entry of the extended export, live
// measurements only for what started after it.
func TestSpokenImportAndLiveDoNotOverlap(t *testing.T) {
	s, pool, u := setup(t)
	const m = time.Minute
	cut := utc("2026-05-10T12:00:00Z")
	imported(t, pool, u, "full-privacy", "episode", "spotify:episode:e1", "One", "Show", cut.Add(-24*time.Hour), 10*m)
	// The newest entry of the export is a song: it still marks the cutoff.
	imported(t, pool, u, "full-privacy", "track", "spotify:track:t1", "", "", cut, 3*m)
	// Account data exports have no times precise enough and no podcasts.
	imported(t, pool, u, "privacy", "track", "", "", "", cut.Add(48*time.Hour), 3*m)
	// Measured before the cutoff (in the export already), also when the end
	// was only noticed after it.
	live(t, pool, u, listening{id: "e1", name: "One", show: "Show", firstSeen: cut.Add(-24*time.Hour - 10*m), to: 10 * m, seen: 10 * m})
	live(t, pool, u, listening{id: "e2", name: "Last", show: "Show", firstSeen: cut.Add(-5 * m), to: 5 * m, seen: 5*m + 8*time.Second})
	// Resumed after the cutoff: started_at is before it, the listening is not.
	live(t, pool, u, listening{id: "e3", name: "Three", show: "Show", firstSeen: cut.Add(time.Hour), from: 90 * m, to: 97 * m, seen: 7 * m})
	r := summary(t, s, u, "")
	if r.Ms != (17*m).Milliseconds() || r.Episodes != 2 {
		t.Fatalf("%+v", r)
	}
	if r.ImportedUntil == nil || !r.ImportedUntil.Equal(cut) {
		t.Errorf("imported until %v", r.ImportedUntil)
	}
}

func TestSpokenListsKindsAndIsolation(t *testing.T) {
	s, pool, u := setup(t)
	const m = time.Minute
	other := newUser(t, pool, "u2")
	day := utc("2026-03-01T10:00:00Z")
	imported(t, pool, u, "full-privacy", "episode", "spotify:episode:e1", "One", "Show A", day, 10*m)
	imported(t, pool, u, "full-privacy", "episode", "spotify:episode:e1", "One", "Show A", day.Add(time.Hour), 5*m)
	imported(t, pool, u, "full-privacy", "episode", "spotify:episode:e2", "Two", "Show A", day.Add(2*time.Hour), 1*m)
	imported(t, pool, u, "full-privacy", "episode", "spotify:episode:e3", "Nameless", "", day.Add(3*time.Hour), 2*m)
	imported(t, pool, u, "full-privacy", "audiobook", "spotify:chapter:c1", "Chapter 1", "A Book", day.Add(4*time.Hour), 30*m)
	imported(t, pool, u, "full-privacy", "video", "spotify:episode:v", "Video", "Videos", day.Add(5*time.Hour), 30*m)
	imported(t, pool, u, "full-privacy", "episode", "spotify:episode:e4", "Zero", "Show Z", day.Add(6*time.Hour), 0)
	imported(t, pool, other, "full-privacy", "episode", "spotify:episode:x", "Theirs", "Their Show", day, 100*m)
	live(t, pool, other, listening{id: "y", name: "Theirs live", show: "Their Show", firstSeen: day.AddDate(0, 1, 0), to: m, seen: m})
	// Songs measured by the tracker are not spoken audio.
	live(t, pool, u, listening{typ: "track", id: "t1", firstSeen: day.AddDate(0, 1, 0), to: m, seen: m})
	play(t, pool, u, "t3", day)
	play(t, pool, other, "t1", day)

	r := summary(t, s, u, "")
	if r.Ms != (48*m).Milliseconds() || r.Episodes != 4 || r.Shows != 3 || r.MusicMs != 300000 || !r.Ever {
		t.Fatalf("all: %+v", r)
	}
	if r := summary(t, s, u, "audiobook"); r.Ms != (30*m).Milliseconds() || r.Episodes != 1 || r.Shows != 1 {
		t.Fatalf("audiobooks: %+v", r)
	}

	shows, err := s.SpokenShows(ctx, u, allTime[0], allTime[1], "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(shows)
	want := `[{"name":"A Book","kind":"audiobook","episodes":1,"ms":1800000,"lastPlayedAt":"2026-03-01T14:00:00Z"},` +
		`{"name":"Show A","kind":"episode","episodes":2,"ms":960000,"lastPlayedAt":"2026-03-01T12:00:00Z"},` +
		`{"name":"","kind":"episode","episodes":1,"ms":120000,"lastPlayedAt":"2026-03-01T13:00:00Z"}]`
	if string(got) != want {
		t.Errorf("shows %s", got)
	}
	if page, _ := s.SpokenShows(ctx, u, allTime[0], allTime[1], "", 1, 1); len(page) != 1 || page[0].Name != "Show A" {
		t.Errorf("page %+v", page)
	}

	eps, err := s.SpokenEpisodes(ctx, u, allTime[0], allTime[1], "", nil, 10, 0)
	if err != nil || len(eps) != 4 {
		t.Fatalf("%v %+v", err, eps)
	}
	if e := eps[0]; e.Name != "Chapter 1" || e.URL != "https://open.spotify.com/chapter/c1" || e.Show != "A Book" {
		t.Errorf("first %+v", e)
	}
	if e := eps[1]; e.Name != "One" || e.Ms != (15*m).Milliseconds() || e.URL != "https://open.spotify.com/episode/e1" {
		t.Errorf("second %+v", e)
	}
	// One show; "" is the one without a name.
	for show, n := range map[string]int{"Show A": 2, "": 1, "Their Show": 0} {
		eps, err := s.SpokenEpisodes(ctx, u, allTime[0], allTime[1], "", &show, 10, 0)
		if err != nil || len(eps) != n {
			t.Errorf("show %q: %v %+v", show, err, eps)
		}
	}
	// The range is [start, end) of the end of listening.
	if r, _ := s.SpokenSummary(ctx, u, day, day.Add(time.Hour), ""); r.Ms != (10*m).Milliseconds() || !r.Ever {
		t.Errorf("range %+v", r)
	}
}

func TestSpokenTimeline(t *testing.T) {
	s, pool, u := setup(t) // Europe/Paris
	const m = time.Minute
	imported(t, pool, u, "full-privacy", "episode", "spotify:episode:e1", "One", "Show", utc("2026-03-01T23:30:00Z"), 10*m)
	play(t, pool, u, "t3", utc("2026-03-05T10:00:00Z"))
	raw := decode(t)(s.SpokenTimeline(ctx, u, allTime[0], allTime[1], stats.SplitDay, ""))
	got, _ := json.Marshal(raw)
	want := `[{"_id":{"day":2,"month":3,"year":2026},"count":600000,"music":0},{"_id":{"day":5,"month":3,"year":2026},"count":0,"music":300000}]`
	if string(got) != want {
		t.Errorf("%s", got)
	}
	all := decode(t)(s.SpokenTimeline(ctx, u, allTime[0], allTime[1], stats.SplitAll, ""))
	got, _ = json.Marshal(all)
	if string(got) != `[{"_id":null,"count":600000,"music":300000}]` {
		t.Errorf("all: %s", got)
	}
}

func TestSpokenWithoutSpokenAudio(t *testing.T) {
	s, pool, u := setup(t)
	play(t, pool, u, "t1", utc("2026-03-05T10:00:00Z"))
	r := summary(t, s, u, "")
	if r.Ever || r.Ms != 0 || r.MusicMs != 200000 || r.ImportedUntil != nil {
		t.Errorf("%+v", r)
	}
	shows, err := s.SpokenShows(ctx, u, allTime[0], allTime[1], "", 10, 0)
	eps, err2 := s.SpokenEpisodes(ctx, u, allTime[0], allTime[1], "", nil, 10, 0)
	if err != nil || err2 != nil || shows == nil || eps == nil || len(shows)+len(eps) != 0 {
		t.Errorf("%v %v %v %v", shows, eps, err, err2)
	}
}
