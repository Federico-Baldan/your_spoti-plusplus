package tracker

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/metrics"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// Skip tracker: Spotify's recently-played only lists tracks played ≥ 30 s
// and never says how long they ran. The skip tracker polls the player state
// and records every playback of a track with the furthest position seen.

const (
	// A playback that ends by a track change with more than skipMinRemaining
	// left and less than skipMaxRatio of the track heard is a skip. A song
	// that crossfades into the next one leaves up to maxCrossfade unheard.
	skipMaxRatio     = 0.9
	skipMinRemaining = maxCrossfade + time.Second
	// Paused or nothing playing for this long ends the current playback.
	stopTimeout = 30 * time.Minute
	// Poll less often when nothing plays. Longer than this and the first song
	// after a break is often missed.
	idleInterval = time.Minute

	// Every request costs quota. Most skips happen in the first seconds of a
	// song, so only there the player is polled every SKIP_POLL_INTERVAL; later
	// sparseFactor times as far apart (at most sparseMax), and again around the
	// end of the song.
	earlyProgress = 30 * time.Second
	sparseFactor  = 3
	sparseMax     = 30 * time.Second
	endMargin     = 2 * time.Second
	// With crossfade the next song starts up to this long before the end.
	maxCrossfade = 12 * time.Second
	// The shortest wait, when the end of a song is near.
	minWait = 3 * time.Second

	// Spotify sometimes reports a position that does not move while the song
	// plays: two readings at least frozenApart apart, less than frozenStep on.
	frozenApart = 2500 * time.Millisecond
	frozenStep  = time.Second
)

// PlaybackEvent is one finished playback of a track or podcast episode.
type PlaybackEvent struct {
	TrackID        string
	ItemType       string // track, episode
	StartedAt      time.Time
	EndedAt        time.Time
	ProgressMs     int // furthest position heard (estimated at the end)
	DurationMs     int
	Skipped        bool
	EndReason      string // track_change, restart, stopped, interrupted (server stopped)
	StartReason    string // first, trackdone, after_skip, context_change, restart
	ContextType    string
	ContextURI     string
	Shuffle        bool
	RepeatState    string
	DeviceID       string
	DeviceName     string
	DeviceType     string
	VolumePercent  *int
	PrivateSession *bool
	PausedMs       int
	Polls          int
	StateStart     json.RawMessage // player state as Spotify sent it, first poll
	StateEnd       json.RawMessage // last poll
}

// skipState is the per-user state machine.
type skipState struct {
	cur        *PlaybackEvent
	last       *PlaybackEvent // last finished playback (start reason of the next one)
	lastSeen   time.Time      // last poll that showed cur
	lastPlay   time.Time      // last poll where cur was playing
	isPlaying  bool
	lastPollOK time.Time
	planned    time.Duration   // wait chosen at lastSeen
	read       *int            // position of cur at the last poll that had one
	frozen     bool            // that position did not move although playing
	unsaved    []PlaybackEvent // finished, but the database refused them
}

// maxUnsaved bounds what a long database outage keeps in memory.
const maxUnsaved = 200

// gapPolls is how many poll intervals may be missed beyond the rest of a song.
const gapPolls = 3

// startReason estimates why a playback started from the one before it.
func (s *skipState) startReason(now time.Time, contextURI string) string {
	p := s.last
	switch {
	case p == nil || now.Sub(p.EndedAt) > stopTimeout || p.EndReason == "stopped" || p.EndReason == "interrupted":
		return "first"
	case p.EndReason == "restart":
		return "restart"
	case p.ContextURI != contextURI:
		return "context_change"
	case p.Skipped:
		return "after_skip"
	}
	return "trackdone"
}

