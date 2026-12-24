package releases_test

import (
	"strings"
	"testing"
)

func (e *env) set(userID, settings string) {
	e.t.Helper()
	if _, err := e.pool.Exec(ctx, `UPDATE users SET settings = settings || $2::jsonb WHERE id = $1`, userID, settings); err != nil {
		e.t.Fatal(err)
	}
}

// An account that switched new releases off is not polled for at all; others
// are unaffected.
func TestSwitchedOffForAnAccount(t *testing.T) {
	e := newEnv(t)
	off, on := e.user("off", allScopes), e.user("on", allScopes)
	e.set(off.ID, `{"releasesTracking": false}`)
	e.f.follows["off"] = []string{"mine"}
	e.f.follows["on"] = []string{"theirs"}
	e.drain()
	calls := strings.Join(e.f.take(), " ")
	if strings.Contains(calls, "mine") || !strings.Contains(calls, "theirs") || strings.Count(calls, "/me/following") != 1 {
		t.Errorf("calls: %s", calls)
	}
	off.Settings.ReleasesTracking = new(false)
	if p := e.list(off, ""); p.Off != "account" {
		t.Errorf("off: %q", p.Off)
	}
	if p := e.list(on, ""); p.Off != "" {
		t.Errorf("on: %q", p.Off)
	}

	// switched on again, it is read at once
	e.set(off.ID, `{"releasesTracking": true}`)
	e.drain()
	if calls := strings.Join(e.f.take(), " "); !strings.Contains(calls, "mine") {
		t.Errorf("not read again: %s", calls)
	}
}

func TestSwitchedOffForTheServer(t *testing.T) {
	e := newEnv(t)
	u := e.user("u1", allScopes)
	e.f.follows["u1"] = []string{"a1"}
	e.s.Disabled = true
	e.drain()
	if calls := e.f.take(); len(calls) != 0 {
		t.Errorf("calls: %v", calls)
	}
	if p := e.list(u, ""); p.Off != "server" {
		t.Errorf("off: %q", p.Off)
	}
}
