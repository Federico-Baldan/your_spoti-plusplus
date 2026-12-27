package spotify

import (
	"context"
	"io"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

// While a request waits out a short rate limit itself, the others of the same
// endpoints wait too: nothing is sent before Spotify's Retry-After has passed.
func TestShortPauseHoldsBackTheOthersWhileOneWaits(t *testing.T) {
	var n atomic.Int32
	var refusedAt, secondAt atomic.Int64
	refused := make(chan struct{})
	c, calls := scripted(t, func(w http.ResponseWriter, r *http.Request) {
		switch n.Add(1) {
		case 1:
			refusedAt.Store(time.Now().UnixNano())
			tooMany("1")(w, r)
			close(refused)
			return
		case 2:
			secondAt.Store(time.Now().UnixNano())
		}
		io.WriteString(w, `{}`)
	})
	first := make(chan error, 1)
	go func() {
		_, err := c.Devices(context.Background(), "u")
		first <- err
	}()
	<-refused
	time.Sleep(200 * time.Millisecond) // the first request is waiting now
	if _, err := c.Devices(context.Background(), "u"); err != nil {
		t.Fatal(err)
	}
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if after := time.Duration(secondAt.Load() - refusedAt.Load()); after < time.Second {
		t.Errorf("sent %v after the 429, during the pause of 1s", after)
	}
	if len(calls()) != 3 {
		t.Errorf("sent %v", calls())
	}
}

// An answer whose body is cut off is a failure, not an empty list: the backup
// would mark every playlist as deleted.
func TestCutOffAnswerIsNoEmptyList(t *testing.T) {
	c, calls := scripted(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
	})
	list, err := c.MyPlaylists(context.Background(), "u")
	if err == nil {
		t.Fatalf("read as %d playlists", len(list))
	}
	if len(calls()) != 3 { // tried again like a lost connection
		t.Errorf("sent %v", calls())
	}
}

// The request of a login counts and respects a pause like every other one.
func TestLoginRequestRespectsAPause(t *testing.T) {
	c, calls := scripted(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(429)
		io.WriteString(w, `{"error":{"status":429,"message":"Too many requests","reason":"QUOTA_EXCEEDED"}}`)
	})
	ctx := context.Background()
	if _, err := c.MeWithToken(ctx, "t"); !IsStatus(err, 429) {
		t.Fatal(err)
	}
	if _, err := c.MeWithToken(ctx, "t"); !IsStatus(err, 429) || len(calls()) != 1 {
		t.Fatalf("second login: %v, sent %v", err, calls())
	}
	if _, err := c.Me(ctx, "u"); !IsStatus(err, 429) || len(calls()) != 1 {
		t.Fatalf("/me during the pause: %v, sent %v", err, calls())
	}
	if n := c.usedToday("/me"); n != 1 {
		t.Errorf("%d requests counted", n)
	}
}
