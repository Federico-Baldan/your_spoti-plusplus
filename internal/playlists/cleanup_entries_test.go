package playlists

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

// Spotify removes by URI: every copy of a song goes. Removing selected rows
// must never remove a copy the user did not select.

func rows(copies int, id string, positions ...int) []Entry {
	out := make([]Entry, len(positions))
	for i, p := range positions {
		out[i] = Entry{ID: id, Position: p, Copies: copies}
	}
	return out
}

func TestApplyByIDNeverRemovesOtherCopies(t *testing.T) {
	s, f, u := setup(t)
	before := list(f, "mine") // a,b,a,c,d,b
	_, err := s.Apply(ctx, u, "mine", []string{"a"}, &Archive{CreateName: "Ablage"})
	if !errors.Is(err, ErrChanged) || list(f, "mine") != before {
		t.Fatalf("one id, two entries must be refused: %v, list %s", err, list(f, "mine"))
	}
	if f.created != 0 || len(actions(t, s, u)) != 0 {
		t.Fatalf("a refused request writes nothing: %d playlists created", f.created)
	}
}

func TestApplyEntriesKeepsUnselectedCopies(t *testing.T) {
	for _, c := range []struct {
		name, list string
		sel        []Entry
		want       string
	}{
		{"second of two", "a,b,a,c", rows(2, "a", 2), "a,b,c"},
		{"first of two", "a,b,a,c", rows(2, "a", 0), "b,a,c"},
		{"middle of three", "a,b,a,c,a", rows(3, "a", 2), "a,b,c,a"},
		{"two of three", "a,b,a,c,a", rows(3, "a", 0, 4), "b,a,c"},
		{"neighbours", "a,a,b", rows(2, "a", 0), "a,b"},
		// positions of the list count tracks only; Spotify counts every entry
		{"local files before", "local:1,a,local:2,b,a", rows(2, "a", 2), "local:1,a,local:2,b"},
		{"with a unique song", "a,b,a,c,d", append(rows(2, "a", 0), rows(1, "c", 3)...), "b,a,d"},
		{"two duplicated songs", "a,b,a,b,c", append(rows(2, "a", 0), rows(2, "b", 3)...), "b,a,c"},
		{"every copy", "a,b,a,c", rows(2, "a", 0, 2), "b,c"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, f, u := setup(t)
			setList(f, strings.Split(c.list, ",")...)
			res, err := s.ApplyEntries(ctx, u, "mine", c.sel, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := list(f, "mine"); got != c.want || res.Removed != len(c.sel) {
				t.Fatalf("list %s (want %s), removed %d (want %d)", got, c.want, res.Removed, len(c.sel))
			}
			if _, err := s.Undo(ctx, u, res.ActionID); err != nil || list(f, "mine") != c.list {
				t.Fatalf("undo: %v, list %s (want %s)", err, list(f, "mine"), c.list)
			}
		})
	}
}

func TestApplyEntriesArchivesAndKeepsTheOtherCopy(t *testing.T) {
	s, f, u := setup(t)
	setList(f, "a", "b", "a")
	res, err := s.ApplyEntries(ctx, u, "mine", rows(2, "a", 2), &Archive{CreateName: "Ablage"})
	if err != nil || list(f, "mine") != "a,b" || list(f, res.Archive.ID) != "a" {
		t.Fatalf("%v %s", err, list(f, "mine"))
	}
	if _, err := s.Undo(ctx, u, res.ActionID); err != nil || list(f, "mine") != "a,b,a" || list(f, res.Archive.ID) != "" {
		t.Fatalf("undo: %v %s", err, list(f, "mine"))
	}
}

