package releases_test

import (
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// The budget holding the follow list back is no error, is not tried again at
// every step and does not keep the artists from being checked.
func TestBudgetOnTheFollowListLeavesTheChecksRunning(t *testing.T) {
	e := newEnv(t)
	u := e.user("u1", allScopes)
	e.f.follows["u1"] = []string{"a1"}
	if _, err := e.s.Step(ctx); err != nil { // follow list
		t.Fatal(err)
	}
	e.sp.SetPace(0, 0)
	job := spotify.Background(ctx)
	var err error
	for range 2000 {
		if _, _, _, err = e.sp.FollowedArtists(job, u.ID, ""); err != nil {
			break
		}
	}
	if !spotify.IsStatus(err, 429) {
		t.Fatalf("budget not used up: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE release_state SET sync_next_at = $1`, e.now); err != nil {
		t.Fatal(err)
	}
	e.f.take()
	if did, err := e.s.Step(job); !did || err != nil {
		t.Fatalf("step: %v %v", did, err)
	}
	if calls := e.f.take(); len(calls) != 2 {
		t.Errorf("artist not checked: %v", calls)
	}
}