// observe processes one poll result (st == nil: nothing playing) at time now
// and returns finished playbacks.
func (s *skipState) observe(now time.Time, st *spotify.PlaybackState, pollInterval time.Duration) []PlaybackEvent {
	var out []PlaybackEvent
	var item *spotify.Track
	if st != nil && st.Item != nil && st.Item.ID != "" && st.CurrentlyPlayingType != "ad" {
		item = st.Item
	}

	if item == nil {
		// Nothing (or an episode/ad) playing: end the current playback after a while.
		if s.cur != nil && now.Sub(s.lastPlay) > stopTimeout {
			out = append(out, s.finish("stopped", now, pollInterval, nil))
		}
		return out
	}

	progress := 0
	if st.ProgressMs != nil {
		progress = *st.ProgressMs
	}
	itemType := "track"
	if st.CurrentlyPlayingType == "episode" || st.Item.Type == "episode" {
		itemType = "episode"
	}
	contextURI, contextType := "", ""
	if st.Context != nil {
		contextURI, contextType = st.Context.URI, st.Context.Type
	}

	// Without a position, this poll says nothing about whether it moves.
	same := s.cur != nil && s.cur.TrackID == item.ID
	frozen := same && s.frozen
	if st.ProgressMs != nil {
		frozen = same && s.read != nil && s.isPlaying && st.IsPlaying && now.Sub(s.lastSeen) >= frozenApart &&
			time.Duration(progress-*s.read).Abs()*time.Millisecond < frozenStep
	}

	if s.cur != nil {
		switch {
		case s.cur.TrackID != item.ID:
			reason := "track_change"
			// Without news for longer than the rest of the song: it may have
			// played to the end, so this is no evidence of a skip.
			// The same after a pause: resumed at once, the rest fits in the gap.
			rest := time.Duration(s.cur.DurationMs-s.cur.ProgressMs) * time.Millisecond
			if gap := now.Sub(s.lastSeen); gap > rest+gapPolls*pollInterval || (!s.isPlaying && gap >= rest) {
				reason = "interrupted"
			}
			if s.frozen {
				reason = "interrupted" // how far it got is unknown
			}
			out = append(out, s.finish(reason, now, pollInterval, st))
		case st.ProgressMs != nil && progress+10_000 < s.cur.ProgressMs && progress < s.restartBelow(now, pollInterval):
			// Same track started again (repeat one or played again).
			out = append(out, s.finish("restart", now, pollInterval, st))
		case !st.IsPlaying && now.Sub(s.lastPlay) > stopTimeout:
			out = append(out, s.finish("stopped", now, pollInterval, nil))
		}
	}

	// A paused player starts no playback: it would be invented again after
	// every stopTimeout, and after every restart.
	if s.cur == nil && !st.IsPlaying {
		return out
	}
	if s.cur == nil {
		s.cur = &PlaybackEvent{
			TrackID: item.ID, ItemType: itemType, StartedAt: now.Add(-time.Duration(progress) * time.Millisecond),
			DurationMs: item.DurationMs, ContextURI: contextURI, ContextType: contextType,
			Shuffle: st.ShuffleState, RepeatState: st.RepeatState, StartReason: s.startReason(now, contextURI),
			StateStart: st.Raw,
		}
		if d := st.Device; d != nil {
			if d.ID != nil {
				s.cur.DeviceID = *d.ID
			}
			priv := d.IsPrivate
			s.cur.DeviceName, s.cur.DeviceType, s.cur.VolumePercent, s.cur.PrivateSession = d.Name, d.Type, d.VolumePercent, &priv
		}
		s.lastPlay = now
	} else if !st.IsPlaying && !s.isPlaying {
		// paused between the last poll and this one
		s.cur.PausedMs += int(now.Sub(s.lastSeen).Milliseconds())
	}
	if progress > s.cur.ProgressMs {
		s.cur.ProgressMs = progress
	}
	s.cur.Polls++
	s.cur.StateEnd = st.Raw
	if st.IsPlaying {
		s.lastPlay = now
	}
	s.isPlaying = st.IsPlaying
	s.lastSeen = now
	if st.ProgressMs != nil || !same {
		s.read = st.ProgressMs // never the one of the song before
	}
	s.frozen = frozen
	// a position to go by is missing: no reason to poll often
	s.planned = playingDelay(time.Duration(progress)*time.Millisecond, time.Duration(item.DurationMs)*time.Millisecond,
		pollInterval, frozen || st.ProgressMs == nil)
	return out
}