// Two stored ids that relink to the same playable id are two different
// entries although the page shows the same track id for both.
func TestApplyEntriesRelinkedPair(t *testing.T) {
	for _, source := range []string{"mine", LikedID} {
		t.Run(source, func(t *testing.T) {
			s, f, u := setup(t)
			f.relinked = map[string]string{"old": "new"}
			setList(f, "x", "old", "new")
			f.liked = []string{"x", "old", "new"}
			get := func() string {
				if source == LikedID {
					return strings.Join(f.liked, ",")
				}
				return list(f, "mine")
			}
			if _, err := s.Apply(ctx, u, source, []string{"new"}, nil); !errors.Is(err, ErrChanged) {
				t.Fatalf("by id: %v, %s", err, get())
			}
			res, err := s.ApplyEntries(ctx, u, source, rows(2, "new", 1), nil)
			if err != nil || get() != "x,new" || res.Removed != 1 {
				t.Fatalf("%v %s", err, get())
			}
		})
	}
}

// The list on the page is outdated: refuse when that could change which copy
// goes, or how many.
func TestApplyEntriesRefusesAChangedList(t *testing.T) {
	for _, c := range []struct {
		name, now string
		sel       []Entry // made from the list a,b,a
	}{
		{"the selected copy was removed", "a,b", rows(2, "a", 2)},
		{"songs moved", "x,a,b,a", rows(2, "a", 2)},
		{"a copy was added", "a,b,a,a", rows(2, "a", 2)},
		{"a copy of a fully selected song was added", "a,b,a,a", rows(2, "a", 0, 2)},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, f, u := setup(t)
			setList(f, strings.Split(c.now, ",")...)
			_, err := s.ApplyEntries(ctx, u, "mine", c.sel, &Archive{CreateName: "Ablage"})
			if !errors.Is(err, ErrChanged) || list(f, "mine") != c.now || f.created != 0 {
				t.Fatalf("%v %s", err, list(f, "mine"))
			}
		})
	}
	// every copy selected and nothing else in question: positions do not matter
	s, f, u := setup(t)
	setList(f, "x", "c", "a")
	if _, err := s.ApplyEntries(ctx, u, "mine", rows(1, "c", 0), nil); err != nil || list(f, "mine") != "x,a" {
		t.Fatalf("%v %s", err, list(f, "mine"))
	}
}

func TestPartialRemovalFailures(t *testing.T) {
	const orig = "a,b,a,c,a"
	for _, c := range []struct {
		name    string
		method  string
		n       int
		forever bool
		status  int
		applied bool
		wantErr bool
		after   string // list after Apply ("" = not checked)
	}{
		{"removal rejected", "DELETE", 1, true, 403, false, true, orig},
		{"removal applied but answered 502", "DELETE", 1, true, 502, true, false, "a,b,c,a"},
		{"add rejected", "POST", 1, true, 403, false, true, "b,c"},
		{"second add rejected", "POST", 2, true, 403, false, true, "a,b,c"},
		{"add fails once", "POST", 1, false, 502, false, false, "a,b,c,a"},
		{"add applied but answered 502", "POST", 1, false, 502, true, false, "a,b,c,a"},
		{"second add applied but answered 502", "POST", 2, false, 502, true, false, "a,b,c,a"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, f, u := setup(t)
			setList(f, strings.Split(orig, ",")...)
			failNth(f, c.method, "/playlists/mine/items", c.n, c.forever, c.status, c.applied)
			res, err := s.ApplyEntries(ctx, u, "mine", rows(3, "a", 2), nil) // the middle copy
			if (err != nil) != c.wantErr {
				t.Fatalf("apply: %v", err)
			}
			if got := list(f, "mine"); got != c.after {
				t.Fatalf("list %s, want %s", got, c.after)
			}
			acts := actions(t, s, u)
			if c.after == orig {
				if len(acts) != 0 {
					t.Fatalf("nothing changed, no action expected: %+v", acts)
				}
				return
			}
			if len(acts) != 1 || acts[0].Incomplete != c.wantErr || (err == nil && res.Removed != 1) {
				t.Fatalf("action %+v", acts)
			}
			f.fail = nil
			if _, err := s.Undo(ctx, u, acts[0].ID); err != nil || list(f, "mine") != orig {
				t.Fatalf("undo: %v %s", err, list(f, "mine"))
			}
		})
	}
}

