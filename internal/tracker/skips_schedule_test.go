package tracker

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// A simulation of days of listening, to judge a polling schedule by what the
// skip tracker gets out of it. When songs are skipped follows the published
// figures: 24 % within 5 s, 29 % within 10 s, 35 % within 30 s, 49 % before
// the end (musicmachinery.com/2014/05/02/the-skip; Montecchio et al., PLOS ONE
// 2020, report the 5 s and the roughly-half figures again).

type simPlay struct {
	id           string
	start        time.Duration // from the start of the simulation
	dur          time.Duration
	heard        time.Duration // of the song
	pauseAt      time.Duration // position of a pause
	pause        time.Duration
	sessionStart bool
}

func (p simPlay) end() time.Duration { return p.start + p.heard + p.pause }

// skipped is the tracker's own definition, applied to what really happened.
func (p simPlay) skipped() bool {
	return float64(p.heard) < skipMaxRatio*float64(p.dur) && p.dur-p.heard > skipMinRemaining
}

// simDays builds days of four 2 h sessions.
func simDays(rng *rand.Rand, days int) []simPlay {
	between := func(a, b time.Duration) time.Duration { return a + time.Duration(rng.Int64N(int64(b-a)+1)) }
	var out []simPlay
	n := 0
	for day := range days {
		for session := range 4 {
			now := time.Duration(day)*24*time.Hour + time.Duration(8+session*4)*time.Hour + between(0, time.Hour)
			stop := now + 2*time.Hour
			first := true
			for now < stop {
				n++
				p := simPlay{id: fmt.Sprint("t", n), start: now, sessionStart: first}
				p.dur = between(150*time.Second, 300*time.Second)
				if rng.Float64() < 0.08 {
					p.dur = between(60*time.Second, 120*time.Second)
				}
				switch r := rng.Float64(); {
				case r < 0.2414:
					p.heard = between(time.Second, 5*time.Second)
				case r < 0.2897:
					p.heard = between(5*time.Second, 10*time.Second)
				case r < 0.3505:
					p.heard = between(10*time.Second, 30*time.Second)
				case r < 0.4860:
					p.heard = between(30*time.Second, p.dur-time.Second)
				default:
					p.heard = p.dur
				}
				if p.heard > 20*time.Second && rng.Float64() < 0.05 {
					p.pauseAt, p.pause = between(10*time.Second, p.heard-5*time.Second), between(10*time.Second, 5*time.Minute)
				}
				out = append(out, p)
				now = p.end()
				first = false
				if p.heard == p.dur && rng.Float64() < 0.03 { // repeat one
					again := simPlay{id: p.id, start: now, dur: p.dur, heard: p.dur}
					out = append(out, again)
					now = again.end()
				}
			}
		}
	}
	return out
}

// simState is what GET /me/player answers at time at.
func simState(plays []simPlay, i *int, at time.Duration) *spotify.PlaybackState {
	for *i+1 < len(plays) && plays[*i+1].start <= at {
		*i++
	}
	p := plays[*i]
	if at < p.start {
		return nil
	}
	pos, playing := at-p.start, true
	if p.pause > 0 && pos > p.pauseAt {
		if pos < p.pauseAt+p.pause {
			pos, playing = p.pauseAt, false
		} else {
			pos -= p.pause
		}
	}
	if pos >= p.heard {
		// the session ended: paused at the last position for a while, then gone
		if at-p.end() > 5*time.Minute {
			return nil
		}
		pos, playing = p.heard, false
	}
	return state(p.id, int(p.dur.Milliseconds()), int(pos.Milliseconds()), playing)
}

type simResult struct {
	requests                      int
	plays, seen                   int
	skips, found, falseSkips      int
	heardErr                      float64 // mean error of the heard time, seconds
	quickSkips, quickFound        int     // skipped within 10 s
	firstOfSession, firstRecorded int
}

