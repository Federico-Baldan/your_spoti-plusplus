// Package releases keeps the new releases of the artists each user follows.
// Spotify has no feed and no batch route, so a worker polls slowly: per step
// one user's follow list or one artist's albums and singles. The artist
// requests are spaced out over the day (RequestGap): with many followed artists
// one round takes several days.
package releases

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// RequestGap is the pause per artist request. Development Mode apps get a small,
// unpublished daily quota for /artists/{id}/albums (about 100 requests were
// accepted, others report less); this keeps them at 60 a day.
const RequestGap = 24 * time.Hour / 60

// Scope is the Spotify permission needed to read followed artists.
const Scope = "user-follow-read"

const (
	tick       = 30 * time.Second
	interval   = 24 * time.Hour // follow lists and artists are read this often at most
	errorRetry = time.Hour
	// A route that still answers 429 after the client's retries rests this
	// long; the item itself waits longer, so that others get their turn.
	routePause    = 2 * time.Minute
	rateRetry     = 10 * time.Minute
	maxFollowPage = 40 // 2000 followed artists
	maxAlbumPages = 5
	listWindow    = 365 // days of releases listed
	newWindow     = 30  // only releases this recent are marked as new
	// RefreshCooldown is the time between two manual refreshes of a user.
	RefreshCooldown = 6 * time.Hour
)

// Users whose follows may be read ($2 = Scope): connected, permitted and not
// switched off.
const eligible = `coalesce(u.refresh_token, '') <> '' AND $2 = ANY(string_to_array(u.scopes, ' '))
	AND coalesce(u.settings->>'releasesTracking', 'true') <> 'false'`

// Service polls and answers the new releases.
type Service struct {
	pool *pgxpool.Pool
	sp   *spotify.Client
	log  *slog.Logger
	tz   string // default timezone
	// Disabled: new releases are off on this server (NEW_RELEASES=false).
	Disabled bool
	// Now is the clock (replaced by tests).
	Now func() time.Time
	// Pace is the pause per artist request (RequestGap; replaced by tests).
	Pace time.Duration

	// end of the pause of the follow list and of the artist route
	syncAfter, checkAfter time.Time
}

// New creates the service.
func New(pool *pgxpool.Pool, sp *spotify.Client, log *slog.Logger, defaultTZ string) *Service {
	return &Service{pool: pool, sp: sp, log: log, tz: defaultTZ, Now: time.Now, Pace: RequestGap}
}

// Run does one step per tick until ctx ends.
func (s *Service) Run(ctx context.Context) {
	ctx = spotify.Background(ctx)
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, err := s.Step(ctx); err != nil && ctx.Err() == nil {
				s.log.Warn("new releases", "err", err)
			}
		}
	}
}

// Step does the next due piece of work and reports whether there was one.
// Nothing is sent while Spotify demands a pause.
func (s *Service) Step(ctx context.Context) (bool, error) {
	if s.Disabled || !s.sp.BlockedUntil().IsZero() {
		return false, nil
	}
	if did, err := s.syncNext(ctx); did || err != nil {
		return did, err
	}
	return s.checkNext(ctx)
}

// shortLimit reports a rate limit the client gave up on although it is short:
// no pause stops the worker then, so it has to hold back itself.
func shortLimit(err error) bool {
	var se *spotify.Error
	return errors.As(err, &se) && se.Short()
}

// heldBack is how long the client's own budget holds a request back, else 0.
func heldBack(err error) time.Duration {
	var se *spotify.Error
	if errors.As(err, &se) && se.Budget() {
		return se.RetryAfter
	}
	return 0
}

// retryIn is when a failed piece of work is tried again (0 = at once, after
// Spotify's pause).
func retryIn(err error) time.Duration {
	switch {
	case shortLimit(err):
		return rateRetry
	case spotify.IsStatus(err, http.StatusTooManyRequests):
		return 0
	case spotify.IsStatus(err, http.StatusForbidden), spotify.IsStatus(err, http.StatusNotFound),
		spotify.IsStatus(err, http.StatusBadRequest):
		return interval
	}
	return errorRetry
}