// A second duplicated song fails after the first one and a unique song were
// done: undo brings back the whole list.
func TestPartialRemovalFailsAfterEarlierRemovals(t *testing.T) {
	const orig = "a,b,c,a,b,d"
	sel := append(append(rows(2, "a", 3), rows(2, "b", 4)...), rows(1, "c", 2)...)
	for _, method := range []string{"DELETE", "POST"} {
		t.Run(method, func(t *testing.T) {
			s, f, u := setup(t)
			setList(f, strings.Split(orig, ",")...)
			n := 2
			if method == "DELETE" {
				n = 3 // unique songs, then one request per duplicated song
			}
			failNth(f, method, "/playlists/mine/items", n, true, 403, false)
			if _, err := s.ApplyEntries(ctx, u, "mine", sel, nil); err == nil {
				t.Fatal("error expected")
			}
			acts := actions(t, s, u)
			if len(acts) != 1 || !acts[0].Incomplete {
				t.Fatalf("%+v", acts)
			}
			f.fail = nil
			if _, err := s.Undo(ctx, u, acts[0].ID); err != nil || list(f, "mine") != orig {
				t.Fatalf("undo: %v %s", err, list(f, "mine"))
			}
		})
	}
}

// Undo of a partial removal: the kept copy sits where the removed one was, so
// an uncertain add must be judged by the number of copies, not by the position.
func TestUndoBesideTheKeptCopy(t *testing.T) {
	for name, applied := range map[string]bool{"not applied": false, "applied": true} {
		t.Run(name, func(t *testing.T) {
			s, f, u := setup(t)
			setList(f, "a", "a", "b")
			res, err := s.ApplyEntries(ctx, u, "mine", rows(2, "a", 0), nil)
			if err != nil || list(f, "mine") != "a,b" {
				t.Fatalf("%v %s", err, list(f, "mine"))
			}
			failNth(f, "POST", "/playlists/mine/items", 1, false, 502, applied)
			if _, err := s.Undo(ctx, u, res.ActionID); err == nil {
				t.Fatal("error expected")
			}
			if _, err := s.Undo(ctx, u, res.ActionID); err != nil || list(f, "mine") != "a,a,b" {
				t.Fatalf("second undo: %v %s", err, list(f, "mine"))
			}
		})
	}
}

// A closed tab cancels the request after Spotify accepted the removal: the
// copy that was not selected is still added back.
func TestPartialRemovalFinishesWhenTheRequestIsCancelled(t *testing.T) {
	for _, c := range []struct {
		name string
		run  func(ctx context.Context, s *Service, u *db.User) error
		want string
	}{
		{"remove only", func(ctx context.Context, s *Service, u *db.User) error {
			_, err := s.ApplyEntries(ctx, u, "mine", rows(3, "a", 2), nil)
			return err
		}, "a,b,c,a"},
		{"remove duplicates", func(ctx context.Context, s *Service, u *db.User) error {
			_, err := s.Dedupe(ctx, u, "mine", []string{"a"})
			return err
		}, "a,b,c"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, f, u := setup(t)
			setList(f, "a", "b", "a", "c", "a")
			req, cancel := context.WithCancel(ctx)
			defer cancel()
			f.fail = func(w http.ResponseWriter, r *http.Request) bool {
				if r.Method == http.MethodDelete {
					cancel()
					time.Sleep(50 * time.Millisecond) // the client must not see the answer first
				}
				return false
			}
			if err := c.run(req, s, u); err != nil || list(f, "mine") != c.want {
				t.Fatalf("err %v, list %s, want %s", err, list(f, "mine"), c.want)
			}
		})
	}
}
