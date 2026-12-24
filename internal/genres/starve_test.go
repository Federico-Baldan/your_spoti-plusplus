package genres_test

import (
	"context"
	"testing"
	"time"
)

// steps runs the worker for d, one step every minute.
func (e *setup) steps(d time.Duration) {
	e.t.Helper()
	for range int(d / time.Minute) {
		e.now = e.now.Add(time.Minute)
		_, _ = e.s.Step(context.Background())
	}
}

// One artist whose answer always fails must not keep new artists from being
// looked up.
func TestAFailingArtistDoesNotStarveNewOnes(t *testing.T) {
	e := newSetup(t)
	e.mb.relations[sid("bad")] = mbidA
	e.mb.broken = "/artist/" + mbidA
	e.play(sid("bad"), 1, false)
	e.steps(10 * time.Minute)
	e.mb.relations[sid("new")] = mbidB
	e.mb.genres[mbidB] = `[{"name":"rock","count":3}]`
	e.play(sid("new"), 1, false)
	e.steps(3 * time.Hour)
	if got := e.text(`SELECT status FROM artist_genre_lookups WHERE artist_id = $1`, sid("new")); got != "done" {
		t.Fatalf("the new artist: %q after %d requests", got, e.mb.count())
	}
}

// A refused batch is no answer about its artists: they are asked again soon,
// and the artists after them are not held up.
func TestARefusedBatchIsNoMiss(t *testing.T) {
	e := newSetup(t)
	e.mb.bad = sid("bad")
	e.mb.relations[sid("good")] = mbidA
	e.mb.relations[sid("last")] = mbidB
	e.mb.genres[mbidA] = `[{"name":"rock","count":3}]`
	e.mb.genres[mbidB] = `[{"name":"pop","count":3}]`
	e.play(sid("bad"), 3, false)
	e.play(sid("good"), 2, false)
	for i := range 48 { // the first batch of 50 is full
		e.play(sid("x"+string(rune('A'+i%26))+string(rune('A'+i/26))), 2, false)
	}
	e.play(sid("last"), 1, false)
	e.steps(30 * time.Minute)
	if got := e.text(`SELECT status FROM artist_genre_lookups WHERE artist_id = $1`, sid("last")); got != "done" {
		t.Fatalf("the artist after the refused batch: %q", got)
	}
	e.mb.mu.Lock()
	e.mb.bad = ""
	e.mb.mu.Unlock()
	e.steps(8 * time.Hour)
	if got := e.text(`SELECT status FROM artist_genre_lookups WHERE artist_id = $1`, sid("good")); got != "done" {
		t.Fatalf("the artist of the refused batch: %q", got)
	}
}
