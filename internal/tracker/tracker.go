// Package tracker polls Spotify: recently-played (stores plays) and
// currently-playing (skip tracker).
package tracker

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/metrics"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// recently-played shares a daily quota with other requests, so it is read
// rarely (POLL_INTERVAL) and when the skip tracker saw a song end.
const (
	// playedDelay gives Spotify time to list a song that just ended.
	playedDelay = 30 * time.Second
	// playedGap is the least time between two reads asked for by ended songs.
	playedGap = 4 * time.Minute
)

// Tracker runs the background polling.
type Tracker struct {
	cfg     *config.Config
	pool    *pgxpool.Pool
	spotify *spotify.Client
	log     *slog.Logger

	mu        sync.Mutex
	warned    map[string]bool // users already warned about missing tokens
	skips     map[string]*skipState
	skipsWork map[string]bool      // user id -> the last player poll worked
	kick      chan string          // user id: fetch now (e.g. right after login)
	nextRead  map[string]time.Time // user id -> read asked for by an ended song
	lastRead  map[string]time.Time // user id -> last read of recently-played
	accounts  int                  // users polled: they share Spotify's quota
}

// New creates the tracker.
func New(cfg *config.Config, pool *pgxpool.Pool, sp *spotify.Client, log *slog.Logger) *Tracker {
	return &Tracker{cfg: cfg, pool: pool, spotify: sp, log: log,
		warned: map[string]bool{}, skips: map[string]*skipState{}, skipsWork: map[string]bool{}, kick: make(chan string, 16),
		nextRead: map[string]time.Time{}, lastRead: map[string]time.Time{}}
}

// Kick asks the tracker to fetch the user's recently played tracks soon.
func (t *Tracker) Kick(userID string) {
	select {
	case t.kick <- userID:
	default:
	}
}

// share spreads a pause between reads over the accounts: the daily quota of
// recently-played is one for all of them. t.mu is held.
func (t *Tracker) share(d time.Duration) time.Duration {
	return d * time.Duration(max(t.accounts, 1))
}

// readIn says when to read recently-played for a song that just ended; false
// when a read is waiting already, which will list this song too.
func (t *Tracker) readIn(userID string, now time.Time) (time.Duration, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	last := t.nextRead[userID]
	if last.After(now) {
		return 0, false
	}
	at := now.Add(playedDelay)
	if soonest := last.Add(t.share(playedGap)); soonest.After(at) {
		at = soonest
	}
	t.nextRead[userID] = at
	return at.Sub(now), true
}

// readAt notes a read of recently-played.
func (t *Tracker) readAt(userID string, at time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.lastRead[userID] = at
}

// due reports that the periodic read is needed: no other one for POLL_INTERVAL
// (times the number of accounts).
func (t *Tracker) due(userID string, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return now.Sub(t.lastRead[userID]) >= t.share(t.cfg.PollInterval)
}

// Run polls recently-played for all users every POLL_INTERVAL until ctx ends.
func (t *Tracker) Run(ctx context.Context) {
	ctx = spotify.Background(ctx)
	t.log.Info("tracker started", "interval", t.cfg.PollInterval)
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case id := <-t.kick:
			if u, err := db.GetUser(ctx, t.pool, id); err == nil {
				t.syncUser(ctx, u)
			}
		case <-timer.C:
			t.syncAll(ctx)
			timer.Reset(t.cfg.PollInterval)
		}
	}
}

