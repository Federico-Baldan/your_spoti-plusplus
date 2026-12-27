package releases_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/releases"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// Spotify gives development apps a small daily quota for artist albums (about
// 100 requests seen): many followed artists must be spread over several days.
func TestArtistRequestsStayWithinTheDailyQuota(t *testing.T) {
	e := newEnv(t)
	u := e.user("u1", allScopes)
	for i := range 75 { // the fake pages by 2, the list stops after 40 pages
		e.f.follows["u1"] = append(e.f.follows["u1"], fmt.Sprintf("a%03d", i))
	}
	e.s.Pace = releases.RequestGap

	// day runs the worker for 24 h, one step per tick, and counts the requests.
	day := func() int {
		e.f.take()
		for end := e.now.Add(24 * time.Hour); e.now.Before(end); e.now = e.now.Add(30 * time.Second) {
			if _, err := e.s.Step(ctx); err != nil {
				t.Fatal(err)
			}
		}
		n := 0
		for _, c := range e.f.take() {
			if strings.Contains(c, "/albums?") {
				n++
			}
		}
		return n
	}

	for i := range 3 {
		if n := day(); n < 50 || n > 62 {
			t.Errorf("day %d: %d artist requests", i+1, n)
		}
	}
	if p := e.list(u, ""); p.Checked != 75 {
		t.Errorf("after three days %d of %d artists read", p.Checked, p.Followed)
	}
	// A manual refresh makes everything due, not faster.
	if _, ok, err := e.s.Refresh(ctx, u.ID); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if n := day(); n > 62 {
		t.Errorf("after a refresh: %d artist requests", n)
	}
}

// With the day's budget used up the worker rests: no request, no warning.
func TestBudgetRestsTheWorker(t *testing.T) {
	e := newEnv(t)
	e.user("u1", allScopes)
	for i := range 75 {
		e.f.follows["u1"] = append(e.f.follows["u1"], fmt.Sprintf("a%03d", i))
	}
	job := spotify.Background(ctx)
	e.sp.SetPace(0, 0)
	for range 100 {
		did, err := e.s.Step(job)
		if err != nil {
			t.Fatal(err)
		}
		if !did {
			break
		}
	}
	e.f.take()
	for range 5 {
		if did, err := e.s.Step(job); did || err != nil {
			t.Fatal(did, err)
		}
		e.now = e.now.Add(30 * time.Second)
	}
	if calls := e.f.take(); len(calls) != 0 || !e.sp.BlockedUntil().IsZero() {
		t.Errorf("after the budget: %v %v", calls, e.sp.BlockedUntil())
	}
}
