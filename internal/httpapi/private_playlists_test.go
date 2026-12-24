package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/playlists"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
)

// guest is the query of a visitor of the share link.
const guest = "to" + "ken=share"

// privateEnv has the listener "Alex" (public link "share", Spotify id s1) with
// plays in: a public playlist, his own private one, somebody else's private one
// and a private one of his library (backup).
func privateEnv(t *testing.T) (*meEnv, *atomic.Int32) {
	t.Helper()
	calls := &atomic.Int32{}
	e := newMeServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		meta := map[string][3]string{ // name, owner, public
			"pub":    {"Public Mix", "friend", "true"},
			"mine":   {"Mine Secret", "s1", "false"},
			"theirs": {"Theirs Secret", "friend", "false"},
		}
		id := strings.TrimPrefix(r.URL.Path, "/v1/playlists/")
		m, ok := meta[id]
		if !ok {
			w.WriteHeader(404)
			io.WriteString(w, `{}`)
			return
		}
		io.WriteString(w, `{"id":"`+id+`","name":"`+m[0]+`","public":`+m[2]+`,"owner":{"id":"`+m[1]+`"},"images":[{"url":"https://img/`+id+`"}]}`)
	})
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := e.api.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE users SET public_token = 'share', admin = true WHERE id = $1`, e.user.ID)
	for i, id := range []string{"pub", "mine", "theirs", "lib"} {
		at := time.Now().Add(-time.Duration(i+1) * time.Hour)
		exec(`INSERT INTO plays (user_id, track_id, album_id, primary_artist_id, artist_ids, played_at, duration_ms, source,
			context_type, context_uri) VALUES ($1, 't1', 'al', 'ar', '{ar}', $2, 1000, 'live', 'playlist', $3)`,
			e.user.ID, at, "spotify:playlist:"+id)
		exec(`INSERT INTO playback_events (user_id, track_id, started_at, ended_at, progress_ms, duration_ms,
			skipped, end_reason, context_type, context_uri, item_type) VALUES ($1, 't1', $2, $2, 0, 1000, true, 'skip', 'playlist', $3, 'track')`, e.user.ID, at, "spotify:playlist:"+id)
	}
	exec(`INSERT INTO playlist_backups (user_id, playlist_id, name, image, owner_id, public)
		VALUES ($1, 'lib', 'Library Secret', 'https://img/lib', 's1', false)`, e.user.ID)
	e.api.Stats = stats.New(e.api.Pool, "Europe/Paris")
	e.api.Playlists = playlists.New(e.api.Pool, e.api.Spotify, e.api.Log, time.Hour)
	e.api.registerStats()
	e.api.registerLibrary()
	e.api.registerSkips()
	return e, calls
}

var hidden = []string{"Secret", "img/mine", "img/lib", "img/theirs", "playlist:mine", "playlist:lib", "playlist:theirs",
	`"mine"`, `"lib"`, `"theirs"`}

func noSecrets(t *testing.T, what, body string) {
	t.Helper()
	for _, s := range hidden {
		if strings.Contains(body, s) {
			t.Errorf("%s shows %q: %s", what, s, body)
			return
		}
	}
}

func ok(t *testing.T, url string, cookie bool) string {
	t.Helper()
	resp, body := get(t, url, cookie)
	if resp.StatusCode != 200 {
		t.Fatalf("%s: %d %s", url, resp.StatusCode, body)
	}
	return body
}

func TestOwnSourcesNamePrivatePlaylists(t *testing.T) {
	e, _ := privateEnv(t)
	body := ok(t, e.srv.URL+"/api/sources", true)
	for _, want := range []string{"Public Mix", "Mine Secret", "Library Secret"} {
		if !strings.Contains(body, want) {
			t.Errorf("own page misses %q: %s", want, body)
		}
	}
	// a playlist of somebody else that is private stays unnamed
	if strings.Contains(body, "Theirs Secret") {
		t.Errorf("name of another owner's private playlist: %s", body)
	}
}

func TestShareLinkHidesPrivatePlaylists(t *testing.T) {
	e, calls := privateEnv(t)
	// a visitor causes no request with the owner's Spotify token
	ok(t, e.srv.URL+"/api/sources?token=share", false)
	if n := calls.Load(); n != 0 {
		t.Fatalf("visitor caused %d Spotify requests", n)
	}
	ok(t, e.srv.URL+"/api/sources", true) // the owner resolves the names

	list := ok(t, e.srv.URL+"/api/sources?token=share", false)
	noSecrets(t, "sources", list)
	if !strings.Contains(list, "Public Mix") || !strings.Contains(list, "spotify:playlist:pub") {
		t.Errorf("public playlist hidden: %s", list)
	}
	noSecrets(t, "track sources", ok(t, e.srv.URL+"/api/track/t1/sources?token=share", false))
	noSecrets(t, "skips", ok(t, e.srv.URL+"/api/skips?token=share", false))

	// a hidden source keeps its page, under a key that says nothing
	var rep struct {
		Sources []struct {
			URI     string `json:"uri"`
			Private bool   `json:"private"`
			Count   int    `json:"count"`
		} `json:"sources"`
	}
	if err := json.Unmarshal([]byte(list), &rep); err != nil {
		t.Fatal(err)
	}
	private := 0
	for _, s := range rep.Sources {
		if !s.Private {
			continue
		}
		private++
		body := ok(t, e.srv.URL+"/api/sources/detail?"+guest+"&uri="+url.QueryEscape(s.URI), false)
		noSecrets(t, "detail", body)
		if !strings.Contains(body, `"count":1`) {
			t.Errorf("detail of %s has no plays: %s", s.URI, body)
		}
	}
	if private != 3 {
		t.Errorf("%d private sources, want 3: %s", private, list)
	}
	// the real address of a hidden playlist is not found
	for _, id := range []string{"mine", "theirs", "lib"} {
		resp, body := get(t, e.srv.URL+"/api/sources/detail?"+guest+"&uri=spotify:playlist:"+id, false)
		if resp.StatusCode != 404 {
			t.Errorf("detail %s: %d %s", id, resp.StatusCode, body)
		}
	}
}

// An admin viewing another account and another account asking for the same
// address learn nothing either.
func TestOtherAccountsDoNotSeePrivatePlaylists(t *testing.T) {
	e, calls := privateEnv(t)
	ctx := context.Background()
	ok(t, e.srv.URL+"/api/sources", true)
	calls.Store(0)

	other := &db.User{ID: db.NewID(), SpotifyID: "s2", Username: "Other", Admin: true, Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, e.api.Pool, other); err != nil {
		t.Fatal(err)
	}
	if _, err := e.api.Pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		auth.HashToken(testSessionKey, "tok2"), other.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	as := func(path string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, e.srv.URL+path, nil)
		req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "tok2"})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	for _, path := range []string{"/api/sources?viewAs=" + e.user.ID, "/api/skips?viewAs=" + e.user.ID,
		"/api/track/t1/sources?viewAs=" + e.user.ID} {
		code, body := as(path)
		if code != 200 || !strings.Contains(body, "private") {
			t.Fatalf("%s: %d %s", path, code, body)
		}
		noSecrets(t, path, body)
	}
	for _, id := range []string{"mine", "theirs", "lib"} {
		if code, body := as("/api/sources/detail?uri=spotify:playlist:" + id); code != 404 {
			t.Errorf("detail %s of an account that never played it: %d %s", id, code, body)
		}
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("%d Spotify requests", n)
	}
}

// A public playlist that turns private is no longer named to visitors.
func TestPublicNamesAreCheckedAgain(t *testing.T) {
	e, calls := privateEnv(t)
	ok(t, e.srv.URL+"/api/sources", true)
	calls.Store(0)
	ok(t, e.srv.URL+"/api/sources", true)
	if n := calls.Load(); n != 0 {
		t.Fatalf("names fetched again at once: %d", n)
	}
	if _, err := e.api.Pool.Exec(context.Background(), `UPDATE context_names SET fetched_at = now() - interval '8 days'`); err != nil {
		t.Fatal(err)
	}
	ok(t, e.srv.URL+"/api/sources", true)
	if n := calls.Load(); n != 1 {
		t.Fatalf("%d requests, want one for the public playlist", n)
	}
}