// simulate polls the plays, waiting delay after each answer plus what the
// ticker and the request add.
func simulate(plays []simPlay, days int, delay func(s *skipState, st *spotify.PlaybackState) time.Duration) simResult {
	const base = 10 * time.Second
	jitter := rand.New(rand.NewPCG(7, 7))
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	s := &skipState{}
	var r simResult
	var events []PlaybackEvent
	i := 0
	for at := time.Duration(0); at < time.Duration(days)*24*time.Hour; {
		st := simState(plays, &i, at)
		r.requests++
		events = append(events, s.observe(t0.Add(at), st, base)...)
		at += delay(s, st) + 100*time.Millisecond + time.Duration(jitter.Int64N(int64(time.Second)))
	}
	used := make([]bool, len(events))
	var errSum float64
	for _, p := range plays {
		r.plays++
		if p.skipped() {
			r.skips++
			if p.heard <= 10*time.Second {
				r.quickSkips++
			}
		}
		if p.sessionStart {
			r.firstOfSession++
		}
		for k, e := range events {
			if used[k] || e.TrackID != p.id || (e.StartedAt.Sub(t0)-p.start).Abs() > time.Minute+p.pause {
				continue
			}
			used[k] = true
			r.seen++
			errSum += math.Abs(float64(e.ProgressMs)/1000 - p.heard.Seconds())
			if p.sessionStart {
				r.firstRecorded++
			}
			if e.Skipped && p.skipped() {
				r.found++
				if p.heard <= 10*time.Second {
					r.quickFound++
				}
			}
			if e.Skipped && !p.skipped() {
				r.falseSkips++
			}
			break
		}
	}
	r.heardErr = errSum / float64(max(r.seen, 1))
	return r
}

func (r simResult) String() string {
	pct := func(a, b int) float64 { return 100 * float64(a) / float64(max(b, 1)) }
	return fmt.Sprintf("requests/day %.0f, plays recorded %.1f%%, skips found %.1f%% (within 10 s: %.1f%%), "+
		"false skips %d of %d plays, heard time off by %.1f s, first song of a session recorded %.1f%%",
		float64(r.requests)/simDaysCount, pct(r.seen, r.plays), pct(r.found, r.skips), pct(r.quickFound, r.quickSkips),
		r.falseSkips, r.plays, r.heardErr, pct(r.firstRecorded, r.firstOfSession))
}

const simDaysCount = 60

// fixedDelay is the schedule of v2.0.2: 10 s while playing, else a minute.
func fixedDelay(_ *skipState, st *spotify.PlaybackState) time.Duration {
	if st != nil && st.IsPlaying {
		return 10 * time.Second
	}
	return time.Minute
}

func TestSkipPollSchedule(t *testing.T) {
	plays := simDays(rand.New(rand.NewPCG(1, 2)), simDaysCount)
	fixed := simulate(plays, simDaysCount, fixedDelay)
	sparse := simulate(plays, simDaysCount, func(s *skipState, st *spotify.PlaybackState) time.Duration {
		return s.nextPoll(st, 10*time.Second)
	})
	t.Log("every 10 s:", fixed)
	t.Log("adaptive:  ", sparse)
	// far fewer requests, and nothing the tracker learns gets worse
	if sparse.requests > fixed.requests*65/100 {
		t.Errorf("too many requests: %d of %d", sparse.requests, fixed.requests)
	}
	if sparse.falseSkips > fixed.falseSkips {
		t.Errorf("songs wrongly marked as skipped: %d, before %d", sparse.falseSkips, fixed.falseSkips)
	}
	if sparse.seen < fixed.seen || sparse.found < fixed.found || sparse.quickFound < fixed.quickFound {
		t.Errorf("less recorded: %d plays, %d skips, %d quick ones, before %d, %d, %d",
			sparse.seen, sparse.found, sparse.quickFound, fixed.seen, fixed.found, fixed.quickFound)
	}
	if sparse.firstRecorded < fixed.firstRecorded*97/100 {
		t.Errorf("first song of a session: %d, before %d", sparse.firstRecorded, fixed.firstRecorded)
	}
	if sparse.heardErr > fixed.heardErr+0.5 {
		t.Errorf("heard time off by %.1f s, before %.1f", sparse.heardErr, fixed.heardErr)
	}
}
