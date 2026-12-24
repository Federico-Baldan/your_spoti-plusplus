package mcpserver_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestNewReleasesTool(t *testing.T) {
	e := newEnv(t, "")
	other := e.addUser("other", true, "", nil)
	for user, id := range map[string]string{e.admin.ID: "MINE", other.ID: "THEIRS"} {
		for _, q := range []string{
			`INSERT INTO releases (id, name, release_date, release_date_precision, sort_date, discovered_at)
				VALUES ($2, $2 || '-name', '2026-01-01', 'day', current_date, now())`,
			`INSERT INTO artist_releases (artist_id, release_id, album_group) VALUES ($2, $2, 'single')`,
			`INSERT INTO followed_artists (user_id, artist_id) VALUES ($1, $2)`,
		} {
			args := []any{user, id}
			if !strings.Contains(q, "$1") {
				args = []any{id}
				q = strings.ReplaceAll(q, "$2", "$1")
			}
			if _, err := e.pool.Exec(context.Background(), q, args...); err != nil {
				t.Fatal(err)
			}
		}
	}
	_, access, _ := e.authorize(e.session(e.admin.ID))
	s := e.mcpSession(access)
	res := mustOK(t, s, "new_releases", nil)
	text, _ := json.Marshal(res)
	if !strings.Contains(string(text), "MINE-name") || strings.Contains(string(text), "THEIRS") || res["followed"] != 1.0 {
		t.Fatalf("%s", text)
	}
	res = mustOK(t, s, "new_releases", map[string]any{"type": "album"})
	if text, _ := json.Marshal(res); strings.Contains(string(text), "MINE") {
		t.Fatalf("albums: %s", text)
	}
	if _, isErr, _ := call(t, s, "new_releases", map[string]any{"type": "compilation"}); !isErr {
		t.Error("unknown type accepted")
	}
}
