package mcpserver_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestTopGenresTool(t *testing.T) {
	e := newEnv(t, "")
	e.seed(e.admin.ID)
	if _, err := e.pool.Exec(context.Background(), `UPDATE artists SET genres = '{seeded-genre}'`); err != nil {
		t.Fatal(err)
	}
	_, access, _ := e.authorize(e.session(e.admin.ID))
	s := e.mcpSession(access)

	res := mustOK(t, s, "top_genres", map[string]any{"from": "2026-11-10", "to": "2026-11-10"})
	text, _ := json.Marshal(res)
	if !strings.Contains(string(text), `"genre":"seeded-genre"`) || !strings.Contains(string(text), `"plays":5`) ||
		res["plays_with_genre_percent"] != 100.0 {
		t.Fatalf("%s", text)
	}
}
