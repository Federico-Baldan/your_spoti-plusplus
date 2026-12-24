package spotify

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func tooMany(retryAfter string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", retryAfter)
		w.WriteHeader(429)
	}
}

// A pause the caller has no time to wait out is returned as the 429 it is and
// remembered: nothing is sent to these endpoints before it ends.
func TestPauseLongerThanTheDeadlineIsRemembered(t *testing.T) {
	c, calls := scripted(t, tooMany("100"))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	start := time.Now()
	_, err := c.Devices(ctx, "u")
	var se *Error
	if !errors.As(err, &se) || se.Status != 429 || se.RetryAfter != 100*time.Second || time.Since(start) > 2*time.Second {
		t.Fatalf("%v after %v", err, time.Since(start))
	}
	_, err = c.Devices(ctx, "u")
	if !errors.As(err, &se) || se.RetryAfter < 90*time.Second || len(calls()) != 1 {
		t.Fatalf("second call: %v, sent %v", err, calls())
	}
	// a short pause is neither the banner's nor the quota's business
	if !c.BlockedUntil().IsZero() || !c.QuotaBlockedUntil().IsZero() {
		t.Fatalf("blocked %v, quota %v", c.BlockedUntil(), c.QuotaBlockedUntil())
	}
}

// Another request that has the time waits for the end of a short pause instead
// of failing: a single 429 must not stop a running import or cleanup.
func TestShortPauseIsWaitedOutByOtherRequests(t *testing.T) {
	var n atomic.Int32
	c, calls := scripted(t, func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 1 {
			tooMany("2")(w, r)
			return
		}
		io.WriteString(w, `{}`)
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := c.Devices(ctx, "u"); !IsStatus(err, 429) {
		t.Fatalf("%v", err)
	}
	start := time.Now()
	if _, err := c.Devices(context.Background(), "u"); err != nil || time.Since(start) < 1500*time.Millisecond {
		t.Fatalf("%v after %v", err, time.Since(start))
	}
	if got := calls(); len(got) != 2 {
		t.Fatalf("sent %v", got)
	}
}

// Used up retries leave a pause too, so the next caller does not start over at once.
func TestExhaustedRetriesPauseTheEndpoints(t *testing.T) {
	c, calls := scripted(t, tooMany("1"))
	if _, err := c.Devices(context.Background(), "u"); !IsStatus(err, 429) || len(calls()) != 6 {
		t.Fatalf("%v %v", err, calls())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if _, err := c.Devices(ctx, "u"); !IsStatus(err, 429) || len(calls()) != 6 {
		t.Fatalf("sent during the pause: %v %v", err, calls())
	}
}
