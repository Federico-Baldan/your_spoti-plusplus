package playlists

import (
	"net/http"
	"testing"
)

// The overview says when the last run of the user did not succeed.
func TestOverviewTellsAFailedRun(t *testing.T) {
	s, f, u := setup(t)
	run := func() *Overview {
		t.Helper()
		if !s.lock(u.ID) {
			t.Fatal("running")
		}
		s.runUser(ctx, u)
		o, err := s.List(ctx, u)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	if run().Failed {
		t.Fatal("a good run")
	}
	f.fail = func(w http.ResponseWriter, _ *http.Request) bool {
		w.WriteHeader(http.StatusForbidden)
		return true
	}
	if !run().Failed {
		t.Fatal("a failed run")
	}
	f.fail = nil
	if run().Failed {
		t.Fatal("works again")
	}
}
