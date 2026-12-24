package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
)

// accessEnv has the logged-in user "Alex" (with a public link "share") and a
// second account; calls counts the requests to Spotify.
func accessEnv(t *testing.T) (*meEnv, *db.User, *atomic.Int32) {
	t.Helper()
	calls := &atomic.Int32{}
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(404)
		io.WriteString(w, `{}`)
	})
	ctx := context.Background()
	other := &db.User{ID: db.NewID(), SpotifyID: "s2", Username: "Other", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, e.api.Pool, other); err != nil {
		t.Fatal(err)
	}
	if _, err := e.api.Pool.Exec(ctx, `UPDATE users SET public_token = 'share' WHERE id = $1`, e.user.ID); err != nil {
		t.Fatal(err)
	}
	e.api.Stats = stats.New(e.api.Pool, "Europe/Paris")
	e.api.registerStats()
	e.api.registerCatalog()
	return e, other, calls
}

func disableAffinity(t *testing.T, e *meEnv) {
	t.Helper()
	if err := db.SaveGlobalPreferences(context.Background(), e.api.Pool,
		db.GlobalPreferences{AllowRegistrations: true, AllowAffinity: false}); err != nil {
		t.Fatal(err)
	}
}

func TestAffinityDisabled(t *testing.T) {
	e, other, calls := accessEnv(t)
	disableAffinity(t, e)

	// 403, not 401: the user is logged in (the web app treats 401 as logout).
	resp, body := get(t, e.srv.URL+"/api/spotify/collaborative/top/songs?otherIds="+other.ID+
		"&mode=average&start=2026-01-01T00:00:00Z", true)
	if resp.StatusCode != 403 || !strings.Contains(body, "AFFINITY_NOT_ALLOWED") {
		t.Errorf("route: %d %s", resp.StatusCode, body)
	}

	// The playlist route must not compute affinity through the back door.
	b, _ := json.Marshal(map[string]any{"type": "affinity", "name": "x", "userIds": []string{other.ID}, "mode": "average", "nb": 5,
		"interval": map[string]any{"start": "2026-01-01T00:00:00Z", "end": "2026-02-01T00:00:00Z"}})
	code, out := send(t, http.MethodPost, e.srv.URL+"/api/spotify/playlist/create", "application/json", bytes.NewReader(b))
	if code != 403 || out["code"] != "AFFINITY_NOT_ALLOWED" || calls.Load() != 0 {
		t.Fatalf("playlist: %d %v, %d Spotify calls", code, out, calls.Load())
	}
}

func TestGuestsDoNotSpendTheOwnersQuota(t *testing.T) {
	e, _, calls := accessEnv(t)
	for _, path := range []string{"/api/track/unknown", "/api/artist/unknown/stats", "/api/track/unknown/rank"} {
		if resp, body := get(t, e.srv.URL+path+"?token=share", false); resp.StatusCode != 404 {
			t.Errorf("%s: %d %s", path, resp.StatusCode, body)
		}
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("guest caused %d Spotify requests", n)
	}
	get(t, e.srv.URL+"/api/track/unknown", true)
	if calls.Load() == 0 {
		t.Fatal("the owner's own page still loads unknown tracks")
	}
}

func TestGuestsSeeOnlyTheSharedAccount(t *testing.T) {
	e, other, _ := accessEnv(t)
	// Normal accounts see only accounts that opted in to affinity.
	if _, err := e.api.Pool.Exec(context.Background(),
		`UPDATE users SET settings = settings || '{"affinitySharing": true}' WHERE id = $1`, other.ID); err != nil {
		t.Fatal(err)
	}
	names := func(url string, cookie bool) (out []string) {
		t.Helper()
		resp, body := get(t, url, cookie)
		var list []struct{ Username string }
		if err := json.Unmarshal([]byte(body), &list); err != nil || resp.StatusCode != 200 {
			t.Fatalf("%d %s", resp.StatusCode, body)
		}
		for _, a := range list {
			out = append(out, a.Username)
		}
		return
	}
	if got := names(e.srv.URL+"/api/accounts", true); len(got) != 2 {
		t.Fatalf("logged in: %v", got)
	}
	if got := names(e.srv.URL+"/api/accounts?token=share", false); len(got) != 1 || got[0] != "Alex" {
		t.Fatalf("guest: %v", got)
	}
}

// A share token keeps working after the admin who saw it lost their rights:
// only its owner gets it.
func TestShareTokenOnlyForItsOwner(t *testing.T) {
	e, other, _ := accessEnv(t)
	ctx := context.Background()
	const theirs = "their-link"
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := e.api.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE users SET admin = true WHERE id = $1`, e.user.ID)
	exec(`UPDATE users SET public_token = $2 WHERE id = $1`, other.ID, theirs)
	for name, path := range map[string]string{"admin view": "/api/me?viewAs=" + other.ID, "share link": "/api/me?token=" + theirs} {
		resp, body := get(t, e.srv.URL+path, name == "admin view")
		if resp.StatusCode != 200 || !strings.Contains(body, `"username":"Other"`) || strings.Contains(body, theirs) {
			t.Errorf("%s: %d %s", name, resp.StatusCode, body)
		}
	}
	if _, body := get(t, e.srv.URL+"/api/me", true); !strings.Contains(body, `"share"`) {
		t.Errorf("own share link missing: %s", body)
	}
}
