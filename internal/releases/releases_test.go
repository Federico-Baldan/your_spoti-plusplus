package releases_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/releases"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

var ctx = context.Background()

type album struct {
	id, name, date, precision string
	artists                   []string
}

// fakeSpotify serves /me/following (2 per page) and /artists/{id}/albums.
type fakeSpotify struct {
	mu      sync.Mutex
	follows map[string][]string // access token → artist ids
	albums  map[string][]album  // "artist/group" → newest first
	calls   []string
	status  map[string]int // path → forced status
	quota   bool
	// stuck makes /me/following return the same cursor again.
	stuck bool
	// retryAfter: path → answer 429 with this Retry-After
	retryAfter map[string]string
}

func (f *fakeSpotify) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path == "/api/token" { // every refresh is rejected
		w.Header().Set("Content-Type", "application/json") // as Spotify does
		w.WriteHeader(400)
		fmt.Fprint(w, `{"error":"invalid_grant"}`)
		return
	}
	q := r.URL.Query()
	call := r.URL.Path
	if g := q.Get("include_groups"); g != "" {
		call += "?" + g + "@" + q.Get("offset")
	}
	f.calls = append(f.calls, call)
	w.Header().Set("Content-Type", "application/json")
	fail := func(status int, reason string) {
		w.WriteHeader(status)
		fmt.Fprintf(w, `{"error":{"status":%d,"message":"no","reason":%q}}`, status, reason)
	}
	if f.quota {
		w.Header().Set("Retry-After", "3600")
		fail(429, "QUOTA_EXCEEDED")
		return
	}
	if after := f.retryAfter[r.URL.Path]; after != "" {
		w.Header().Set("Retry-After", after)
		fail(429, "")
		return
	}
	if s := f.status[r.URL.Path]; s != 0 {
		fail(s, "")
		return
	}
	if q.Has("market") {
		fail(400, "market must not be sent")
		return
	}
	if r.URL.Path == "/v1/me/following" {
		all := f.follows[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		from := 0
		if a := q.Get("after"); a != "" {
			from = slices.Index(all, a) + 1
		}
		to := min(from+2, len(all))
		var items []map[string]any
		for _, id := range all[from:to] {
			items = append(items, map[string]any{"id": id, "name": "Name " + id})
		}
		cursors := map[string]any{}
		var next any
		if to < len(all) {
			cursors["after"], next = all[to-1], "more"
			if f.stuck {
				cursors["after"] = q.Get("after")
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"artists": map[string]any{
			"items": items, "cursors": cursors, "next": next, "total": len(all)}})
		return
	}
	id, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/v1/artists/"), "/albums")
	if !ok {
		fail(404, "")
		return
	}
	all := f.albums[id+"/"+q.Get("include_groups")]
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit < 1 || limit > 10 {
		fail(400, "")
		return
	}
	var items []map[string]any
	for _, a := range all[min(offset, len(all)):min(offset+limit, len(all))] {
		var artists []map[string]any
		for _, x := range a.artists {
			artists = append(artists, map[string]any{"id": x, "name": "Name " + x})
		}
		items = append(items, map[string]any{"id": a.id, "name": a.name, "album_type": q.Get("include_groups"),
			"release_date": a.date, "release_date_precision": a.precision, "artists": artists,
			"images": []map[string]any{{"url": "https://i.scdn.co/" + a.id, "width": 300, "height": 300}}})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "total": len(all), "offset": offset, "limit": limit})
}

