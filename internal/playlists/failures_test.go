package playlists

import (
	"net/http"
	"testing"
)

// A failing backup is recorded for the notifications until one works again.
func TestBackupFailuresAreRecorded(t *testing.T) {
	s, f, u := setup(t)
	failing := func() bool {
		var n int
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM job_failures WHERE job = 'backup' AND user_id = $1`, u.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}
	run := func() {
		if !s.lock(u.ID) {
			t.Fatal("locked")
		}
		s.runUser(ctx, u)
	}
	f.fail = func(w http.ResponseWriter, _ *http.Request) bool { quotaError(w); return true }
	run()
	if failing() {
		t.Error("a used up quota is its own problem")
	}

	s, f, u = setup(t)
	f.fail = func(w http.ResponseWriter, _ *http.Request) bool { w.WriteHeader(http.StatusForbidden); return true }
	run()
	if !failing() {
		t.Error("failure not recorded")
	}
	f.fail = nil
	run()
	if failing() {
		t.Error("failure not cleared")
	}
}