// playingDelay is the wait after seeing a song playing at progress. Late in a
// song it does not wait past the point where the next one can start
// (crossfade), from there it looks more often and again right after the end.
// A SKIP_POLL_INTERVAL above sparseMax is kept as it is. When the position
// cannot be trusted (unsure), it stays at the wide spacing.
func playingDelay(progress, duration, base time.Duration, unsure bool) time.Duration {
	sparse := max(base, min(sparseFactor*base, sparseMax))
	// still "playing" long after the end: a state Spotify left behind
	if duration > 0 && progress > duration+10*time.Second {
		return max(base, idleInterval)
	}
	if unsure {
		return sparse
	}
	if progress < earlyProgress || duration <= 0 || base > sparseMax {
		return base
	}
	rest := duration - progress
	if rest > maxCrossfade {
		return min(sparse, max(minWait, rest-maxCrossfade))
	}
	// 6 s at the default interval
	closer := min(base, max(minWait, base*3/5))
	return min(closer, max(minWait, rest+endMargin))
}

// nextPoll is how long to wait after the answer st.
func (s *skipState) nextPoll(st *spotify.PlaybackState, base time.Duration) time.Duration {
	if st != nil && st.IsPlaying {
		if s.cur != nil && st.Item != nil && st.Item.ID == s.cur.TrackID {
			return s.planned
		}
		return base // an ad, or something not tracked
	}
	return max(base, idleInterval)
}

// restartBelow is the progress (ms) under which a song that fell back was
// started again: it cannot be further than the time since it was last seen.
func (s *skipState) restartBelow(now time.Time, base time.Duration) int {
	since := min(now.Sub(s.lastSeen), max(s.planned, base))
	return int(max(15*time.Second, since+5*time.Second).Milliseconds())
}

// playedOn is how long the current song went on after lastSeen, and when it
// ended. next is the poll that shows the playback after it: its progress says
// when it began, however long ago the last poll was.
func (s *skipState) playedOn(now time.Time, base time.Duration, next *spotify.PlaybackState) (time.Duration, time.Time) {
	gap := now.Sub(s.lastSeen)
	planned := max(s.planned, base)
	began := time.Duration(0)
	if next != nil && next.ProgressMs != nil {
		began = time.Duration(*next.ProgressMs) * time.Millisecond
	}
	rest := time.Duration(s.cur.DurationMs-s.cur.ProgressMs) * time.Millisecond
	if began <= gap {
		on := gap - began
		if on >= rest-skipMinRemaining {
			// time enough to run out, even if this poll came late
			on = max(0, min(on, rest))
		} else {
			// no longer than the wait, whatever "nothing playing" came in between
			on = min(on, planned)
		}
		return on, s.lastSeen.Add(on)
	}
	// The next one did not start at its beginning (resumed). When the rest of
	// the song fitted in a long gap, that is no evidence of a skip.
	if gap > base && gap >= rest {
		return rest, now
	}
	return min(gap, planned) / 2, now
}

// finish closes the current playback. When it was playing and another one
// follows, it ran on after the last poll: see playedOn.
func (s *skipState) finish(reason string, now time.Time, pollInterval time.Duration, next *spotify.PlaybackState) PlaybackEvent {
	progress := s.cur.ProgressMs
	// "stopped" and "interrupted": only what was seen counts.
	unseen := reason == "stopped" || reason == "interrupted"
	ended := now
	if unseen {
		ended = s.lastSeen
	} else if s.isPlaying {
		on, at := s.playedOn(now, pollInterval, next)
		progress += int(on.Milliseconds())
		ended = at
	}
	e := *s.cur
	s.cur = nil
	if e.DurationMs > 0 && progress > e.DurationMs {
		progress = e.DurationMs
	}
	e.ProgressMs = progress
	e.EndReason = reason
	e.EndedAt = ended
	remaining := time.Duration(e.DurationMs-progress) * time.Millisecond
	e.Skipped = reason == "track_change" && e.DurationMs > 0 &&
		float64(progress) < skipMaxRatio*float64(e.DurationMs) && remaining > skipMinRemaining
	last := e
	s.last = &last
	return e
}

