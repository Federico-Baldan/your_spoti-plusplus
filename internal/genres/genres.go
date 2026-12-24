// Package genres asks MusicBrainz for the genres of the artists Spotify
// gives none for. It is off unless GENRE_LOOKUP=musicbrainz is set, and
// keeps MusicBrainz's rules: an identifying User-Agent and at most one
// request per second. Genre data: CC BY-NC-SA 3.0, musicbrainz.org.
package genres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

const (
	// MinGap is the pause between two requests (the limit is one per second).
	MinGap = 1500 * time.Millisecond

	apiBase   = "https://musicbrainz.org/ws/2"
	project   = "https://github.com/Federico-Baldan/your_spoti-plusplus"
	spotifyID = "https://open.spotify.com/artist/"

	batch       = 50 // addresses per lookup (the limit is 100)
	recheck     = 30 * 24 * time.Hour
	retryFailed = 6 * time.Hour    // after an answer that failed for these artists
	idle        = 10 * time.Minute // pause when there is nothing to look up
	firstPause  = time.Minute
	maxPause    = time.Hour
	maxBody     = 4 << 20
	maxGenreLen = 100
)

var (
	spotifyIDPattern = regexp.MustCompile(`^[0-9A-Za-z]{22}$`)
	mbidPattern      = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// errNotFound: MusicBrainz has nothing under this address (404).
// errBadRequest: it refused the request (400).
var (
	errNotFound   = errors.New("not found")
	errBadRequest = errors.New("musicbrainz: status 400")
)

// Service looks up the genres, one request per step. Only one goroutine may
// use it (Run), so the rate limit holds for the whole server.
type Service struct {
	pool  *pgxpool.Pool
	log   *slog.Logger
	agent string
	base  string
	gap   time.Duration
	http  *http.Client

	last     time.Time // last request
	paused   time.Time // no request before this
	failures int

	// Now is the clock of rechecks and pauses (replaced by tests).
	Now func() time.Time
}

// New creates the service; version goes into the User-Agent.
func New(pool *pgxpool.Pool, log *slog.Logger, version string) *Service {
	return &Service{pool: pool, log: log, base: apiBase, gap: MinGap, Now: time.Now,
		agent: fmt.Sprintf("your_spoti-plusplus/%s ( %s )", version, project),
		http: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) > 3 || r.URL.Host != via[0].URL.Host {
				return errors.New("redirect to another host")
			}
			return nil
		}}}
}

// SetBaseURL points the service at another server (tests).
func (s *Service) SetBaseURL(base string, gap time.Duration) { s.base, s.gap = base, gap }

// Run works until ctx ends. It starts after a random delay, so that many
// installations do not ask at the same moment.
func (s *Service) Run(ctx context.Context) {
	wait := 30*time.Second + rand.N(90*time.Second)
	t := time.NewTimer(wait)
	defer t.Stop()
	s.log.Info("genre lookup at MusicBrainz is on")
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		did, err := s.Step(ctx)
		if err != nil && ctx.Err() == nil {
			s.log.Warn("genre lookup", "err", err)
		}
		switch {
		case s.paused.After(s.Now()):
			wait = s.paused.Sub(s.Now())
		case err != nil:
			wait = firstPause
		case did:
			wait = s.gap
		default:
			wait = idle + rand.N(time.Minute)
		}
		t.Reset(wait)
	}
}

// Step does the next piece of work with at most one request and reports
// whether there was one.
func (s *Service) Step(ctx context.Context) (bool, error) {
	if s.Now().Before(s.paused) {
		return false, nil
	}
	var artist, mbid string
	// A failed row has its checked_at in the future: not due before that.
	err := s.pool.QueryRow(ctx, `SELECT artist_id, mbid FROM artist_genre_lookups WHERE status = 'mapped'
		AND checked_at <= $1 ORDER BY checked_at, artist_id LIMIT 1`, s.Now()).Scan(&artist, &mbid)
	switch {
	case err == nil:
		return true, s.fetchGenres(ctx, artist, mbid)
	case !errors.Is(err, pgx.ErrNoRows):
		return false, err
	}
	return s.mapArtists(ctx)
}

