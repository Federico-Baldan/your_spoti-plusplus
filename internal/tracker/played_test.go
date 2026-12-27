package tracker

import (
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
)

// Finished songs ask for a read of recently-played, spaced out: the reads count
// against a daily quota.
func TestReadInSpacesReads(t *testing.T) {
	tr := New(nil, nil, nil, nil)
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	wait, ok := tr.readIn("u", now)
	if !ok || wait != playedDelay {
		t.Fatalf("first song: %v %v", wait, ok)
	}
	if _, ok := tr.readIn("u", now.Add(10*time.Second)); ok {
		t.Fatal("a read is waiting already")
	}
	// The next song ends one minute after that read.
	at := now.Add(playedDelay + time.Minute)
	if wait, ok := tr.readIn("u", at); !ok || wait != playedGap-time.Minute {
		t.Fatalf("too soon after the last read: %v %v", wait, ok)
	}
	if wait, ok := tr.readIn("u", now.Add(time.Hour)); !ok || wait != playedDelay {
		t.Fatalf("an hour later: %v %v", wait, ok)
	}
	if wait, ok := tr.readIn("other", now); !ok || wait != playedDelay {
		t.Fatalf("users are apart: %v %v", wait, ok)
	}
}

func TestHeardSong(t *testing.T) {
	for _, c := range []struct {
		events []PlaybackEvent
		want   bool
	}{
		{nil, false},
		{[]PlaybackEvent{{ItemType: "track", ProgressMs: 29_000}}, false},
		{[]PlaybackEvent{{ItemType: "episode", ProgressMs: 600_000}}, false},
		{[]PlaybackEvent{{ItemType: "track", ProgressMs: 5_000}, {ItemType: "track", ProgressMs: 30_000}}, true},
	} {
		if got := heardSong(c.events); got != c.want {
			t.Errorf("%+v: %v", c.events, got)
		}
	}
}

// A day of listening without a break, a song every 3 minutes: the reads asked
// for by songs and the periodic ones stay within the daily budget together.
func TestADayOfListeningStaysWithinTheBudget(t *testing.T) {
	tr := New(&config.Config{PollInterval: 10 * time.Minute}, nil, nil, nil)
	start := time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC)
	var waiting []time.Time
	reads := 0
	read := func(at time.Time) { reads++; tr.readAt("u", at) }
	for at := start; at.Before(start.Add(24 * time.Hour)); at = at.Add(30 * time.Second) {
		s := at.Sub(start)
		if s%(3*time.Minute) == 0 {
			if wait, ok := tr.readIn("u", at); ok {
				waiting = append(waiting, at.Add(wait))
			}
		}
		if len(waiting) > 0 && !waiting[0].After(at) {
			read(at)
			waiting = waiting[1:]
		}
		if s%(10*time.Minute) == 0 && tr.due("u", at) {
			read(at)
		}
	}
	if reads > 380 || reads < 140 {
		t.Errorf("%d reads of recently-played in a day", reads)
	}
}

// The quota of recently-played is one for all accounts: each is read less often.
func TestPeriodicReadsAreSharedByTheAccounts(t *testing.T) {
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	tr := New(&config.Config{PollInterval: 10 * time.Minute}, nil, nil, nil)
	tr.accounts = 3
	tr.readAt("u", now)
	if tr.due("u", now.Add(29*time.Minute)) || !tr.due("u", now.Add(30*time.Minute)) {
		t.Error("periodic read not spread over three accounts")
	}
}