// RunSkipTracker polls the player state of all users with the needed scope
// until ctx ends. While something plays every SKIP_POLL_INTERVAL at the start
// of a song, further apart later and closer together around its end (see
// playingDelay), otherwise every minute.
func (t *Tracker) RunSkipTracker(ctx context.Context) {
	ctx = spotify.Background(ctx)
	t.log.Info("skip tracker started", "interval", t.cfg.SkipPollInterval)
	var mu sync.Mutex
	next := map[string]time.Time{}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var refresh time.Time
	var users []*db.User
	var polls sync.WaitGroup
	for {
		select {
		case <-ctx.Done():
			// Running playbacks are saved with end reason "interrupted"
			// (how they would have ended is unknown; never a skip).
			polls.Wait()
			t.saveRunning(users)
			return
		case now := <-tick.C:
			if now.Sub(refresh) > time.Minute {
				list, err := db.ListUsers(ctx, t.pool)
				if err != nil {
					t.log.Error("skip tracker: list users", "err", err)
					// again in 10 s, meanwhile with the users known
					refresh = now.Add(-time.Minute + 10*time.Second)
				} else {
					users, refresh = list, now
				}
			}
			for _, u := range users {
				if !skipEnabled(u) {
					continue
				}
				mu.Lock()
				due := !now.Before(next[u.ID])
				if due {
					next[u.ID] = now.Add(time.Hour) // reserved until the poll finishes
				}
				mu.Unlock()
				if !due {
					continue
				}
				polls.Go(func() {
					interval := t.pollSkips(ctx, u)
					mu.Lock()
					next[u.ID] = time.Now().Add(interval)
					mu.Unlock()
				})
			}
		}
	}
}

func skipEnabled(u *db.User) bool {
	if u.Settings.SkipTracking != nil && !*u.Settings.SkipTracking {
		return false
	}
	if u.RefreshToken == "" {
		return false
	}
	return spotify.HasScopes(u.Scopes, "user-read-playback-state")
}

// recordSkips keeps for the notifications whether polling the player works.
// The database is only written when that changes.
func (t *Tracker) recordSkips(ctx context.Context, userID string, ok bool) {
	t.mu.Lock()
	last, known := t.skipsWork[userID]
	t.skipsWork[userID] = ok
	t.mu.Unlock()
	if known && last == ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	var err error
	if ok {
		err = db.ClearJobFailed(ctx, t.pool, "skips", userID)
	} else {
		err = db.SetJobFailed(ctx, t.pool, "skips", userID, time.Now())
	}
	if err != nil {
		t.log.Warn("skip tracker: record result", "err", err)
		t.mu.Lock()
		delete(t.skipsWork, userID) // try again next time
		t.mu.Unlock()
	}
}

// pollSkips polls one user and returns the delay until the next poll.
func (t *Tracker) pollSkips(ctx context.Context, u *db.User) time.Duration {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	st, err := t.spotify.PlaybackState(ctx, u.ID)
	if err != nil {
		if errors.Is(err, spotify.ErrNoToken) || errors.Is(err, spotify.ErrRevoked) {
			return 10 * time.Minute
		}
		if ctx.Err() == nil {
			t.log.Warn("skip tracker: player state", "user", u.Username, "err", err)
		}
		// A rate limit is no failure of the tracker; come back after it.
		var se *spotify.Error
		if errors.As(err, &se) && se.Status == http.StatusTooManyRequests {
			return max(se.RetryAfter, time.Minute)
		}
		if !errors.Is(ctx.Err(), context.Canceled) {
			t.recordSkips(ctx, u.ID, false)
		}
		return time.Minute
	}
	t.recordSkips(ctx, u.ID, true)
	now := time.Now()
	t.mu.Lock()
	s := t.skips[u.ID]
	if s == nil {
		s = &skipState{}
		t.skips[u.ID] = s
	}
	events := append(s.unsaved, s.observe(now, st, t.cfg.SkipPollInterval)...)
	s.unsaved = nil
	s.lastPollOK = now
	next := s.nextPoll(st, t.cfg.SkipPollInterval)
	t.mu.Unlock()

	// Not cut off by a shutdown: the playbacks exist only here. One limit for
	// all of them, so a dead database cannot hold up the shutdown.
	store, done := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer done()
	var failed []PlaybackEvent
	for _, e := range events {
		if err := t.saveEvent(ctx, store, u, e); err != nil {
			t.log.Error("skip tracker: save event", "user", u.Username, "err", err)
			failed = append(failed, e)
		}
	}
	if len(failed) > 0 {
		t.mu.Lock()
		s.unsaved = append(failed, s.unsaved...)
		s.unsaved = s.unsaved[max(0, len(s.unsaved)-maxUnsaved):]
		t.mu.Unlock()
	}
	if heardSong(events) {
		if wait, ok := t.readIn(u.ID, now); ok {
			time.AfterFunc(wait, func() { t.Kick(u.ID) })
		}
	}
	return next
}

