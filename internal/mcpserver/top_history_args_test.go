package mcpserver_test

import (
	"strings"
	"testing"
)

// A wrong argument is the caller's mistake: the tool says what it expects, not
// that it failed internally.
func TestTopHistoryNamesTheValidArguments(t *testing.T) {
	e := newEnv(t, "")
	_, access, _ := e.authorize(e.session(e.admin.ID))
	s := e.mcpSession(access)
	for _, args := range []map[string]any{{"kind": "albums"}, {"time_range": "all_time"}} {
		_, isErr, text := call(t, s, "spotify_top_history", args)
		if !isErr || !strings.Contains(text, "kind must be tracks or artists") {
			t.Errorf("%v: %v %q", args, isErr, text)
		}
	}
}