func (s *Service) syncNext(ctx context.Context) (bool, error) {
	now := s.Now()
	if now.Before(s.syncAfter) {
		return false, nil
	}
	var userID string
	err := s.pool.QueryRow(ctx, `SELECT u.id FROM users u LEFT JOIN release_state s ON s.user_id = u.id
		WHERE `+eligible+` AND (s.user_id IS NULL OR s.sync_next_at <= $1)
		ORDER BY s.sync_next_at NULLS FIRST, u.id LIMIT 1`, now, Scope).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	err = s.syncFollows(ctx, userID)
	// The day's budget is used up: this list waits, the artists go on.
	if in := heldBack(err); in > 0 {
		s.syncAfter = now.Add(max(in, routePause))
		return false, nil
	}
	if err != nil {
		if shortLimit(err) {
			s.syncAfter = now.Add(routePause)
		}
		if in := retryIn(err); in > 0 {
			_, dbErr := s.pool.Exec(ctx, `INSERT INTO release_state (user_id, sync_next_at) VALUES ($1, $2)
				ON CONFLICT (user_id) DO UPDATE SET sync_next_at = $2`, userID, now.Add(in))
			err = errors.Join(err, dbErr)
		}
		err = fmt.Errorf("followed artists of user %s: %w", userID, err)
	}
	return true, err
}

// syncFollows stores the follow list. Artists are removed only after the
// whole list was read.
func (s *Service) syncFollows(ctx context.Context, userID string) error {
	ids, names := []string{}, []string{}
	after, complete := "", false
	for range maxFollowPage {
		items, next, more, err := s.sp.FollowedArtists(ctx, userID, after)
		if err != nil {
			return err
		}
		for _, a := range items {
			if a.ID != "" {
				ids, names = append(ids, a.ID), append(names, a.Name)
			}
		}
		if !more {
			complete = true
			break
		}
		if next == "" || next == after {
			return errors.New("the page cursor does not advance")
		}
		after = next
	}
	now := s.Now()
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO followed_artists (user_id, artist_id, name)
			SELECT DISTINCT ON (x.id) $1, x.id, x.name FROM unnest($2::text[], $3::text[]) AS x(id, name)
			ON CONFLICT (user_id, artist_id) DO UPDATE SET name = excluded.name`, userID, ids, names); err != nil {
			return err
		}
		if complete {
			if _, err := tx.Exec(ctx, `DELETE FROM followed_artists WHERE user_id = $1 AND NOT artist_id = ANY($2)`, userID, ids); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO release_checks (artist_id, next_check_at)
			SELECT DISTINCT x, $2::timestamptz FROM unnest($1::text[]) AS x ON CONFLICT DO NOTHING`, ids, now); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO release_state (user_id, sync_next_at, synced_at, capped) VALUES ($1, $2, $3, $4)
			ON CONFLICT (user_id) DO UPDATE SET sync_next_at = $2, synced_at = $3, capped = $4`,
			userID, now.Add(interval), now, !complete)
		return err
	})
}

func (s *Service) checkNext(ctx context.Context) (bool, error) {
	now := s.Now()
	if now.Before(s.checkAfter) {
		return false, nil
	}
	var artist string
	var albumTotal, singleTotal *int
	err := s.pool.QueryRow(ctx, `SELECT c.artist_id, c.album_total, c.single_total FROM release_checks c
		WHERE c.next_check_at <= $1 AND EXISTS (SELECT 1 FROM followed_artists f JOIN users u ON u.id = f.user_id
			WHERE f.artist_id = c.artist_id AND `+eligible+`)
		ORDER BY c.checked_at IS NOT NULL, c.next_check_at, c.artist_id LIMIT 1`, now, Scope).Scan(&artist, &albumTotal, &singleTotal)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	rows, err := s.pool.Query(ctx, `SELECT u.id FROM followed_artists f JOIN users u ON u.id = f.user_id
		WHERE f.artist_id = $1 AND `+eligible+` ORDER BY u.id LIMIT 5`, artist, Scope)
	if err != nil {
		return false, err
	}
	followers, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return false, err
	}
	sent := 0
	for _, userID := range followers {
		var n int
		n, err = s.check(ctx, userID, artist, albumTotal, singleTotal)
		sent += n
		// A follower whose login is gone: use the next one's.
		if !errors.Is(err, spotify.ErrRevoked) && !errors.Is(err, spotify.ErrNoToken) {
			break
		}
	}
	wait := time.Duration(sent) * s.Pace
	// The day's budget is used up: rest without a warning on every step.
	if in := heldBack(err); in > 0 {
		s.checkAfter = now.Add(max(wait, in, routePause))
		return false, nil
	}
	if shortLimit(err) {
		wait = max(wait, routePause)
	}
	s.checkAfter = now.Add(wait)
	if err != nil {
		if in := retryIn(err); in > 0 {
			_, dbErr := s.pool.Exec(ctx, `UPDATE release_checks SET next_check_at = $2 WHERE artist_id = $1`, artist, now.Add(in))
			err = errors.Join(err, dbErr)
		}
		err = fmt.Errorf("releases of artist %s: %w", artist, err)
	}
	return true, err
}

// check reads the artist's albums and singles. Spotify lists the newest
// first; further pages are read only while releases seem to be missing. sent
// counts the requests Spotify got.
func (s *Service) check(ctx context.Context, userID, artist string, albumTotal, singleTotal *int) (sent int, _ error) {
	found := map[string][]spotify.SimpleAlbum{}
	totals := map[string]int{}
	for _, g := range []struct {
		group  string
		before *int
	}{{"album", albumTotal}, {"single", singleTotal}} {
		group, before := g.group, g.before
		unknown := 0
		for page := range maxAlbumPages {
			items, total, err := s.sp.ArtistAlbums(ctx, userID, artist, group, page*spotify.ArtistAlbumsPage)
			if !errors.Is(err, spotify.ErrRevoked) && !errors.Is(err, spotify.ErrNoToken) && heldBack(err) == 0 {
				sent++
			}
			if err != nil {
				return sent, err
			}
			totals[group] = total
			found[group] = append(found[group], items...)
			if before == nil || len(items) == 0 || (page+1)*spotify.ArtistAlbumsPage >= total {
				break
			}
			ids := make([]string, len(items))
			for i, a := range items {
				ids[i] = a.ID
			}
			var known int
			if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM artist_releases WHERE artist_id = $1 AND release_id = ANY($2)`,
				artist, ids).Scan(&known); err != nil {
				return sent, err
			}
			unknown += len(items) - known
			if grown := total - *before; (grown > 0 && unknown >= grown) || (grown <= 0 && known > 0) {
				break
			}
		}
	}
	now := s.Now()
	return sent, db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		for _, group := range []string{"album", "single"} {
			for _, a := range found[group] {
				if a.ID == "" {
					continue
				}
				if err := store(ctx, tx, artist, group, a, now); err != nil {
					return err
				}
			}
		}
		_, err := tx.Exec(ctx, `UPDATE release_checks SET checked_at = $2, next_check_at = $3, album_total = $4, single_total = $5
			WHERE artist_id = $1`, artist, now, now.Add(interval), totals["album"], totals["single"])
		return err
	})
}

type artistRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// sortDate reads a release date of any precision (nil when unreadable).
func sortDate(date, precision string) *time.Time {
	layout := map[string]string{"day": "2006-01-02", "month": "2006-01", "year": "2006"}[precision]
	t, err := time.Parse(layout, date)
	if layout == "" || err != nil || t.Year() < 1900 {
		return nil
	}
	return &t
}

func store(ctx context.Context, tx pgx.Tx, artist, group string, a spotify.SimpleAlbum, now time.Time) error {
	artists := make([]artistRef, 0, len(a.Artists))
	for _, x := range a.Artists {
		artists = append(artists, artistRef{ID: x.ID, Name: x.Name})
	}
	images := a.Images
	if images == nil {
		images = []spotify.Image{}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO releases (id, name, album_type, artists, images, release_date,
			release_date_precision, sort_date, discovered_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, album_type = excluded.album_type, artists = excluded.artists,
			images = excluded.images, release_date = excluded.release_date,
			release_date_precision = excluded.release_date_precision, sort_date = excluded.sort_date`,
		a.ID, a.Name, a.AlbumType, artists, images, a.ReleaseDate, a.ReleaseDatePrecision,
		sortDate(a.ReleaseDate, a.ReleaseDatePrecision), now); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO artist_releases (artist_id, release_id, album_group) VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING`, artist, a.ID, group)
	return err
}

// Off says why nothing is looked up for the user: "server", "account" or ""
// (it is on).
func (s *Service) Off(u *db.User) string {
	switch {
	case s.Disabled:
		return "server"
	case u.Settings.ReleasesTracking != nil && !*u.Settings.ReleasesTracking:
		return "account"
	}
	return ""
}

// Release is one entry of the list.
type Release struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Type      string          `json:"type"` // album or single (with EPs)
	Artists   []artistRef     `json:"artists"`
	Images    json.RawMessage `json:"images"`
	Date      string          `json:"releaseDate"`
	Precision string          `json:"precision"` // day, month or year
	URL       string          `json:"url"`
	New       bool            `json:"isNew"` // recent and found since the last visit
}

// Page is the answer of GET /api/new-releases.
type Page struct {
	Releases     []Release  `json:"releases"`
	More         bool       `json:"more"`
	Today        string     `json:"today"` // in the user's timezone
	MissingScope bool       `json:"missingScope"`
	Followed     int        `json:"followed"`
	Checked      int        `json:"checked"` // followed artists read so far
	SyncedAt     *time.Time `json:"syncedAt"`
	Capped       bool       `json:"capped"`
	SeenAt       *time.Time `json:"seenAt"`    // last recorded visit
	RefreshAt    *time.Time `json:"refreshAt"` // no refresh before this (null = now)
	// Off: nothing is looked up, because of the "server" or the "account"
	// setting ("" = on). What was found before is still listed.
	Off string `json:"off"`
}