func (f *fakeSpotify) take() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.calls
	f.calls = nil
	return out
}

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	sp   *spotify.Client
	s    *releases.Service
	f    *fakeSpotify
	now  time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.New(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	f := &fakeSpotify{follows: map[string][]string{}, albums: map[string][]album{}, status: map[string]int{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	sp := spotify.New("id", "secret", &auth.TokenStore{Pool: pool, Log: log}, nil)
	sp.SetBaseURLs(srv.URL+"/v1", srv.URL)
	e := &env{t: t, pool: pool, sp: sp, f: f, now: time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)}
	e.s = releases.New(pool, sp, log, "Europe/Paris")
	e.s.Pace = 0 // no waiting between artists (see pace_test.go)
	e.s.Now = func() time.Time { return e.now }
	return e
}

// user adds a user whose access token is its name.
func (e *env) user(name, scopes string) *db.User {
	e.t.Helper()
	exp := time.Now().Add(1000 * time.Hour)
	u := &db.User{ID: db.NewID(), SpotifyID: name, Username: name, Settings: db.DefaultSettings(),
		AccessToken: name, RefreshToken: name, TokenExpiresAt: &exp, Scopes: scopes}
	if err := db.InsertUser(ctx, e.pool, u); err != nil {
		e.t.Fatal(err)
	}
	return u
}

var allScopes = strings.Join(spotify.Scopes, " ")

// drain runs the worker until nothing is due.
func (e *env) drain() {
	e.t.Helper()
	for i := 0; i < 100; i++ {
		did, err := e.s.Step(ctx)
		if err != nil {
			e.t.Log(err)
		}
		if !did {
			return
		}
	}
	e.t.Fatal("worker never gets idle")
}

func (e *env) list(u *db.User, kind string) *releases.Page {
	e.t.Helper()
	p, err := e.s.List(ctx, u, kind, 100, 0, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	return p
}

// ids renders a page as "id" or "id*" (new).
func ids(p *releases.Page) string {
	var out []string
	for _, r := range p.Releases {
		if r.New {
			out = append(out, r.ID+"*")
		} else {
			out = append(out, r.ID)
		}
	}
	return strings.Join(out, " ")
}

func TestScopeRequestedAtLogin(t *testing.T) {
	if !slices.Contains(spotify.Scopes, releases.Scope) {
		t.Fatal("scope not requested at login")
	}
}

func TestSyncCheckAndList(t *testing.T) {
	e := newEnv(t)
	u := e.user("u1", allScopes)
	e.f.follows["u1"] = []string{"a1", "a2", "a3"}
	e.f.albums["a1/album"] = []album{{"al-new", "Fresh", "2026-06-08", "day", []string{"a1", "a2"}}, {"al-old", "Old", "2019-01-01", "day", []string{"a1"}}}
	// The collaboration is also listed for a2: one release, not two.
	e.f.albums["a2/album"] = []album{{"al-new", "Fresh", "2026-06-08", "day", []string{"a1", "a2"}}}
	e.f.albums["a2/single"] = []album{{"si-month", "Month", "2026-03", "month", []string{"a2"}}, {"si-bad", "Bad", "soon", "day", []string{"a2"}}}
	// Same name, other release: never merged.
	e.f.albums["a3/single"] = []album{{"si-year", "Month", "2026", "year", []string{"a3"}}}
	e.drain()

	p := e.list(u, "")
	if got := ids(p); got != "al-new si-month si-year" {
		t.Fatalf("list: %s", got)
	}
	if p.Followed != 3 || p.Checked != 3 || p.SyncedAt == nil || p.MissingScope || p.Capped {
		t.Errorf("%+v", p)
	}
	r := p.Releases[0]
	if r.Name != "Fresh" || r.Type != "album" || len(r.Artists) != 2 || r.Artists[1].Name != "Name a2" ||
		r.Date != "2026-06-08" || r.Precision != "day" || r.URL != "https://open.spotify.com/album/al-new" ||
		!strings.Contains(string(r.Images), "i.scdn.co/al-new") {
		t.Errorf("%+v", r)
	}
	if p.Releases[1].Precision != "month" || p.Releases[1].Date != "2026-03" {
		t.Errorf("%+v", p.Releases[1])
	}
	if got := ids(e.list(u, "single")); got != "si-month si-year" {
		t.Errorf("singles: %s", got)
	}
	if got := ids(e.list(u, "album")); got != "al-new" {
		t.Errorf("albums: %s", got)
	}
	page, err := e.s.List(ctx, u, "", 1, 1, nil)
	if err != nil || ids(page) != "si-month" || !page.More {
		t.Errorf("offset: %v %s %v", err, ids(page), page.More)
	}

	// Nothing is due again for a day.
	e.f.take()
	e.drain()
	if calls := e.f.take(); len(calls) != 0 {
		t.Errorf("polled again: %v", calls)
	}
}

func TestIsolation(t *testing.T) {
	e := newEnv(t)
	u1, u2 := e.user("u1", allScopes), e.user("u2", allScopes)
	e.f.follows["u1"], e.f.follows["u2"] = []string{"a1"}, []string{"a2"}
	e.f.albums["a1/album"] = []album{{"mine", "Mine", "2026-06-01", "day", []string{"a1"}}}
	e.f.albums["a2/album"] = []album{{"theirs", "Theirs", "2026-06-02", "day", []string{"a2"}}}
	e.drain()
	for u, want := range map[*db.User]string{u1: "mine", u2: "theirs"} {
		if p := e.list(u, ""); ids(p) != want || p.Followed != 1 {
			t.Errorf("%s: %s %+v", u.Username, ids(p), p)
		}
	}
	// Deleting a user removes its follows and state.
	if _, err := e.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, u2.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM followed_artists WHERE user_id = $1)
		+ (SELECT count(*) FROM release_state WHERE user_id = $1)`, u2.ID).Scan(&n); err != nil || n != 0 {
		t.Errorf("rows left: %v %d", err, n)
	}
}

func TestOldAccountIsLeftAlone(t *testing.T) {
	e := newEnv(t)
	u := e.user("old", strings.ReplaceAll(allScopes, releases.Scope, ""))
	e.drain()
	if calls := e.f.take(); len(calls) != 0 {
		t.Fatalf("calls without the permission: %v", calls)
	}
	if p := e.list(u, ""); !p.MissingScope || len(p.Releases) != 0 {
		t.Errorf("%+v", p)
	}
}

func TestSeenAndNew(t *testing.T) {
	e := newEnv(t) // 10 June 2026
	u := e.user("u1", allScopes)
	e.f.follows["u1"] = []string{"a1"}
	e.f.albums["a1/album"] = []album{{"first", "First", "2026-06-01", "day", []string{"a1"}}}
	e.drain()
	// No visit yet: nothing to compare with.
	if got := ids(e.list(u, "")); got != "first" {
		t.Fatalf("first visit: %s", got)
	}
	if err := e.s.MarkSeen(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	e.f.mu.Lock()
	e.f.albums["a1/album"] = []album{
		{"fresh", "Fresh", "2026-06-11", "day", []string{"a1"}},
		{"reissue", "Back catalogue", "2026-02-01", "day", []string{"a1"}},
		{"first", "First", "2026-06-01", "day", []string{"a1"}},
	}
	e.f.mu.Unlock()
	e.now = e.now.Add(25 * time.Hour)
	e.drain()
	if got := ids(e.list(u, "")); got != "fresh* first reissue" {
		t.Errorf("after the next check: %s", got)
	}
	before := e.list(u, "").SeenAt
	if before == nil {
		t.Fatal("no last visit reported")
	}
	if err := e.s.MarkSeen(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if got := ids(e.list(u, "")); got != "fresh first reissue" {
		t.Errorf("seen: %s", got)
	}
	// The open page asks on with the visit before this one.
	during, err := e.s.List(ctx, u, "", 100, 0, before)
	if err != nil || ids(during) != "fresh* first reissue" {
		t.Errorf("same visit: %v %s", err, ids(during))
	}
}

func TestGrowthPagesFurther(t *testing.T) {
	e := newEnv(t)
	e.user("u1", allScopes)
	e.f.follows["u1"] = []string{"a1"}
	var list []album
	for i := range 25 {
		list = append(list, album{fmt.Sprintf("s%02d", i), "S", "2026-05-01", "day", []string{"a1"}})
	}
	e.f.albums["a1/single"] = list
	e.drain()
	want := []string{"/v1/me/following", "/v1/artists/a1/albums?album@0", "/v1/artists/a1/albums?single@0"}
	if calls := e.f.take(); !slices.Equal(calls, want) {
		t.Fatalf("first check reads one page: %v", calls)
	}
	// Not ordered as hoped: the added one shows up on the second page.
	e.f.mu.Lock()
	e.f.albums["a1/single"] = slices.Insert(list, 12, album{"late", "Late", "2026-06-09", "day", []string{"a1"}})
	e.f.mu.Unlock()
	e.now = e.now.Add(25 * time.Hour)
	e.drain()
	calls := e.f.take()
	if !slices.Contains(calls, "/v1/artists/a1/albums?single@10") || slices.Contains(calls, "/v1/artists/a1/albums?single@20") {
		t.Fatalf("calls: %v", calls)
	}
}

func TestPagingIsBounded(t *testing.T) {
	e := newEnv(t)
	e.user("u1", allScopes)
	e.f.follows["u1"] = []string{"a1"}
	e.f.albums["a1/single"] = []album{{"x", "X", "2026-05-01", "day", []string{"a1"}}}
	e.drain()
	var list []album
	for i := range 500 {
		list = append(list, album{fmt.Sprintf("n%03d", i), "N", "2026-05-01", "day", []string{"a1"}})
	}
	e.f.mu.Lock()
	e.f.albums["a1/single"] = list
	e.f.mu.Unlock()
	e.f.take()
	e.now = e.now.Add(25 * time.Hour)
	e.drain()
	pages := 0
	for _, c := range e.f.take() {
		if strings.Contains(c, "?single@") {
			pages++
		}
	}
	if pages != 5 {
		t.Errorf("%d pages", pages)
	}
}

func TestQuotaStopsTheWorker(t *testing.T) {
	e := newEnv(t)
	u := e.user("u1", allScopes)
	e.f.follows["u1"] = []string{"a1"}
	e.f.status["/v1/artists/a1/albums"] = 500
	if _, err := e.s.Step(ctx); err != nil { // follow list
		t.Fatal(err)
	}
	e.f.mu.Lock()
	delete(e.f.status, "/v1/artists/a1/albums")
	e.f.quota = true
	e.f.mu.Unlock()
	if _, err := e.s.Step(ctx); err == nil {
		t.Fatal("quota error expected")
	}
	if p := e.list(u, ""); p.Checked != 0 {
		t.Errorf("counted as checked: %+v", p)
	}
	if e.sp.BlockedUntil().IsZero() {
		t.Fatal("no pause")
	}
	e.f.take()
	if did, err := e.s.Step(ctx); did || err != nil {
		t.Errorf("worked while paused: %v %v", did, err)
	}
	// Only the artist album lists are paused; the catalog lookups go on.
	e.f.mu.Lock()
	e.f.quota = false
	e.f.mu.Unlock()
	if _, err := e.sp.GetArtist(ctx, u.ID, "a1"); spotify.IsStatus(err, 429) {
		t.Errorf("catalog lookups blocked too: %v", err)
	}
}

func TestErrorsDoNotStickOnOneArtist(t *testing.T) {
	e := newEnv(t)
	u := e.user("u1", allScopes)
	e.f.follows["u1"] = []string{"a1", "a2"}
	e.f.status["/v1/artists/a1/albums"] = 404
	e.f.albums["a2/album"] = []album{{"ok", "OK", "2026-06-01", "day", []string{"a2"}}}
	e.drain()
	if got := ids(e.list(u, "")); got != "ok" {
		t.Errorf("list: %s", got)
	}
	if p := e.list(u, ""); p.Checked != 1 {
		t.Errorf("%+v", p)
	}
}

func TestOtherFollowersToken(t *testing.T) {
	e := newEnv(t)
	u1, u2 := e.user("u1", allScopes), e.user("u2", allScopes)
	e.f.follows["u1"], e.f.follows["u2"] = []string{"a1"}, []string{"a1"}
	e.f.albums["a1/album"] = []album{{"ok", "OK", "2026-06-01", "day", []string{"a1"}}}
	for range 2 { // both follow lists
		if _, err := e.s.Step(ctx); err != nil {
			t.Fatal(err)
		}
	}
	// The first follower's login is rejected by Spotify.
	if _, err := e.pool.Exec(ctx, `UPDATE users SET access_token = '', token_expires_at = NULL WHERE id = $1`,
		min(u1.ID, u2.ID)); err != nil {
		t.Fatal(err)
	}
	e.drain()
	if got := ids(e.list(u2, "")); got != "ok" {
		t.Errorf("list: %s", got)
	}
}

func TestFollowListReplacedOnlyWhenComplete(t *testing.T) {
	e := newEnv(t)
	u := e.user("u1", allScopes)
	e.f.follows["u1"] = []string{"a1", "a2", "a3", "a4", "a5"}
	e.drain()
	followed := func() int {
		t.Helper()
		return e.list(u, "").Followed
	}
	if followed() != 5 {
		t.Fatal(followed())
	}
	for name, breakIt := range map[string]func(){
		"error":        func() { e.f.status["/v1/me/following"] = 403 },
		"stuck cursor": func() { e.f.stuck = true },
	} {
		e.f.mu.Lock()
		e.f.status, e.f.stuck = map[string]int{}, false
		e.f.follows["u1"] = []string{"a1", "a2", "a3", "a4", "a5"}
		breakIt()
		e.f.mu.Unlock()
		e.f.take()
		e.now = e.now.Add(25 * time.Hour)
		e.drain()
		if calls := e.f.take(); len(calls) == 0 || len(calls) > 30 {
			t.Errorf("%s: calls %d", name, len(calls))
		}
		if followed() != 5 {
			t.Errorf("%s: %d followed", name, followed())
		}
	}
	e.f.mu.Lock()
	e.f.status, e.f.stuck = map[string]int{}, false
	e.f.follows["u1"] = []string{"a2"}
	e.f.mu.Unlock()
	e.now = e.now.Add(25 * time.Hour)
	e.drain()
	if followed() != 1 {
		t.Errorf("after unfollowing: %d", followed())
	}
}

func TestRefresh(t *testing.T) {
	e := newEnv(t)
	u, other := e.user("u1", allScopes), e.user("u2", allScopes)
	e.f.follows["u1"], e.f.follows["u2"] = []string{"a1"}, []string{"a2"}
	e.drain()
	e.f.take()
	e.now = e.now.Add(2 * time.Hour)
	at, ok, err := e.s.Refresh(ctx, u.ID)
	if err != nil || !ok || !at.Equal(e.now.Add(releases.RefreshCooldown)) {
		t.Fatalf("%v %v %v", at, ok, err)
	}
	if calls := e.f.take(); len(calls) != 0 {
		t.Fatalf("refresh only queues: %v", calls)
	}
	at2, ok, err := e.s.Refresh(ctx, u.ID)
	if err != nil || ok || !at2.Equal(at) {
		t.Fatalf("cooldown: %v %v %v", at2, ok, err)
	}
	e.drain()
	calls := e.f.take()
	want := []string{"/v1/me/following", "/v1/artists/a1/albums?album@0", "/v1/artists/a1/albums?single@0"}
	if !slices.Equal(calls, want) {
		t.Errorf("only the own artists: %v", calls)
	}
	if p := e.list(u, ""); p.RefreshAt == nil || !p.RefreshAt.Equal(at) {
		t.Errorf("%+v", p)
	}
	if p := e.list(other, ""); p.RefreshAt != nil {
		t.Errorf("cooldown of another user: %+v", p)
	}
}

// The week and month groups are built from "today" in the user's timezone.
func TestTodayInUsersTimezone(t *testing.T) {
	e := newEnv(t)
	u := e.user("u1", allScopes)
	e.now = time.Date(2026, 6, 30, 23, 30, 0, 0, time.UTC)
	if got := e.list(u, "").Today; got != "2026-07-01" { // server default Europe/Paris
		t.Errorf("default zone: %s", got)
	}
	zone := "America/New_York"
	u.Settings.Timezone = &zone
	if got := e.list(u, "").Today; got != "2026-06-30" {
		t.Errorf("own zone: %s", got)
	}
}
