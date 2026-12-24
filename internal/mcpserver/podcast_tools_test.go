package mcpserver_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestPodcastStatsTool(t *testing.T) {
	e := newEnv(t, "")
	e.seed(e.admin.ID)
	other := e.addUser("other", true, "", nil)
	for user, who := range map[string]string{e.admin.ID: "MINE", other.ID: "THEIRS"} {
		if _, err := e.pool.Exec(context.Background(), `INSERT INTO streaming_history (user_id, format, ts, ms_played, item_type, uri,
			episode_name, show_name, raw) VALUES ($1, 'full-privacy', '2026-11-10T12:00:00Z', 600000, 'episode', 'spotify:episode:' || $2,
			$2 || '-episode', $2 || '-show', '{}')`, user, who); err != nil {
			t.Fatal(err)
		}
	}
	_, access, _ := e.authorize(e.session(e.admin.ID))
	s := e.mcpSession(access)

	res := mustOK(t, s, "podcast_stats", map[string]any{"from": "2026-11-10", "to": "2026-11-10"})
	text, _ := json.Marshal(res)
	if res["minutes"] != 10.0 || res["episodes"] != 1.0 || res["shows"] != 1.0 || res["music_minutes"] != 17.0 ||
		!strings.Contains(string(text), "MINE-show") || !strings.Contains(string(text), "MINE-episode") ||
		strings.Contains(string(text), "THEIRS") {
		t.Fatalf("%s", text)
	}
	if _, isErr, _ := call(t, s, "podcast_stats", map[string]any{"kind": "music"}); !isErr {
		t.Error("unknown kind accepted")
	}
}
