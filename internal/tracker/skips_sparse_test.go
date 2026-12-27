package tracker

import (
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// Polls further apart than the base interval: the progress of the song that
// follows tells when the one before it ended.
func TestSkipStateSparsePolls(t *testing.T) {
	const base = 10 * time.Second
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		dur, seen int // of song a at its last poll, ms
		gap       time.Duration
		next      *spotify.PlaybackState
		heard     int
		endedAt   time.Duration // after the last poll that showed a
		reason    string
		skipped   bool
	}{
		"ran to its end between two polls": {120_000, 90_000, 32 * time.Second,
			state("b", 180_000, 2_000, true), 120_000, 30 * time.Second, "track_change", false},
		"skipped between two polls": {200_000, 60_000, 30 * time.Second,
			state("b", 180_000, 5_000, true), 85_000, 25 * time.Second, "track_change", true},
		"next song paused at its start": {120_000, 90_000, 32 * time.Second,
			state("b", 180_000, 0, false), 120_000, 30 * time.Second, "track_change", false},
		"next song resumed midway, the rest fitted": {120_000, 90_000, 32 * time.Second,
			state("b", 3_600_000, 600_000, true), 120_000, 32 * time.Second, "track_change", false},
		"next song resumed midway, the rest did not fit": {200_000, 60_000, 30 * time.Second,
			state("b", 3_600_000, 600_000, true), 75_000, 30 * time.Second, "track_change", true},
		"restarted longer than 15 s ago": {200_000, 100_000, 30 * time.Second,
			state("a", 200_000, 25_000, true), 105_000, 5 * time.Second, "restart", false},
	} {
		t.Run(name, func(t *testing.T) {
			s := &skipState{}
			s.observe(t0, state("a", c.dur, c.seen, true), base)
			ev := s.observe(t0.Add(c.gap), c.next, base)
			if len(ev) != 1 {
				t.Fatalf("%+v", ev)
			}
			e := ev[0]
			if e.ProgressMs != c.heard || e.EndReason != c.reason || e.Skipped != c.skipped || !e.EndedAt.Equal(t0.Add(c.endedAt)) {
				t.Errorf("heard %d, %s, skipped %v, ended %v after the last poll; want %d, %s, %v, %v",
					e.ProgressMs, e.EndReason, e.Skipped, e.EndedAt.Sub(t0), c.heard, c.reason, c.skipped, c.endedAt)
			}
		})
	}
}

// Nothing playing answers in between do not stretch the playback beyond the
// wait planned when the song was last seen.
func TestSkipStateCapAfterNothingPlaying(t *testing.T) {
	const base = 10 * time.Second
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	s := &skipState{}
	s.observe(t0, state("a", 300_000, 5_000, true), base) // next poll planned in 10 s
	s.observe(t0.Add(base), nil, base)
	ev := s.observe(t0.Add(70*time.Second), state("b", 180_000, 1_000, true), base)
	if len(ev) != 1 || ev[0].ProgressMs != 15_000 || !ev[0].Skipped {
		t.Fatalf("%+v", ev)
	}
}

func TestSkipStateNextPoll(t *testing.T) {
	const base = 10 * time.Second
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		base time.Duration
		st   *spotify.PlaybackState
		want time.Duration
	}{
		"start of a song":           {base, state("a", 200_000, 5_000, true), base},
		"just before 30 s":          {base, state("a", 200_000, 29_000, true), base},
		"middle of a song":          {base, state("a", 200_000, 60_000, true), 30 * time.Second},
		"35 s before the end":       {base, state("a", 200_000, 165_000, true), 23 * time.Second},
		"the song ends in 20 s":     {base, state("a", 200_000, 180_000, true), base},
		"the song ends in 3 s":      {base, state("a", 200_000, 197_000, true), 5 * time.Second},
		"the song is ending":        {base, state("a", 200_000, 200_000, true), 3 * time.Second},
		"playing past the end":      {base, state("a", 180_000, 500_000, true), time.Minute},
		"seldom polls stay seldom":  {5 * time.Minute, state("a", 235_000, 35_000, true), 5 * time.Minute},
		"a song without a length":   {base, state("a", 0, 60_000, true), base},
		"a slower base":             {30 * time.Second, state("a", 200_000, 60_000, true), 30 * time.Second},
		"a faster base":             {5 * time.Second, state("a", 200_000, 60_000, true), 15 * time.Second},
		"a very slow base":          {time.Minute, state("a", 200_000, 60_000, true), time.Minute},
		"nothing playing":           {base, nil, time.Minute},
		"paused and nothing opened": {base, state("z", 200_000, 0, false), time.Minute},
		"a base above the idle one": {5 * time.Minute, nil, 5 * time.Minute},
	} {
		t.Run(name, func(t *testing.T) {
			s := &skipState{}
			s.observe(t0, c.st, c.base)
			if got := s.nextPoll(c.st, c.base); got != c.want {
				t.Errorf("next poll in %v, want %v", got, c.want)
			}
		})
	}
	t.Run("paused with a playback open", func(t *testing.T) {
		s := &skipState{}
		s.observe(t0, state("a", 200_000, 60_000, true), base)
		paused := state("a", 200_000, 70_000, false)
		s.observe(t0.Add(30*time.Second), paused, base)
		if got := s.nextPoll(paused, base); got != time.Minute {
			t.Errorf("next poll in %v", got)
		}
	})
	t.Run("nothing playing with a playback still open", func(t *testing.T) {
		s := &skipState{}
		s.observe(t0, state("a", 200_000, 60_000, true), base)
		s.observe(t0.Add(30*time.Second), nil, base)
		if got := s.nextPoll(nil, base); got != time.Minute {
			t.Errorf("next poll in %v", got)
		}
	})
}

// A song that had time to run out since the last answer is no skip, however
// short the planned wait was: a request failed, or Spotify answered "nothing
// playing" once.
func TestSkipStateLatePollSongRanOut(t *testing.T) {
	const base = 10 * time.Second
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	b := state("b", 200_000, 25_000, true)
	for name, c := range map[string]struct {
		polls map[time.Duration]*spotify.PlaybackState
		next  time.Duration
	}{
		"a failed request": {map[time.Duration]*spotify.PlaybackState{
			0: state("a", 250_000, 155_000, true), 30 * time.Second: state("a", 250_000, 185_000, true)}, 120 * time.Second},
		"one empty answer": {map[time.Duration]*spotify.PlaybackState{
			0: state("a", 250_000, 185_000, true), 30 * time.Second: nil}, 90 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			s := &skipState{}
			for _, at := range []time.Duration{0, 30 * time.Second} {
				s.observe(t0.Add(at), c.polls[at], base)
			}
			ev := s.observe(t0.Add(c.next), b, base)
			if len(ev) != 1 || ev[0].ProgressMs != 250_000 || ev[0].Skipped {
				t.Fatalf("%+v", ev)
			}
		})
	}
}
