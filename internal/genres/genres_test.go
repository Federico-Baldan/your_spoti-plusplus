package genres_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/genres"
)

const (
	mbidA = "11111111-1111-4111-8111-111111111111"
	mbidB = "22222222-2222-4222-8222-222222222222"
)

// Spotify ids have 22 letters and digits.
func sid(prefix string) string { return prefix + strings.Repeat("0", 22-len(prefix)) }

type seen struct {
	path, agent string
	resources   []string
	at          time.Time
}

// fakeMB answers like MusicBrainz: relations is Spotify id -> MBID.
type fakeMB struct {
	mu        sync.Mutex
	requests  []seen
	relations map[string]string
	genres    map[string]string // MBID -> JSON genre list
	status    int               // != 0: every request fails with it
	broken    string            // this path always fails
	bad       string            // a batch with this Spotify id is answered with 400
}

func (f *fakeMB) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	q := r.URL.Query()
	f.requests = append(f.requests, seen{r.URL.Path, r.UserAgent(), q["resource"], time.Now()})
	if r.URL.Path == f.broken {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if f.bad != "" && slices.ContainsFunc(q["resource"], func(res string) bool { return strings.HasSuffix(res, "/"+f.bad) }) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	entry := func(res string) (string, bool) {
		mbid, ok := f.relations[strings.TrimPrefix(res, "https://open.spotify.com/artist/")]
		return fmt.Sprintf(`{"resource":%q,"relations":[{"target-type":"artist","artist":{"id":%q}}]}`, res, mbid), ok
	}
	switch {
	case r.URL.Path == "/url" && len(q["resource"]) == 1:
		if e, ok := entry(q.Get("resource")); ok {
			io.WriteString(w, e) //nolint:errcheck
			return
		}
		w.WriteHeader(http.StatusNotFound)
	case r.URL.Path == "/url":
		var found []string
		for _, res := range q["resource"] {
			if e, ok := entry(res); ok {
				found = append(found, e)
			}
		}
		fmt.Fprintf(w, `{"url-count":%d,"url-offset":0,"urls":[%s]}`, len(found), strings.Join(found, ","))
	case strings.HasPrefix(r.URL.Path, "/artist/"):
		list, ok := f.genres[strings.TrimPrefix(r.URL.Path, "/artist/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		fmt.Fprintf(w, `{"genres":%s}`, list)
	default:
		w.WriteHeader(http.StatusBadRequest)
	}
}

func (f *fakeMB) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

type setup struct {
	t    *testing.T
	pool *pgxpool.Pool
	mb   *fakeMB
	s    *genres.Service
	user string
	now  time.Time
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	pool := dbtest.New(t)
	u := &db.User{ID: db.NewID(), SpotifyID: "s", Username: "U", Settings: db.DefaultSettings()}
	if err := db.InsertUser(context.Background(), pool, u); err != nil {
		t.Fatal(err)
	}
	mb := &fakeMB{relations: map[string]string{}, genres: map[string]string{}}
	srv := httptest.NewServer(mb)
	t.Cleanup(srv.Close)
	e := &setup{t: t, pool: pool, mb: mb, user: u.ID, now: time.Now()}
	e.s = genres.New(pool, slog.New(slog.DiscardHandler), "9.9.9")
	e.s.SetBaseURL(srv.URL, 0)
	e.s.Now = func() time.Time { return e.now }
	return e
}

func (e *setup) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatal(err)
	}
}

// play stores n plays of the artist.
func (e *setup) play(artist string, n int, blacklisted bool) {
	e.t.Helper()
	for range n {
		e.now = e.now.Add(time.Second)
		e.exec(`INSERT INTO plays (user_id, track_id, album_id, primary_artist_id, artist_ids, played_at, duration_ms, blacklisted, source)
			VALUES ($1, $2, 'al', $2, ARRAY[$2], $3, 1000, $4, 'live')`, e.user, artist, e.now, blacklisted)
	}
}

// drain runs steps until there is nothing to do and returns the requests made.
func (e *setup) drain() int {
	e.t.Helper()
	before := e.mb.count()
	for range 100 {
		did, err := e.s.Step(context.Background())
		if err != nil {
			e.t.Fatal(err)
		}
		if !did {
			return e.mb.count() - before
		}
	}
	e.t.Fatal("the worker never runs out of work")
	return 0
}

func (e *setup) text(sql string, args ...any) string {
	e.t.Helper()
	var s string
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *setup) lookups() string {
	return e.text(`SELECT coalesce(string_agg(left(artist_id, 1) || ':' || status, ' ' ORDER BY artist_id), '') FROM artist_genre_lookups`)
}

func (e *setup) stored() string {
	return e.text(`SELECT coalesce(string_agg(left(artist_id, 1) || ':' || genre || '=' || weight, ' ' ORDER BY artist_id, weight DESC, genre), '') FROM artist_genres`)
}

