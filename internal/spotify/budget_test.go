package spotify

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"
)

type memLimits struct{ v string }

func (m *memLimits) LoadLimits(context.Context) (string, error) { return m.v, nil }
func (m *memLimits) SaveLimits(_ context.Context, v string) error {
	m.v = v
	return nil
}

func ok(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, `{"items":[]}`) }

// The app's own jobs stop at the daily budget; a person is never refused and no
// pause is announced.
func TestBudgetStopsJobsOnly(t *testing.T) {
	c, calls := scripted(t, ok)
	now := time.Date(2026, 6, 10, 12, 30, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	get := func(ctx context.Context) error {
		_, _, err := c.ArtistAlbums(ctx, "u", "a", "album", 0)
		return err
	}
	job := Background(context.Background())
	limit := dailyBudgets["artist-albums"]
	c.SetPace(0, 0)
	for i := range limit {
		if err := get(job); err != nil {
			t.Fatal(i, err)
		}
	}
	var se *Error
	if err := get(job); !errors.As(err, &se) || !se.Budget() || se.Quota() || se.RetryAfter < 23*time.Hour || se.RetryAfter > 26*time.Hour {
		t.Fatalf("job over budget: %v %+v", err, se)
	}
	if len(calls()) != limit {
		t.Fatalf("%d requests sent", len(calls()))
	}
	if !c.BlockedUntil().IsZero() {
		t.Error("the own budget shows as a Spotify pause")
	}
	if err := get(context.Background()); err != nil {
		t.Errorf("a click was refused: %v", err)
	}
	// other endpoints are apart
	if _, err := c.RecentlyPlayed(job, "u", time.Time{}); err != nil {
		t.Error(err)
	}
	now = now.Add(se.RetryAfter + time.Second)
	if err := get(job); err != nil {
		t.Errorf("after the pause: %v", err)
	}
}

func TestBulkUsesHalfTheBudget(t *testing.T) {
	c, calls := scripted(t, func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, `{"id":"t"}`) })
	c.SetPace(0, 0)
	big := Background(Bulk(context.Background()))
	var err error
	for range dailyBudgets["catalog"] {
		if _, err = c.GetTrack(big, "u", "t"); err != nil {
			break
		}
	}
	var se *Error
	if !errors.As(err, &se) || !se.Budget() || len(calls()) != dailyBudgets["catalog"]/2 {
		t.Fatalf("bulk: %v after %d", err, len(calls()))
	}
	if _, err := c.GetTrack(Background(context.Background()), "u", "t"); err != nil {
		t.Errorf("the other jobs have the rest: %v", err)
	}
}

// A restart must neither reset the counters nor ask Spotify again during a pause.
func TestLimitsSurviveARestart(t *testing.T) {
	ctx := context.Background()
	store := &memLimits{}
	first, _ := scripted(t, quota("3600"))
	if err := first.KeepLimits(ctx, store); err != nil {
		t.Fatal(err)
	}
	if _, err := first.RecentlyPlayed(Background(ctx), "u", time.Time{}); err == nil {
		t.Fatal("quota error expected")
	}

	second, calls := scripted(t, ok)
	if err := second.KeepLimits(ctx, store); err != nil {
		t.Fatal(err)
	}
	if second.QuotaBlockedUntil().IsZero() {
		t.Fatal("pause forgotten")
	}
	var se *Error
	if _, err := second.RecentlyPlayed(ctx, "u", time.Time{}); !errors.As(err, &se) || !se.Quota() || len(calls()) != 0 {
		t.Fatalf("sent during the pause: %v %v", err, calls())
	}
	if n := second.usedToday("recently-played"); n != 1 {
		t.Errorf("counter: %d", n)
	}
}

// Each account polls the player on its own budget, and a command to the player
// is never held back.
func TestPlayerBudgetPerAccount(t *testing.T) {
	c, _ := scripted(t, ok)
	c.SetPace(0, 0)
	job := Background(context.Background())
	old := dailyBudgets["player"]
	dailyBudgets["player"] = 3
	t.Cleanup(func() { dailyBudgets["player"] = old })
	var err error
	for range 3 {
		if _, err = c.Devices(job, "u"); err != nil {
			t.Fatal(err)
		}
	}
	var se *Error
	if _, err = c.Devices(job, "u"); !errors.As(err, &se) || !se.Budget() {
		t.Fatalf("over budget: %v", err)
	}
	if _, err = c.Devices(job, "v"); err != nil {
		t.Errorf("another account: %v", err)
	}
	if err = c.Pause(job, "u", ""); err != nil {
		t.Errorf("a command was refused: %v", err)
	}
}
