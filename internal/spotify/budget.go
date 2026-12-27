package spotify

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"golang.org/x/time/rate"
)

// Spotify limits Development Mode apps by a daily quota per group of endpoints,
// shared by all apps of the developer account, and publishes no numbers. So the
// app's own jobs stop before Spotify would refuse everything: each group below
// has a budget over 24 h. A click in the app is counted but never refused here.
var dailyBudgets = map[string]int{
	"artist-albums":   70,   // about 100 were accepted, others report less
	"recently-played": 400,  // refused after about 540
	"catalog":         400,  // no numbers known
	"/search":         200,  // no numbers known
	"player":          6000, // per account, the skip tracker: a day with 8 h of music takes about 2,200
}

// otherBudget is the budget of every other group, against a runaway job.
const otherBudget = 1000

// ReasonBudget marks a request the app held back itself.
const ReasonBudget = "APP_BUDGET"

// Budget reports that the request was held back by the app's own budget.
func (e *Error) Budget() bool { return e.Reason == ReasonBudget }

// priority says how much of a budget a request may use.
type priority int

const (
	interactive priority = iota // a person waits: never refused
	background                  // the app's own jobs: the budget
	bulk                        // imports and back-filling: half of it
)

type priorityKey struct{}

func withPriority(ctx context.Context, p priority) context.Context {
	return context.WithValue(ctx, priorityKey{}, max(p, priorityOf(ctx)))
}

func priorityOf(ctx context.Context) priority {
	p, _ := ctx.Value(priorityKey{}).(priority)
	return p
}

// SetPace sets how fast the jobs may send: burst at once, then one per every
// (0: no limit, for tests).
func (c *Client) SetPace(every time.Duration, burst int) {
	c.pace = rate.NewLimiter(rate.Every(every), burst)
}

// Background marks the requests of a job nobody waits for: they are spaced out
// and stop at the daily budget.
func Background(ctx context.Context) context.Context { return withPriority(ctx, background) }

// Bulk marks a large job: like Background, with half the budget, so that it
// leaves room for the everyday jobs.
func Bulk(ctx context.Context) context.Context { return withPriority(ctx, bulk) }

// The budgets count whole hours; the current one and the 24 before it cover at
// least 24 h.
const budgetHours = 24

// used drops the old hours of a group and sums the rest. c.mu is held.
func (c *Client) used(group string, hour int64) int {
	n := 0
	for h, v := range c.counts[group] {
		if h < hour-budgetHours {
			delete(c.counts[group], h)
			continue
		}
		n += v
	}
	return n
}

func (c *Client) usedToday(group string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.used(group, c.now().Unix()/3600)
}

// counter is what a request is counted under. The player is polled for every
// account all day, and one shared budget would run out with a few listeners:
// each has its own. Spotify has not refused it so far; if it does, the pause
// holds for all.
func counter(userID, group string) string {
	if group == "player" {
		return group + " " + userID
	}
	return group
}

// reserve counts a request that is about to be sent, or refuses it when the
// caller's budget is used up.
func (c *Client) reserve(ctx context.Context, userID, group string) *Error {
	limit, ok := dailyBudgets[group]
	if !ok {
		limit = otherBudget
	}
	p := priorityOf(ctx)
	if p == bulk {
		limit /= 2
	}
	now := c.now()
	hour := now.Unix() / 3600
	c.mu.Lock()
	key := counter(userID, group)
	n := c.used(key, hour)
	if p != interactive && n >= limit {
		// free again when enough of the oldest hours have left the window
		last := hour
		for h := hour - budgetHours; h <= hour && n >= limit; h++ {
			n -= c.counts[key][h]
			last = h
		}
		c.mu.Unlock()
		return &Error{Status: http.StatusTooManyRequests, Reason: ReasonBudget,
			Message:    "not sent: the app's daily request budget for " + group + " is used up",
			RetryAfter: time.Unix((last+budgetHours+1)*3600, 0).Sub(now)}
	}
	if c.counts[key] == nil {
		c.counts[key] = map[int64]int{}
	}
	c.counts[key][hour]++
	c.mu.Unlock()
	c.save(ctx)
	return nil
}

// LimitStore keeps the counters and Spotify's pauses over restarts.
type LimitStore interface {
	LoadLimits(ctx context.Context) (string, error) // "" when there are none
	SaveLimits(ctx context.Context, limits string) error
}

type savedLimits struct {
	Counts map[string]map[int64]int `json:"counts"`
	Pauses map[string]savedPause    `json:"pauses"`
}

type savedPause struct {
	Until  time.Time `json:"until"`
	Reason string    `json:"reason"`
}

// KeepLimits restores the limits of an earlier run and saves them from now on.
// Call it before the first request.
func (c *Client) KeepLimits(ctx context.Context, store LimitStore) error {
	v, err := store.LoadLimits(ctx)
	if err != nil {
		return err
	}
	var s savedLimits
	if v != "" {
		if err := json.Unmarshal([]byte(v), &s); err != nil {
			slog.Warn("spotify: saved request limits unreadable, starting afresh", "err", err)
			s = savedLimits{}
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.limits = store
	for group, hours := range s.Counts {
		c.counts[group] = hours
	}
	for group, p := range s.Pauses {
		if p.Until.After(time.Now()) {
			c.blocked[group] = block{until: p.Until, reason: p.Reason, long: true}
		}
	}
	return nil
}

// save writes the limits; a failure only costs their memory after a restart.
func (c *Client) save(ctx context.Context) {
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	c.mu.Lock()
	store := c.limits
	s := savedLimits{Counts: c.counts, Pauses: map[string]savedPause{}}
	for group, b := range c.blocked {
		if b.long && b.until.After(time.Now()) {
			s.Pauses[group] = savedPause{b.until, b.reason}
		}
	}
	v, err := json.Marshal(s)
	c.mu.Unlock()
	if store == nil || err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := store.SaveLimits(ctx, string(v)); err != nil {
		slog.Warn("spotify: save request limits", "err", err)
	}
}