func TestLooksUpGenresOnce(t *testing.T) {
	e := newSetup(t)
	found, unknown, noGenres, spotified := sid("a"), sid("b"), sid("c"), sid("d")
	hidden := sid("e")
	e.exec(`INSERT INTO artists (id, name, genres) VALUES ($1, 'Has', '{pop}')`, spotified)
	e.play(found, 3, false)
	e.play(unknown, 2, false)
	e.play(noGenres, 1, false)
	e.play(spotified, 9, false)
	e.play(hidden, 5, true)
	e.mb.relations[found] = mbidA
	e.mb.relations[noGenres] = mbidB
	e.mb.genres[mbidA] = `[{"name":"art rock","count":4},{"name":"rock","count":9},{"name":"downvoted","count":0},{"name":"odd","count":-2}]`
	e.mb.genres[mbidB] = `[]`

	// one batch for the addresses, then one request per found artist
	if n := e.drain(); n != 3 {
		t.Errorf("requests = %d, want 3", n)
	}
	first := e.mb.requests[0]
	want := []string{"https://open.spotify.com/artist/" + found, "https://open.spotify.com/artist/" + unknown,
		"https://open.spotify.com/artist/" + noGenres}
	if first.path != "/url" || !slices.Equal(first.resources, want) {
		t.Errorf("batch: most played first, only artists without genres: %s %v", first.path, first.resources)
	}
	if first.agent != "your_spoti-plusplus/9.9.9 ( https://github.com/Federico-Baldan/your_spoti-plusplus )" {
		t.Errorf("user agent: %q", first.agent)
	}
	if got := e.lookups(); got != "a:done b:miss c:miss" {
		t.Errorf("lookups: %q", got)
	}
	if got := e.stored(); got != "a:rock=9 a:art rock=4" {
		t.Errorf("genres: %q", got)
	}
}

func TestMissesAreRecheckedAfter30Days(t *testing.T) {
	e := newSetup(t)
	a, b := sid("a"), sid("b")
	e.play(a, 2, false)
	e.play(b, 1, false)
	e.mb.relations[a] = mbidA
	e.mb.genres[mbidA] = `[{"name":"rock","count":1}]`
	e.drain()

	e.now = e.now.Add(29 * 24 * time.Hour)
	if n := e.drain(); n != 0 {
		t.Errorf("before 30 days: %d requests", n)
	}
	e.now = e.now.Add(2 * 24 * time.Hour)
	e.mb.relations[b] = mbidB
	e.mb.genres[mbidB] = `[{"name":"jazz","count":2}]`
	if n := e.drain(); n != 2 {
		t.Errorf("after 30 days: %d requests", n)
	}
	// only the miss was asked again; a batch of one answers with one object
	if last := e.mb.requests[len(e.mb.requests)-2]; len(last.resources) != 1 || !strings.HasSuffix(last.resources[0], b) {
		t.Errorf("recheck: %v", last.resources)
	}
	if got := e.lookups(); got != "a:done b:done" {
		t.Errorf("lookups: %q", got)
	}
}

func TestBatchOfOneUnknownAndForeignIDs(t *testing.T) {
	e := newSetup(t)
	e.play(sid("a"), 1, false) // 404
	e.play("local file", 1, false)
	if n := e.drain(); n != 1 {
		t.Errorf("requests = %d, want 1", n)
	}
	if got := e.lookups(); got != "a:miss l:miss" {
		t.Errorf("lookups: %q", got)
	}
}

func TestBacksOffWhenRefused(t *testing.T) {
	for _, status := range []int{http.StatusServiceUnavailable, http.StatusTooManyRequests, http.StatusBadGateway} {
		e := newSetup(t)
		e.play(sid("a"), 1, false)
		e.mb.status = status
		if _, err := e.s.Step(context.Background()); err == nil {
			t.Fatalf("%d: no error", status)
		}
		if got := e.lookups(); got != "" {
			t.Errorf("%d: nothing is recorded: %q", status, got)
		}
		step := func() int {
			before := e.mb.count()
			_, _ = e.s.Step(context.Background())
			return e.mb.count() - before
		}
		if n := step(); n != 0 {
			t.Errorf("%d: asked again at once", status)
		}
		e.now = e.now.Add(61 * time.Second)
		if n := step(); n != 1 {
			t.Errorf("%d: not asked after one minute", status)
		}
		// the second failure waits longer
		e.now = e.now.Add(61 * time.Second)
		if n := step(); n != 0 {
			t.Errorf("%d: the wait did not grow", status)
		}
		e.now = e.now.Add(2 * time.Hour) // never longer than an hour
		e.mb.status = 0
		if n := step(); n != 1 {
			t.Errorf("%d: still paused after two hours", status)
		}
	}
}

// One artist MusicBrainz fails on must not hold up the others.
func TestAFailingArtistDoesNotBlockTheQueue(t *testing.T) {
	e := newSetup(t)
	a, b := sid("a"), sid("b")
	e.play(a, 2, false)
	e.play(b, 1, false)
	e.mb.relations[a], e.mb.relations[b] = mbidA, mbidB
	e.mb.genres[mbidB] = `[{"name":"jazz","count":1}]`
	e.mb.broken = "/artist/" + mbidA
	for range 4 {
		_, _ = e.s.Step(context.Background())
		e.now = e.now.Add(2 * time.Hour)
	}
	if got := e.stored(); got != "b:jazz=1" {
		t.Errorf("genres: %q, lookups %q", got, e.lookups())
	}
}

func TestKeepsTheRateLimit(t *testing.T) {
	e := newSetup(t)
	a := sid("a")
	e.play(a, 1, false)
	e.mb.relations[a] = mbidA
	e.mb.genres[mbidA] = `[]`
	srv := httptest.NewServer(e.mb)
	t.Cleanup(srv.Close)
	e.s.SetBaseURL(srv.URL, 150*time.Millisecond)
	e.drain()
	if len(e.mb.requests) != 2 {
		t.Fatalf("requests: %d", len(e.mb.requests))
	}
	if d := e.mb.requests[1].at.Sub(e.mb.requests[0].at); d < 140*time.Millisecond {
		t.Errorf("requests only %v apart", d)
	}
}

func TestDefaultsRespectMusicBrainz(t *testing.T) {
	if genres.MinGap <= time.Second {
		t.Errorf("MusicBrainz allows one request per second, gap is %v", genres.MinGap)
	}
}