// mapArtists finds the MusicBrainz ids of the next artists without genres.
func (s *Service) mapArtists(ctx context.Context) (bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT p.primary_artist_id FROM plays p
		LEFT JOIN artists a ON a.id = p.primary_artist_id
		LEFT JOIN artist_genre_lookups l ON l.artist_id = p.primary_artist_id
		WHERE NOT p.blacklisted AND p.primary_artist_id <> '' AND coalesce(cardinality(a.genres), 0) = 0
			AND (l.artist_id IS NULL OR (l.status = 'miss' AND l.checked_at < $1))
		GROUP BY p.primary_artist_id ORDER BY count(*) DESC, p.primary_artist_id LIMIT $2`,
		s.Now().Add(-recheck), batch)
	if err != nil {
		return false, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(ids) == 0 {
		return false, err
	}
	// Ids that are not Spotify's (local files, old imports) are not sent.
	found := map[string]string{}
	query := url.Values{"inc": {"artist-rels"}, "fmt": {"json"}}
	for _, id := range ids {
		if spotifyIDPattern.MatchString(id) {
			query.Add("resource", spotifyID+id)
		}
	}
	var refused error
	if query.Has("resource") {
		type entry struct {
			Resource  string `json:"resource"`
			Relations []struct {
				TargetType string `json:"target-type"`
				Artist     *struct {
					ID string `json:"id"`
				} `json:"artist"`
			} `json:"relations"`
		}
		// Several addresses answer with a list (unknown ones left out), a
		// single one with the object itself.
		var res struct {
			entry
			URLs []entry `json:"urls"`
		}
		switch err := s.get(ctx, "/url?"+query.Encode(), &res); {
		case errors.Is(err, errNotFound):
		case errors.Is(err, errBadRequest):
			// No answer about these artists: ask again soon, and meanwhile go
			// on with the ones after them.
			refused = err
			s.pause(0)
		case err != nil:
			return true, err
		default:
			for _, e := range append(res.URLs, res.entry) {
				id, ok := strings.CutPrefix(e.Resource, spotifyID)
				if !ok {
					continue
				}
				for _, r := range e.Relations {
					if r.TargetType == "artist" && r.Artist != nil && mbidPattern.MatchString(r.Artist.ID) {
						found[id] = r.Artist.ID
						break
					}
				}
			}
		}
	}
	// Every asked id is recorded, else the unknown ones are asked forever.
	now := s.Now()
	if refused != nil {
		now = now.Add(retryFailed - recheck)
	}
	return true, errors.Join(refused, db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		for _, id := range ids {
			status, mbid := "miss", found[id]
			if mbid != "" {
				status = "mapped"
			}
			if err := save(ctx, tx, id, mbid, status, now); err != nil {
				return err
			}
		}
		return nil
	}))
}

func save(ctx context.Context, tx pgx.Tx, artist, mbid, status string, now time.Time) error {
	_, err := tx.Exec(ctx, `INSERT INTO artist_genre_lookups (artist_id, mbid, status, checked_at)
		VALUES ($1, nullif($2, ''), $3, $4)
		ON CONFLICT (artist_id) DO UPDATE SET mbid = excluded.mbid, status = excluded.status, checked_at = excluded.checked_at`,
		artist, mbid, status, now)
	return err
}

func (s *Service) fetchGenres(ctx context.Context, artist, mbid string) error {
	var res struct {
		Genres []struct {
			Name  string `json:"name"`
			Count int    `json:"count"`
		} `json:"genres"`
	}
	if mbidPattern.MatchString(mbid) {
		if err := s.get(ctx, "/artist/"+mbid+"?inc=genres&fmt=json", &res); err != nil &&
			!errors.Is(err, errNotFound) && !errors.Is(err, errBadRequest) {
			// Due again later, so one artist cannot hold up the rest.
			if _, dbErr := s.pool.Exec(ctx, `UPDATE artist_genre_lookups SET checked_at = $2 WHERE artist_id = $1`,
				artist, s.Now().Add(retryFailed)); dbErr != nil {
				return errors.Join(err, dbErr)
			}
			return err
		}
	}
	now := s.Now()
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM artist_genres WHERE artist_id = $1`, artist); err != nil {
			return err
		}
		status := "miss"
		for _, g := range res.Genres {
			name := strings.TrimSpace(g.Name)
			if name == "" || len(name) > maxGenreLen || g.Count <= 0 {
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO artist_genres (artist_id, genre, weight) VALUES ($1, $2, $3)
				ON CONFLICT DO NOTHING`, artist, name, g.Count); err != nil {
				return err
			}
			status = "done"
		}
		return save(ctx, tx, artist, mbid, status, now)
	})
}

// get sends one request, at least gap after the one before. When MusicBrainz
// refuses or cannot be reached, the service pauses, longer every time.
func (s *Service) get(ctx context.Context, path string, out any) error {
	if wait := time.Until(s.last.Add(s.gap)); wait > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
	defer func() { s.last = time.Now() }()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", s.agent)
	req.Header.Set("Accept", "application/json")
	resp, err := s.http.Do(req)
	if err != nil {
		if ctx.Err() == nil {
			s.pause(0)
		}
		return fmt.Errorf("musicbrainz: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(out); err != nil {
			s.pause(0)
			return fmt.Errorf("musicbrainz: unreadable answer: %w", err)
		}
		s.failures = 0
		return nil
	case http.StatusNotFound:
		s.failures = 0
		return errNotFound
	case http.StatusBadRequest:
		return errBadRequest
	}
	after, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
	s.pause(time.Duration(min(after, int(maxPause/time.Second))) * time.Second)
	return fmt.Errorf("musicbrainz: status %d", resp.StatusCode)
}

// pause doubles the wait with every failure in a row, up to maxPause.
func (s *Service) pause(atLeast time.Duration) {
	wait := min(firstPause<<min(s.failures, 6), maxPause)
	s.failures++
	s.paused = s.Now().Add(max(wait, atLeast))
}
