package tracker

import (
	"testing"
	"time"
)

// Paused near the end, then resumed and played out between two polls: the next
// song is no skip. When the rest did not fit in the gap, it is one.
func TestSkipStateTrackChangeAfterPause(t *testing.T) {
	iv := 10 * time.Second
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		gap     time.Duration
		reason  string
		skipped bool
	}{
		"the rest fits in the gap": {time.Minute, "interrupted", false},
		"skipped from the pause":   {20 * time.Second, "track_change", true},
	} {
		t.Run(name, func(t *testing.T) {
			s := &skipState{}
			s.observe(t0, state("a", 200_000, 140_000, true), iv)
			s.observe(t0.Add(iv), state("a", 200_000, 150_000, false), iv)
			ev := s.observe(t0.Add(iv+c.gap), state("b", 180_000, 1_000, true), iv)
			if len(ev) != 1 || ev[0].EndReason != c.reason || ev[0].Skipped != c.skipped {
				t.Fatalf("%+v", ev)
			}
		})
	}
}

// After a long gap without an answer (429 block, network outage, suspend,
// nothing playing) the song may have run to its end: that is no skip.
func TestSkipStateTrackChangeAfterGap(t *testing.T) {
	iv := 10 * time.Second
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		gap     time.Duration
		reason  string
		skipped bool
	}{
		"next poll":                   {iv, "track_change", true},
		"a few missed polls":          {2 * time.Minute, "track_change", true},
		"the song could have ended":   {4 * time.Minute, "interrupted", false},
		"twenty minutes without data": {20 * time.Minute, "interrupted", false},
	} {
		t.Run(name, func(t *testing.T) {
			s := &skipState{}
			s.observe(t0, state("a", 200_000, 10_000, true), iv)
			if c.gap > iv {
				s.observe(t0.Add(iv), nil, iv) // nothing playing does not end it yet
			}
			ev := s.observe(t0.Add(c.gap), state("b", 180_000, 1_000, true), iv)
			if len(ev) != 1 || ev[0].EndReason != c.reason || ev[0].Skipped != c.skipped {
				t.Fatalf("%+v", ev)
			}
			if c.reason == "interrupted" && (ev[0].ProgressMs != 10_000 || !ev[0].EndedAt.Equal(t0)) {
				t.Fatalf("only what was seen counts: %d %v", ev[0].ProgressMs, ev[0].EndedAt)
			}
		})
	}
}
