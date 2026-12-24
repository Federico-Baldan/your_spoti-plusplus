package releases_test

import (
	"slices"
	"strings"
	"testing"
)

// A route that answers 429 with a short Retry-After must not be asked again
// for the same item on every step, and must not stop the other work.
func TestShortRateLimitDoesNotStarveOtherWork(t *testing.T) {
	for _, path := range []string{"/v1/me/following", "/v1/artists/a1/albums"} {
		t.Run(path, func(t *testing.T) {
			e := newEnv(t)
			u1, u2 := e.user("u1", allScopes), e.user("u2", allScopes)
			// u1's follow list is read first (lower id or never synced).
			e.f.follows[u1.AccessToken] = []string{"a1", "a2"}
			e.f.follows[u2.AccessToken] = []string{"a1", "a2"}
			if path == "/v1/me/following" {
				// every follow list fails, the artists are known already
				e.drain()
				e.f.take()
				e.now = e.now.Add(25 * 3600e9)
			}
			e.f.retryAfter = map[string]string{path: "1"}
			for range 10 { // 5 minutes
				if _, err := e.s.Step(ctx); err != nil {
					t.Log(err)
				}
				e.now = e.now.Add(30e9)
			}
			calls := e.f.take()
			asked := 0
			for _, c := range calls {
				if strings.HasPrefix(c, path) {
					asked++
				}
			}
			// one item tried (6 requests), the follow lists of two users at most
			if asked > 12 {
				t.Errorf("%d requests to the throttled route: %v", asked, calls)
			}
			other := func(c string) bool { return strings.HasPrefix(c, "/v1/artists/a2/albums") }
			if !slices.ContainsFunc(calls, other) {
				t.Errorf("the other artist was never read: %v", calls)
			}
		})
	}
}
