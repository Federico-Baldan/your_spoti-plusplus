package spotify

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// scripted answers every API request with handle and records what arrived.
func scripted(t *testing.T, handle http.HandlerFunc) (*Client, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls = append(calls, r.Method+" "+strings.TrimPrefix(r.URL.Path, "/v1"))
		mu.Unlock()
		handle(w, r)
	}))
	t.Cleanup(srv.Close)
	c := New("id", "secret", &memStore{access: "a", refresh: "r", exp: time.Now().Add(time.Hour)}, nil)
	c.SetBaseURLs(srv.URL+"/v1", srv.URL)
	return c, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), calls...)
	}
}

// Writes that are not idempotent must be sent once: Spotify may have applied
// them although the answer says otherwise or never arrives.
func TestNonIdempotentWritesAreNotRetried(t *testing.T) {
	ctx := context.Background()
	writes := map[string]func(c *Client) error{
		"add to playlist": func(c *Client) error {
			_, err := c.AddToPlaylist(ctx, "u", "p", []string{"spotify:track:a"}, -1)
			return err
		},
		"create playlist": func(c *Client) error {
			_, err := c.CreatePlaylist(ctx, "u", "n", "d", false)
			return err
		},
		"queue":    func(c *Client) error { return c.Queue(ctx, "u", "spotify:track:a", "") },
		"next":     func(c *Client) error { return c.Next(ctx, "u", "") },
		"previous": func(c *Client) error { return c.Previous(ctx, "u", "") },
		"reorder": func(c *Client) error {
			_, err := c.ReorderPlaylist(ctx, "u", "p", 0, 2, 1)
			return err
		},
	}
	failures := map[string]http.HandlerFunc{
		"502": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(502) },
		"dropped connection": func(w http.ResponseWriter, _ *http.Request) {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				conn.Close()
			}
		},
	}
	for wname, write := range writes {
		for fname, fail := range failures {
			t.Run(wname+"/"+fname, func(t *testing.T) {
				t.Parallel()
				c, calls := scripted(t, fail)
				if err := write(c); err == nil {
					t.Fatal("error expected")
				}
				if got := calls(); len(got) != 1 {
					t.Fatalf("sent %d times: %v", len(got), got)
				}
			})
		}
	}
}

func TestIdempotentRequestsAreStillRetried(t *testing.T) {
	ctx := context.Background()
	for name, do := range map[string]func(c *Client) error{
		"get": func(c *Client) error { _, err := c.GetTrack(ctx, "u", "a"); return err },
		"remove by uri": func(c *Client) error {
			_, err := c.RemoveFromPlaylist(ctx, "u", "p", []string{"spotify:track:a"})
			return err
		},
		"library delete": func(c *Client) error { return c.RemoveFromLibrary(ctx, "u", []string{"spotify:track:a"}) },
		"details":        func(c *Client) error { n := "n"; return c.UpdatePlaylist(ctx, "u", "p", &n, nil, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var once sync.Once
			c, calls := scripted(t, func(w http.ResponseWriter, _ *http.Request) {
				first := false
				once.Do(func() { first = true })
				if first {
					w.WriteHeader(502)
					return
				}
				io.WriteString(w, `{}`)
			})
			if err := do(c); err != nil {
				t.Fatal(err)
			}
			if got := calls(); len(got) != 2 {
				t.Fatalf("want one retry, got %v", got)
			}
		})
	}
}

// A rejected POST (429 rate limit) was not applied and is sent again.
func TestRateLimitedPostIsRetried(t *testing.T) {
	var once sync.Once
	c, calls := scripted(t, func(w http.ResponseWriter, _ *http.Request) {
		first := false
		once.Do(func() { first = true })
		if first {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(429)
			return
		}
		w.WriteHeader(204)
	})
	if err := c.Next(context.Background(), "u", ""); err != nil {
		t.Fatal(err)
	}
	if got := calls(); len(got) != 2 {
		t.Fatalf("calls %v", got)
	}
}