// heardSong reports a finished song that recently-played will list: Spotify
// counts a play from 30 s on.
func heardSong(events []PlaybackEvent) bool {
	for _, e := range events {
		if e.ItemType == "track" && e.ProgressMs >= 30_000 {
			return true
		}
	}
	return false
}

// stateTrack is the track of the playback as the player state sent it, nil when
// it is not complete enough for the catalog.
func stateTrack(e PlaybackEvent) *spotify.Track {
	var st struct {
		Item *spotify.Track `json:"item"`
	}
	if json.Unmarshal(e.StateStart, &st) != nil || st.Item == nil || st.Item.ID != e.TrackID ||
		st.Item.Album.ID == "" || len(st.Item.Artists) == 0 {
		return nil
	}
	return st.Item
}

// saveRunning stores the running playbacks when the server stops.
func (t *Tracker) saveRunning(users []*db.User) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	byID := map[string]*db.User{}
	for _, u := range users {
		byID[u.ID] = u
	}
	t.mu.Lock()
	var events []PlaybackEvent
	var owners []*db.User
	for id, s := range t.skips {
		if byID[id] == nil {
			continue
		}
		last := s.unsaved
		s.unsaved = nil
		if s.cur != nil {
			last = append(last, s.finish("interrupted", time.Now(), 0, nil))
		}
		for _, e := range last {
			events = append(events, e)
			owners = append(owners, byID[id])
		}
	}
	t.mu.Unlock()
	for i, e := range events {
		if err := t.saveEvent(ctx, ctx, owners[i], e); err != nil {
			t.log.Error("skip tracker: save running playback", "user", owners[i].Username, "err", err)
		}
	}
}

func nullJSON(b json.RawMessage) any {
	if len(b) == 0 {
		return nil
	}
	return string(b)
}

// saveEvent inserts with store and completes the catalog with ctx.
func (t *Tracker) saveEvent(ctx, store context.Context, u *db.User, e PlaybackEvent) error {
	if e.TrackID == "" || e.DurationMs <= 0 {
		return nil
	}
	if e.ItemType == "" {
		e.ItemType = "track"
	}
	_, err := t.pool.Exec(store, `INSERT INTO playback_events (user_id, track_id, started_at, ended_at,
		progress_ms, duration_ms, skipped, end_reason, context_uri, shuffle, device_name,
		item_type, context_type, device_id, device_type, volume_percent, repeat_state, private_session,
		start_reason, paused_ms, polls, state_start, state_end)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, nullif($9, ''), $10, nullif($11, ''),
		$12, nullif($13, ''), nullif($14, ''), nullif($15, ''), $16, nullif($17, ''), $18,
		nullif($19, ''), $20, $21, $22::jsonb, $23::jsonb)`,
		u.ID, e.TrackID, e.StartedAt, e.EndedAt, e.ProgressMs, e.DurationMs, e.Skipped, e.EndReason,
		e.ContextURI, e.Shuffle, e.DeviceName,
		e.ItemType, e.ContextType, e.DeviceID, e.DeviceType, e.VolumePercent, e.RepeatState, e.PrivateSession,
		e.StartReason, e.PausedMs, e.Polls, nullJSON(e.StateStart), nullJSON(e.StateEnd))
	if err != nil {
		return err
	}
	metrics.SkipEvents.WithLabelValues(u.Username, strconv.FormatBool(e.Skipped)).Inc()
	if e.ItemType != "track" {
		return nil
	}
	// the play may already be stored (recently-played without context)
	if err := BackfillContext(ctx, t.pool, u.ID, e.StartedAt.Add(-time.Minute)); err != nil {
		t.log.Warn("skip tracker: backfill context", "user", u.Username, "err", err)
	}
	// Make sure the track exists in the catalog (track pages, joins).
	if missing, err := db.MissingIDs(ctx, t.pool, "tracks", []string{e.TrackID}); err == nil && len(missing) == 1 {
		// the player state already holds the track: no request for it
		tr := stateTrack(e)
		if tr == nil {
			tr, _ = t.spotify.GetTrack(ctx, u.ID, e.TrackID)
		}
		if tr != nil {
			_ = EnsureCatalog(ctx, t.pool, t.spotify, u.ID, []spotify.Track{*tr})
		}
	}
	return nil
}