// List returns the releases of the last year of the artists the user follows,
// newest first. kind: "album", "single" or "" (both). New is measured against
// since, else against the last recorded visit: an open page passes the visit
// before its own, so that its markers stay.
func (s *Service) List(ctx context.Context, u *db.User, kind string, nb, offset int, since *time.Time) (*Page, error) {
	now := s.Now()
	loc, err := time.LoadLocation(u.Timezone(s.tz))
	if err != nil {
		loc = time.UTC
	}
	today := now.In(loc)
	day := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	p := &Page{Releases: []Release{}, Today: day.Format("2006-01-02"), MissingScope: !spotify.HasScopes(u.Scopes, Scope)}

	p.Off = s.Off(u)
	var seenAt, refreshedAt *time.Time
	var capped *bool
	err = s.pool.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM followed_artists WHERE user_id = $1),
			(SELECT count(*) FROM followed_artists f JOIN release_checks c USING (artist_id)
				WHERE f.user_id = $1 AND c.checked_at IS NOT NULL),
			s.synced_at, s.capped, s.seen_at, s.refreshed_at
		FROM (SELECT 1) one LEFT JOIN release_state s ON s.user_id = $1`, u.ID).
		Scan(&p.Followed, &p.Checked, &p.SyncedAt, &capped, &seenAt, &refreshedAt)
	if err != nil {
		return nil, err
	}
	p.Capped = capped != nil && *capped
	p.SeenAt = seenAt
	if since != nil {
		seenAt = since
	}
	if refreshedAt != nil && now.Before(refreshedAt.Add(RefreshCooldown)) {
		at := refreshedAt.Add(RefreshCooldown)
		p.RefreshAt = &at
	}

	rows, err := s.pool.Query(ctx, `SELECT r.id, r.name, x.album_group, r.artists, r.images, r.release_date,
			r.release_date_precision, coalesce(r.discovered_at > $5 AND r.sort_date >= $6, false)
		FROM releases r
		JOIN LATERAL (SELECT min(a.album_group) AS album_group FROM artist_releases a
			JOIN followed_artists f ON f.artist_id = a.artist_id AND f.user_id = $1
			WHERE a.release_id = r.id) x ON x.album_group IS NOT NULL
		WHERE r.sort_date >= $2 AND ($3 = '' OR x.album_group = $3)
		ORDER BY r.sort_date DESC, r.id LIMIT $4 OFFSET $7`,
		u.ID, day.AddDate(0, 0, -listWindow), kind, nb+1, seenAt, day.AddDate(0, 0, -newWindow), offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r Release
		if err := rows.Scan(&r.ID, &r.Name, &r.Type, &r.Artists, &r.Images, &r.Date, &r.Precision, &r.New); err != nil {
			return nil, err
		}
		r.URL = "https://open.spotify.com/album/" + r.ID
		p.Releases = append(p.Releases, r)
	}
	if len(p.Releases) > nb {
		p.Releases, p.More = p.Releases[:nb], true
	}
	return p, rows.Err()
}

// MarkSeen records a visit: what was found before it is no longer new.
func (s *Service) MarkSeen(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO release_state (user_id, seen_at) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET seen_at = $2`, userID, s.Now())
	return err
}

// Refresh makes the user's follow list and artists due now; the worker reads
// them at its pace. ok is false during the cooldown. at = next refresh.
func (s *Service) Refresh(ctx context.Context, userID string) (at time.Time, ok bool, err error) {
	now := s.Now()
	tag, err := s.pool.Exec(ctx, `INSERT INTO release_state (user_id, refreshed_at, sync_next_at) VALUES ($1, $2, $2)
		ON CONFLICT (user_id) DO UPDATE SET refreshed_at = $2, sync_next_at = $2
		WHERE release_state.refreshed_at IS NULL OR release_state.refreshed_at <= $3`,
		userID, now, now.Add(-RefreshCooldown))
	if err != nil {
		return time.Time{}, false, err
	}
	if tag.RowsAffected() == 0 {
		var last time.Time
		err := s.pool.QueryRow(ctx, `SELECT refreshed_at FROM release_state WHERE user_id = $1`, userID).Scan(&last)
		return last.Add(RefreshCooldown), false, err
	}
	// Artists read within the last hour are left alone.
	_, err = s.pool.Exec(ctx, `UPDATE release_checks SET next_check_at = $2
		WHERE artist_id IN (SELECT artist_id FROM followed_artists WHERE user_id = $1)
			AND next_check_at > $2 AND (checked_at IS NULL OR checked_at < $3)`, userID, now, now.Add(-time.Hour))
	return now.Add(RefreshCooldown), true, err
}
