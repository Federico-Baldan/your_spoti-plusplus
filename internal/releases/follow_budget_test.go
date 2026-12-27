package releases_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

type storedLimits string

func (s storedLimits) LoadLimits(context.Context) (string, error) { return string(s), nil }
func (storedLimits) SaveLimits(context.Context, string) error     { return nil }

// With the budget of the follow list used up, that list waits without a
// warning on every step, and the artists already known are still read.
func TestFollowListBudgetDoesNotStopArtistChecks(t *testing.T) {
	e := newEnv(t)
	u := e.user("u1", allScopes)
	e.f.follows[u.ID] = []string{"a1"}
	e.f.follows["u1"] = []string{"a1"}
	e.drain()
	e.f.take()

	limits := storedLimits(fmt.Sprintf(`{"counts":{"/me/following":{"%d":1000}}}`, time.Now().Unix()/3600))
	if err := e.sp.KeepLimits(ctx, limits); err != nil {
		t.Fatal(err)
	}
	// the follow list and the artist are both due again
	e.now = e.now.Add(48 * time.Hour)
	job := spotify.Background(ctx)
	did, err := e.s.Step(job)
	if err != nil {
		t.Fatal(err)
	}
	if calls := e.f.take(); !did || len(calls) == 0 {
		t.Fatalf("the artist was not read: %v %v", did, calls)
	}
}
