package playlists

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

// failNth makes the n-th request with method and path suffix (1 = first, and
// every later one when forever) fail with status. With applied the fake still
// performs the write first: Spotify applied it but answers with an error.
func failNth(f *fakeSpotify, method, suffix string, n int, forever bool, status int, applied bool) {
	seen := 0
	var fail func(w http.ResponseWriter, r *http.Request) bool
	fail = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method != method || !strings.HasSuffix(r.URL.Path, suffix) {
			return false
		}
		seen++
		if seen < n || (!forever && seen > n) {
			return false
		}
		if applied {
			f.fail = nil // run the handler itself, without failure
			f.mu.Unlock()
			f.ServeHTTP(httptest.NewRecorder(), r)
			f.mu.Lock()
			f.fail = fail
		}
		w.WriteHeader(status)
		io.WriteString(w, `{"error":{"message":"injected"}}`)
		return true
	}
	f.fail = fail
}

func list(f *fakeSpotify, id string) string { return strings.Join(f.lists[id].tracks, ",") }

func setList(f *fakeSpotify, ids ...string) { f.lists["mine"].tracks = ids }

func actions(t *testing.T, s *Service, u *db.User) []Action {
	t.Helper()
	a, err := s.Actions(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// ---------- C1: dedupe must not lose the track ----------

func TestDedupeFailedReAddCanBeUndone(t *testing.T) {
	s, f, u := setup(t)
	setList(f, "a", "b", "a", "c")
	failNth(f, "POST", "/items", 1, true, 403, false)
	if _, err := s.Dedupe(ctx, u, "mine", []string{"a"}); err == nil {
		t.Fatal("error expected")
	}
	acts := actions(t, s, u)
	if len(acts) != 1 || !acts[0].Incomplete {
		t.Fatalf("the lost track must be recorded: %+v", acts)
	}
	f.fail = nil
	if _, err := s.Undo(ctx, u, acts[0].ID); err != nil || list(f, "mine") != "a,b,a,c" {
		t.Fatalf("undo: %v %s", err, list(f, "mine"))
	}
}

func TestDedupeRetriesTheReAddOnce(t *testing.T) {
	for name, applied := range map[string]bool{"rejected": false, "applied although answered 502": true} {
		t.Run(name, func(t *testing.T) {
			s, f, u := setup(t)
			setList(f, "a", "b", "a", "c")
			failNth(f, "POST", "/items", 1, false, 502, applied)
			n, err := s.Dedupe(ctx, u, "mine", []string{"a"})
			if err != nil || n != 1 || list(f, "mine") != "a,b,c" {
				t.Fatalf("%d %v %s", n, err, list(f, "mine"))
			}
			if acts := actions(t, s, u); len(acts) != 0 {
				t.Fatalf("a successful dedupe leaves no action: %+v", acts)
			}
		})
	}
}

// ---------- C2: partial removal must leave an undo record ----------

func TestPartialRemovalKeepsAnUndoRecord(t *testing.T) {
	s, f, u := setup(t)
	all := slices.Clone(f.liked) // 60 songs: two DELETE chunks of 40
	failNth(f, "DELETE", "/me/library", 2, true, 403, false)
	if _, err := s.Apply(ctx, u, LikedID, all, nil); err == nil {
		t.Fatal("error expected")
	}
	if len(f.liked) != 20 {
		t.Fatalf("liked %d", len(f.liked))
	}
	acts := actions(t, s, u)
	if len(acts) != 1 || len(acts[0].Tracks) != 40 {
		t.Fatalf("record of the 40 removed songs expected: %d actions", len(acts))
	}
	f.fail = nil
	if n, err := s.Undo(ctx, u, acts[0].ID); err != nil || n != 40 || len(f.liked) != 60 {
		t.Fatalf("undo %d %v, liked %d", n, err, len(f.liked))
	}
}

// The second chunk was applied although Spotify answered with an error: undo
// restores it too, and nothing is added twice.
func TestAmbiguousRemovalIsCheckedOnUndo(t *testing.T) {
	s, f, u := setup(t)
	all := slices.Clone(f.liked)
	failNth(f, "DELETE", "/me/library", 2, true, 502, true)
	if _, err := s.Apply(ctx, u, LikedID, all, nil); err == nil {
		t.Fatal("error expected")
	}
	acts := actions(t, s, u)
	if len(acts) != 1 || len(acts[0].Tracks) != 60 || !acts[0].Incomplete {
		t.Fatalf("%+v", len(acts))
	}
	f.fail = nil
	if _, err := s.Undo(ctx, u, acts[0].ID); err != nil || len(f.liked) != 60 {
		t.Fatalf("undo %v, liked %d", err, len(f.liked))
	}
}

func TestRejectedRemovalLeavesNoRecord(t *testing.T) {
	s, f, u := setup(t)
	failNth(f, "DELETE", "/items", 1, true, 403, false)
	if _, err := s.Apply(ctx, u, "mine", []string{"c"}, nil); err == nil {
		t.Fatal("error expected")
	}
	if acts := actions(t, s, u); len(acts) != 0 {
		t.Fatalf("nothing changed, no action expected: %+v", acts)
	}
}

// A proxy or browser giving up must not stop a removal half way.
func TestApplyFinishesWhenTheRequestIsCancelled(t *testing.T) {
	s, f, u := setup(t)
	all := slices.Clone(f.liked)
	cctx, cancel := context.WithCancel(ctx)
	f.fail = func(_ http.ResponseWriter, r *http.Request) bool {
		if r.Method == "DELETE" {
			cancel()
		}
		return false
	}
	res, err := s.Apply(cctx, u, LikedID, all, nil)
	if err != nil || res.Removed != 60 || len(f.liked) != 0 {
		t.Fatalf("%+v %v liked %d", res, err, len(f.liked))
	}
}

// ---------- C4: positions count local files and other entries ----------

func TestPositionsCountLocalFiles(t *testing.T) {
	s, f, u := setup(t)
	setList(f, "local:1", "a", "x", "a")
	if _, err := s.Dedupe(ctx, u, "mine", []string{"a"}); err != nil || list(f, "mine") != "local:1,a,x" {
		t.Fatalf("dedupe: %v %s", err, list(f, "mine"))
	}
	setList(f, "local:1", "b", "local:2", "a", "x")
	res, err := s.Apply(ctx, u, "mine", []string{"a"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(ctx, u, res.ActionID); err != nil || list(f, "mine") != "local:1,b,local:2,a,x" {
		t.Fatalf("undo: %v %s", err, list(f, "mine"))
	}
}

// Two tracks with duplicates: handling the first one shifts the second.
func TestDedupeTwoTracksWithLocalFiles(t *testing.T) {
	s, f, u := setup(t)
	setList(f, "local:1", "b", "a", "b", "local:2", "a", "x")
	if n, err := s.Dedupe(ctx, u, "mine", []string{"a", "b"}); err != nil || n != 2 || list(f, "mine") != "local:1,b,a,local:2,x" {
		t.Fatalf("dedupe: %d %v %s", n, err, list(f, "mine"))
	}
}

// ---------- C5: undo can be repeated after a failure ----------

func TestRepeatedUndoDoesNotDuplicate(t *testing.T) {
	for name, applied := range map[string]bool{"rejected": false, "applied although answered 502": true} {
		t.Run(name, func(t *testing.T) {
			s, f, u := setup(t)
			setList(f, "a", "b", "c", "d")
			res, err := s.Apply(ctx, u, "mine", []string{"a", "c"}, &Archive{CreateName: "Ablage"})
			if err != nil {
				t.Fatal(err)
			}
			failNth(f, "POST", "/playlists/mine/items", 2, false, 502, applied)
			if _, err := s.Undo(ctx, u, res.ActionID); err == nil {
				t.Fatal("error expected")
			}
			if n, err := s.Undo(ctx, u, res.ActionID); err != nil || list(f, "mine") != "a,b,c,d" {
				t.Fatalf("second undo: %d %v %s", n, err, list(f, "mine"))
			}
			if got := list(f, res.Archive.ID); got != "" {
				t.Fatalf("archive %s", got)
			}
		})
	}
}

func TestConcurrentUndo(t *testing.T) {
	s, f, u := setup(t)
	res, err := s.Apply(ctx, u, "mine", []string{"c"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	f.fail = func(_ http.ResponseWriter, r *http.Request) bool {
		if r.Method == "POST" {
			close(entered)
			<-release
		}
		return false
	}
	first := make(chan error, 1)
	go func() {
		_, err := s.Undo(ctx, u, res.ActionID)
		first <- err
	}()
	<-entered
	_, err = s.Undo(ctx, u, res.ActionID)
	close(release)
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("second undo while the first runs: %v", err)
	}
	if err := <-first; err != nil || list(f, "mine") != "a,b,a,c,d,b" {
		t.Fatalf("first undo: %v %s", err, list(f, "mine"))
	}
}
