package httpapi

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

// Opening the page of an unknown song asks Spotify, which spends the quota of
// the whole app: not for things that are no id, and only so often.
func TestOnDemandLookupsAreLimited(t *testing.T) {
	e, _, calls := accessEnv(t)
	for _, path := range []string{"/api/track/not%20an%20id", "/api/track/" + strings.Repeat("a", 40) + "/stats", "/api/artist/a-b/rank"} {
		if resp, body := get(t, e.srv.URL+path, true); resp.StatusCode != 404 {
			t.Errorf("%s: %d %s", path, resp.StatusCode, body)
		}
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("%d Spotify requests for things that are no id", n)
	}
	for i := range lookupBurst + 20 {
		resp, _ := get(t, e.srv.URL+fmt.Sprintf("/api/track/madeup%d", i), true)
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("lookup %d: %d", i, resp.StatusCode)
		}
		io.Copy(io.Discard, resp.Body)
	}
	if n := calls.Load(); n == 0 || n > lookupBurst+2 {
		t.Fatalf("%d Spotify requests, want about %d", n, lookupBurst)
	}
}
