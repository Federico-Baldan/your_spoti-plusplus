package mcpserver_test

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOnThisDayTool(t *testing.T) {
	e := newEnv(t, "")
	e.seed(e.admin.ID) // 5 plays on 10 November 2026
	_, access, _ := e.authorize(e.session(e.admin.ID))
	s := e.mcpSession(access)
	res := mustOK(t, s, "on_this_day", map[string]any{"date": "11-10"})
	text, _ := json.Marshal(res)
	// Only earlier years: before 10 November 2027 there is nothing yet.
	if res["date"] != "11-10" || res["timezone"] != "Europe/Berlin" || res["since"] != "2026-11-10" || !strings.Contains(string(text), `"years":[`) {
		t.Fatalf("%s", text)
	}
	if _, isErr, msg := call(t, s, "on_this_day", map[string]any{"date": "10.11."}); !isErr || !strings.Contains(msg, "MM-DD") {
		t.Fatalf("bad date: %v %s", isErr, msg)
	}
}