func (t *Tracker) syncAll(ctx context.Context) {
	users, err := db.ListUsers(ctx, t.pool)
	if err != nil {
		t.log.Error("tracker: list users", "err", err)
		return
	}
	connected := 0
	for _, u := range users {
		if u.RefreshToken != "" || u.AccessToken != "" {
			connected++
		}
	}
	t.mu.Lock()
	t.accounts = connected
	t.mu.Unlock()
	// A few users in parallel; the Spotify client handles 429 per request.
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for _, u := range users {
		if !t.due(u.ID, time.Now()) {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(u *db.User) {
			defer wg.Done()
			defer func() { <-sem }()
			t.syncUser(ctx, u)
		}(u)
	}
	wg.Wait()
}

// warnOnce logs a missing/revoked token only once per user until it works again.
func (t *Tracker) warnOnce(u *db.User, msg string, err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.warned[u.ID] {
		t.warned[u.ID] = true
		t.log.Warn(msg, "user", u.Username, "err", err)
	}
}

func (t *Tracker) clearWarn(u *db.User) {
	t.mu.Lock()
	delete(t.warned, u.ID)
	t.mu.Unlock()
}

// syncUser fetches recently-played and stores new plays.
func (t *Tracker) syncUser(ctx context.Context, u *db.User) {
	if u.RefreshToken == "" && u.AccessToken == "" {
		metrics.TrackerRuns.WithLabelValues(u.Username, "no_token").Inc()
		t.warnOnce(u, "tracker: user has no Spotify token, login required", nil)
		return
	}
	n, err := t.SyncUser(ctx, u)
	var se *spotify.Error
	switch {
	case errors.As(err, &se) && se.Budget():
		metrics.TrackerRuns.WithLabelValues(u.Username, "budget").Inc()
		t.log.Debug("tracker: daily request budget used up", "user", u.Username, "retry_in", se.RetryAfter)
	case errors.Is(err, spotify.ErrNoToken), errors.Is(err, spotify.ErrRevoked):
		metrics.TrackerRuns.WithLabelValues(u.Username, "no_token").Inc()
		t.warnOnce(u, "tracker: Spotify login required", err)
	case err != nil:
		if ctx.Err() == nil {
			metrics.TrackerRuns.WithLabelValues(u.Username, "error").Inc()
			t.log.Error("tracker: sync failed", "user", u.Username, "err", err)
		}
	default:
		t.clearWarn(u)
		metrics.TrackerRuns.WithLabelValues(u.Username, "ok").Inc()
		metrics.TrackerLastSuccess.WithLabelValues(u.Username).SetToCurrentTime()
		if n > 0 {
			metrics.TrackerPlays.WithLabelValues(u.Username).Add(float64(n))
			t.log.Info("tracker: new plays", "user", u.Username, "count", n)
		}
	}
}

// SyncUser fetches the plays since last_timestamp − 2 h and stores the new
// ones. Returns the number of new plays.
func (t *Tracker) SyncUser(ctx context.Context, u *db.User) (int, error) {
	after := time.Now().Add(-24 * time.Hour)
	if u.LastTimestamp != nil {
		after = u.LastTimestamp.Add(-2 * time.Hour)
	}
	t.readAt(u.ID, time.Now())
	items, err := t.spotify.RecentlyPlayed(ctx, u.ID, after)
	if err != nil {
		return 0, err
	}
	fetchedAt := time.Now()
	if err := saveRawRecent(ctx, t.pool, u.ID, items); err != nil {
		return 0, err
	}

	var tracks []spotify.Track
	for _, it := range items {
		tracks = append(tracks, it.Track)
	}
	// Spotify sends the last 50 plays only: a failed album or artist lookup
	// must not keep them from being stored.
	catalogErr := EnsureCatalog(ctx, t.pool, t.spotify, u.ID, tracks)
	if le := (*LookupError)(nil); errors.As(catalogErr, &le) {
		t.log.Warn("tracker: catalog incomplete, will retry", "user", u.Username, "err", le.Err)
	} else if catalogErr != nil {
		return 0, catalogErr
	}

	var plays []db.Play
	var first time.Time
	for _, it := range items {
		tr := it.Track
		if tr.ID == "" || len(tr.Artists) == 0 {
			continue
		}
		dup, err := db.HasPlayNear(ctx, t.pool, u.ID, tr.ID, it.PlayedAt, 30*time.Second)
		if err != nil {
			return 0, err
		}
		ctxType, ctxURI := playContext(it.Context)
		if dup {
			// e.g. imported from Mongo without context: add it now
			if ctxURI != nil {
				if _, err := t.pool.Exec(ctx, `UPDATE plays SET context_type = $4, context_uri = $5
					WHERE user_id = $1 AND track_id = $2 AND played_at BETWEEN $3::timestamptz - interval '30 seconds'
						AND $3::timestamptz + interval '30 seconds' AND context_uri IS NULL`,
					u.ID, tr.ID, it.PlayedAt, ctxType, ctxURI); err != nil {
					return 0, err
				}
			}
			continue
		}
		if hasNear(plays, tr.ID, it.PlayedAt) {
			continue
		}
		artistIDs := make([]string, 0, len(tr.Artists))
		for _, a := range tr.Artists {
			artistIDs = append(artistIDs, a.ID)
		}
		plays = append(plays, db.Play{
			UserID: u.ID, TrackID: tr.ID, AlbumID: tr.Album.ID, PrimaryArtistID: artistIDs[0],
			ArtistIDs: artistIDs, PlayedAt: it.PlayedAt, DurationMs: tr.DurationMs,
			Blacklisted: u.IsBlacklisted(artistIDs[0]), Source: "live",
			ContextType: ctxType, ContextURI: ctxURI,
		})
		if first.IsZero() || it.PlayedAt.Before(first) {
			first = it.PlayedAt
		}
	}
	n, err := db.InsertPlays(ctx, t.pool, plays)
	if err != nil {
		return 0, err
	}
	if err := BackfillContext(ctx, t.pool, u.ID, after); err != nil {
		return n, err
	}
	if !first.IsZero() {
		if err := db.UpdateFirstListenedAt(ctx, t.pool, u.ID, first); err != nil {
			return n, err
		}
	}
	if catalogErr == nil {
		if err := enrichPending(ctx, t.pool, t.spotify, u.ID); err != nil {
			t.log.Warn("tracker: fetch missing album and artist details", "err", err)
		}
	}
	return n, db.SetLastTimestamp(ctx, t.pool, u.ID, fetchedAt)
}

// playContext returns type and uri of a play context (nil when unknown).
func playContext(c *spotify.Context) (*string, *string) {
	if c == nil || c.URI == "" {
		return nil, nil
	}
	typ, uri := c.Type, c.URI
	return &typ, &uri
}

// BackfillContext sets the source of live plays (played after since) that
// recently-played sent without context, from the skip tracker playback of the
// same track at the same time. recently-played often has no context (e.g. for
// Spotify's own mixes) while the player state has it. A playback without
// context is stored as type "none".
func BackfillContext(ctx context.Context, pool *pgxpool.Pool, userID string, since time.Time) error {
	_, err := pool.Exec(ctx, `UPDATE plays p SET
			context_type = coalesce(nullif(e.context_type, ''), CASE WHEN e.context_uri IS NULL THEN 'none'
				WHEN e.context_uri LIKE '%:collection%' THEN 'collection' ELSE split_part(e.context_uri, ':', 2) END),
			context_uri = e.context_uri
		FROM playback_events e
		WHERE p.user_id = $1 AND p.context_type IS NULL AND p.source = 'live' AND p.played_at > $2
			AND e.user_id = p.user_id AND e.track_id = p.track_id AND e.item_type = 'track'
			AND p.played_at BETWEEN e.started_at - interval '30 seconds' AND e.ended_at + interval '90 seconds'`,
		userID, since)
	return err
}

// saveRawRecent keeps every recently-played item exactly as Spotify sent it.
func saveRawRecent(ctx context.Context, pool *pgxpool.Pool, userID string, items []spotify.PlayHistory) error {
	if len(items) == 0 {
		return nil
	}
	var playedAt []time.Time
	var tracks, raws []string
	var ctxTypes, ctxURIs []*string
	for _, it := range items {
		if it.Raw == nil {
			continue
		}
		ct, cu := playContext(it.Context)
		playedAt = append(playedAt, it.PlayedAt)
		tracks = append(tracks, it.Track.ID)
		raws = append(raws, string(it.Raw))
		ctxTypes = append(ctxTypes, ct)
		ctxURIs = append(ctxURIs, cu)
	}
	if len(raws) == 0 {
		return nil
	}
	_, err := pool.Exec(ctx, `INSERT INTO recent_plays_raw (user_id, played_at, track_id, context_type, context_uri, item)
		SELECT $1, pa, t, ct, cu, i::jsonb
		FROM unnest($2::timestamptz[], $3::text[], $4::text[], $5::text[], $6::text[]) AS x(pa, t, ct, cu, i)
		ON CONFLICT DO NOTHING`, userID, playedAt, tracks, ctxTypes, ctxURIs, raws)
	return err
}

func hasNear(plays []db.Play, trackID string, at time.Time) bool {
	for _, p := range plays {
		if p.TrackID == trackID && p.PlayedAt.Sub(at).Abs() <= 30*time.Second {
			return true
		}
	}
	return false
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func uniq(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func images(in []spotify.Image) []db.Image {
	out := make([]db.Image, 0, len(in))
	for _, i := range in {
		out = append(out, db.Image{URL: i.URL, Height: i.Height, Width: i.Width})
	}
	return out
}

// TrackRow converts a Spotify track to a database row.
func TrackRow(t spotify.Track) db.Track {
	ids := make([]string, 0, len(t.Artists))
	for _, a := range t.Artists {
		ids = append(ids, a.ID)
	}
	return db.Track{ID: t.ID, Name: t.Name, AlbumID: t.Album.ID, ArtistIDs: ids, DurationMs: t.DurationMs,
		DiscNumber: t.DiscNumber, TrackNumber: t.TrackNumber, Explicit: t.Explicit, Popularity: t.Popularity,
		PreviewURL: t.PreviewURL, IsLocal: t.IsLocal, ExternalIDs: t.ExternalIDs, ExternalURLs: t.ExternalURLs,
		Href: t.Href, URI: t.URI}
}

// AlbumRow converts a Spotify album to a database row.
func AlbumRow(a *spotify.Album) db.Album {
	ids := make([]string, 0, len(a.Artists))
	for _, ar := range a.Artists {
		ids = append(ids, ar.ID)
	}
	return db.Album{ID: a.ID, Name: a.Name, AlbumType: a.AlbumType, ArtistIDs: ids, Images: images(a.Images),
		ReleaseDate: a.ReleaseDate, ReleaseDatePrecision: a.ReleaseDatePrecision, Genres: a.Genres,
		Copyrights: a.Copyrights, ExternalIDs: a.ExternalIDs, ExternalURLs: a.ExternalURLs, Label: a.Label,
		Popularity: a.Popularity, TotalTracks: a.TotalTracks, Href: a.Href, URI: a.URI}
}

// ArtistRow converts a Spotify artist to a database row.
func ArtistRow(a *spotify.Artist) db.Artist {
	var followers *int
	if a.Followers != nil {
		f := a.Followers.Total
		followers = &f
	}
	return db.Artist{ID: a.ID, Name: a.Name, Genres: a.Genres, Images: images(a.Images), Popularity: a.Popularity,
		Followers: followers, ExternalURLs: a.ExternalURLs, Href: a.Href, URI: a.URI}
}
