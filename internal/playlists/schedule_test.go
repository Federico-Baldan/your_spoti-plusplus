package playlists

import (
	"testing"
	"time"
)

// Without the user list nothing was backed up: try again soon.
func TestCycleWithoutUsersIsRepeatedSoon(t *testing.T) {
	s, _, _ := setup(t)
	if wait := s.cycle(ctx); wait != time.Hour {
		t.Fatalf("after a good run: %v", wait)
	}
	s.pool.Close()
	if wait := s.cycle(ctx); wait > 5*time.Minute {
		t.Fatalf("after a failed one: %v", wait)
	}
}

// A top list that was not saved is due, however fresh the others are.
func TestTopIsDueWhileOneListIsMissing(t *testing.T) {
	s, _, u := setup(t)
	due := func() bool {
		t.Helper()
		ok, err := s.topDue(ctx, u)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	save := func(kind, rng string, age time.Duration) {
		t.Helper()
		if _, err := s.pool.Exec(ctx, `INSERT INTO spotify_top_snapshots (user_id, kind, time_range, ids, items, last_checked_at)
			VALUES ($1, $2, $3, '{}', '[]', $4)`, u.ID, kind, rng, time.Now().Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	save("tracks", "short_term", time.Minute)
	if !due() {
		t.Fatal("five lists were never saved")
	}
	for _, kind := range TopKinds {
		for _, rng := range TopRanges {
			if kind != "tracks" || rng != "short_term" {
				save(kind, rng, 30*time.Hour)
			}
		}
	}
	if !due() {
		t.Fatal("five lists are 30 hours old")
	}
	if _, err := s.pool.Exec(ctx, `UPDATE spotify_top_snapshots SET last_checked_at = now() - interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	if due() {
		t.Fatal("all lists are fresh")
	}
}
