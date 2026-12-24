package spotify

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func quota(retryAfter string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if retryAfter != "" {
			w.Header().Set("Retry-After", retryAfter)
		}
		w.WriteHeader(429)
		io.WriteString(w, `{"error":{"status":429,"message":"API quota exceeded","reason":"QUOTA_EXCEEDED"}}`)
	}
}

func TestQuotaErrorBlocksTheEndpointFamily(t *testing.T) {
	ctx := context.Background()
	c, calls := scripted(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1/tracks/") || strings.HasPrefix(r.URL.Path, "/v1/albums/") {
			quota("1")(w, r)
			return
		}
		io.WriteString(w, `{}`)
	})
	if until := c.BlockedUntil(); !until.IsZero() {
		t.Fatalf("blocked before any request: %v", until)
	}
	start := time.Now()
	_, err := c.GetTrack(ctx, "u", "a")
	var se *Error
	if !errors.As(err, &se) || !se.Quota() || se.RetryAfter != time.Second {
		t.Fatalf("err %v %+v", err, se)
	}
	if time.Since(start) > 500*time.Millisecond || len(calls()) != 1 {
		t.Fatalf("quota errors must not be retried: %v", calls())
	}
	// while blocked nothing is sent to the affected endpoints, for any user
	_, err = c.GetAlbum(ctx, "other", "b")
	if !errors.As(err, &se) || !se.Quota() || se.RetryAfter <= 0 || len(calls()) != 1 {
		t.Fatalf("blocked call: %v %v", err, calls())
	}
	if until := c.BlockedUntil(); until.Before(start) || until.After(time.Now().Add(time.Second)) {
		t.Fatalf("blocked until %v", until)
	}
	// other endpoint families keep working
	if _, err := c.RecentlyPlayed(ctx, "u", time.Time{}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	if !c.BlockedUntil().IsZero() {
		t.Fatal("block must end with Retry-After")
	}
	_, _ = c.GetTrack(ctx, "u", "a")
	if got := calls(); len(got) != 3 {
		t.Fatalf("after the block the request goes out again: %v", got)
	}
}

// A long Retry-After is kept on the error, so callers can back off.
func TestLongRetryAfterIsReported(t *testing.T) {
	c, calls := scripted(t, quota("3600"))
	_, err := c.Me(context.Background(), "u")
	var se *Error
	if !errors.As(err, &se) || se.RetryAfter != time.Hour || len(calls()) != 1 {
		t.Fatalf("%v %+v %v", err, se, calls())
	}
}

// Without Retry-After a quota error still pauses the endpoints for a while.
func TestQuotaWithoutRetryAfter(t *testing.T) {
	c, calls := scripted(t, quota(""))
	_, _ = c.Me(context.Background(), "u")
	_, _ = c.Me(context.Background(), "u")
	if len(calls()) != 1 || time.Until(c.BlockedUntil()) < time.Minute {
		t.Fatalf("calls %v blocked until %v", calls(), c.BlockedUntil())
	}
}

// Only a used up quota is a "quota" pause; other long pauses are not.
func TestQuotaBlockedUntil(t *testing.T) {
	c, _ := scripted(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "600")
		w.WriteHeader(429)
	})
	_, _ = c.Me(context.Background(), "u")
	if c.BlockedUntil().IsZero() || !c.QuotaBlockedUntil().IsZero() {
		t.Fatalf("rate limit: blocked %v quota %v", c.BlockedUntil(), c.QuotaBlockedUntil())
	}
	c, _ = scripted(t, quota("600"))
	_, _ = c.Me(context.Background(), "u")
	if d := time.Until(c.QuotaBlockedUntil()); d < 9*time.Minute || d > 10*time.Minute {
		t.Fatalf("quota pause: %v", d)
	}
}
