package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

// An account is compared with others, or listed to them, only when it opted in.
// Off by default, also for accounts that existed before.
func TestAffinityNeedsOptIn(t *testing.T) {
	e, other, calls := accessEnv(t)
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := e.api.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SaveGlobalPreferences(ctx, e.api.Pool, db.GlobalPreferences{AllowRegistrations: true, AllowAffinity: true}); err != nil {
		t.Fatal(err)
	}
	route := func(ids string) (int, string) {
		t.Helper()
		resp, body := get(t, e.srv.URL+"/api/spotify/collaborative/top/songs?otherIds="+ids+
			"&mode=average&start=2026-01-01T00:00:00Z", true)
		return resp.StatusCode, body
	}
	playlist := func(ids ...string) (int, any) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"type": "affinity", "name": "x", "userIds": ids, "mode": "average", "nb": 5,
			"interval": map[string]any{"start": "2026-01-01T00:00:00Z", "end": "2026-02-01T00:00:00Z"}})
		code, out := send(t, http.MethodPost, e.srv.URL+"/api/spotify/playlist/create", "application/json", bytes.NewReader(b))
		return code, out["code"]
	}
	accounts := func() (names []string) {
		t.Helper()
		_, body := get(t, e.srv.URL+"/api/accounts", true)
		var list []struct {
			Username string
			Affinity bool
		}
		if err := json.Unmarshal([]byte(body), &list); err != nil {
			t.Fatalf("accounts: %v %s", err, body)
		}
		for _, a := range list {
			n := a.Username
			if a.Affinity {
				n += "+"
			}
			names = append(names, n)
		}
		slices.Sort(names)
		return names
	}

	for _, ids := range []string{other.ID, "nobody"} {
		if code, body := route(ids); code != 403 || !strings.Contains(body, "AFFINITY_NOT_SHARED") {
			t.Errorf("route %s: %d %s", ids, code, body)
		}
	}
	if code, c := playlist(e.user.ID, other.ID); code != 403 || c != "AFFINITY_NOT_SHARED" || calls.Load() != 0 {
		t.Errorf("playlist: %d %v, %d Spotify calls", code, c, calls.Load())
	}
	if got := strings.Join(accounts(), " "); got != "Alex" {
		t.Errorf("accounts shown to a normal account: %q", got)
	}
	exec(`UPDATE users SET admin = true WHERE id = $1`, e.user.ID)
	if got := strings.Join(accounts(), " "); got != "Alex Other" {
		t.Errorf("accounts shown to an admin: %q", got)
	}
	// an admin is not exempt
	if code, _ := route(other.ID); code != 403 {
		t.Errorf("admin without opt-in of the other: %d", code)
	}
	exec(`UPDATE users SET admin = false WHERE id = $1`, e.user.ID)

	// the other account opts in
	exec(`UPDATE users SET settings = settings || '{"affinitySharing": true}' WHERE id = $1`, other.ID)
	if code, body := route(other.ID); code != 200 {
		t.Errorf("opted in: %d %s", code, body)
	}
	if got := strings.Join(accounts(), " "); got != "Alex Other+" {
		t.Errorf("accounts after opt-in: %q", got)
	}
}

func TestAffinitySharingIsASetting(t *testing.T) {
	e, _, _ := accessEnv(t)
	if v, ok := e.me(t)["settings"].(map[string]any)["affinitySharing"]; ok && v != false {
		t.Fatalf("default: %v", v)
	}
	code, out := send(t, http.MethodPost, e.srv.URL+"/api/settings", "application/json", strings.NewReader(`{"affinitySharing":true}`))
	if code >= 300 {
		t.Fatalf("save: %d %v", code, out)
	}
	if v := e.me(t)["settings"].(map[string]any)["affinitySharing"]; v != true {
		t.Fatalf("after save: %v", v)
	}
	if code, _ := send(t, http.MethodPost, e.srv.URL+"/api/settings", "application/json", strings.NewReader(`{"affinitySharing":"yes"}`)); code != 400 {
		t.Fatalf("not a boolean: %d", code)
	}
}
