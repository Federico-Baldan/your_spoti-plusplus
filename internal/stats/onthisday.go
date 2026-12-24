package stats

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

// ErrBadDate: the requested day is no MM-DD.
var ErrBadDate = errors.New("date: MM-DD expected")

// onThisDayYears bounds the years looked at (one query each).
const onThisDayYears = 50

// DayName is an artist or album in the answer of GET /api/on-this-day.
type DayName struct {
	ID     string          `json:"id"`
	Name   string          `json:"name"`
	Images json.RawMessage `json:"images,omitempty"` // Spotify image list
}

// DayTrack is a track of one day.
type DayTrack struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Artists []DayName `json:"artists"`
	Album   DayName   `json:"album"`
	Count   int       `json:"count"`
}

// DayArtist is an artist (primary artist of the plays) of one day.
type DayArtist struct {
	DayName
	Count int `json:"count"`
}

// OnThisDayYear is the same day in one earlier year.
type OnThisDayYear struct {
	Year       int         `json:"year"`
	YearsAgo   int         `json:"yearsAgo"`
	Date       string      `json:"date"` // differs for 29 February
	Plays      int         `json:"plays"`
	DurationMs int64       `json:"durationMs"`
	Tracks     []DayTrack  `json:"tracks"`  // top 3
	Artists    []DayArtist `json:"artists"` // top 3
	// NewArtists were heard for the first time on record that day (max 10).
	NewArtists []DayArtist `json:"newArtists"`
	TrackIDs   []string    `json:"trackIds"` // in the order first played, max 100
}

// OnThisDay is the answer of GET /api/on-this-day.
type OnThisDay struct {
	Date     string `json:"date"` // MM-DD
	Timezone string `json:"timezone"`
	// Since is the day of the first play on record (nil without plays).
	Since       *string         `json:"since"`
	HasFullYear bool            `json:"hasFullYear"`
	Years       []OnThisDayYear `json:"years"` // newest first, only with plays
}

// Parameters: $1 user id, $2 start of the day, $3 start of the next day.
const onThisDaySQL = `WITH d AS (
	SELECT track_id, album_id, primary_artist_id, played_at, duration_ms FROM plays
	WHERE user_id = $1 AND NOT blacklisted AND played_at >= $2 AND played_at < $3),
a AS (
	SELECT primary_artist_id AS id, count(*) AS n, sum(duration_ms) AS ms FROM d GROUP BY primary_artist_id),
ar AS (
	SELECT a.id, a.n, a.ms, coalesce(x.name, '') AS name, coalesce(x.images, '[]'::jsonb) AS images
	FROM a LEFT JOIN artists x ON x.id = a.id),
t AS (
	SELECT track_id AS id, max(album_id) AS album_id, count(*) AS n, sum(duration_ms) AS ms, min(played_at) AS first
	FROM d GROUP BY track_id)
SELECT count(*), coalesce(sum(duration_ms), 0)::bigint,
	(SELECT coalesce(jsonb_agg(jsonb_build_object('id', q.id, 'name', coalesce(tr.name, ''), 'count', q.n,
			'album', jsonb_build_object('id', q.album_id, 'name', coalesce(al.name, ''), 'images', coalesce(al.images, '[]'::jsonb)),
			'artists', (SELECT coalesce(jsonb_agg(jsonb_build_object('id', x.id, 'name', x.name) ORDER BY u.ord), '[]'::jsonb)
				FROM unnest(tr.artist_ids) WITH ORDINALITY AS u(id, ord) JOIN artists x ON x.id = u.id))
			ORDER BY q.n DESC, q.ms DESC, q.id COLLATE "C"), '[]'::jsonb)
		FROM (SELECT * FROM t ORDER BY n DESC, ms DESC, id COLLATE "C" LIMIT 3) q
		LEFT JOIN tracks tr ON tr.id = q.id LEFT JOIN albums al ON al.id = q.album_id),
	(SELECT coalesce(jsonb_agg(jsonb_build_object('id', q.id, 'name', q.name, 'images', q.images, 'count', q.n)
			ORDER BY q.n DESC, q.ms DESC, q.id COLLATE "C"), '[]'::jsonb)
		FROM (SELECT * FROM ar ORDER BY n DESC, ms DESC, id COLLATE "C" LIMIT 3) q),
	(SELECT coalesce(jsonb_agg(jsonb_build_object('id', q.id, 'name', q.name, 'images', q.images, 'count', q.n)
			ORDER BY q.n DESC, q.ms DESC, q.id COLLATE "C"), '[]'::jsonb)
		FROM (SELECT * FROM ar WHERE NOT EXISTS (SELECT 1 FROM plays p WHERE p.user_id = $1
				AND p.primary_artist_id = ar.id AND NOT p.blacklisted AND p.played_at < $2)
			ORDER BY n DESC, ms DESC, id COLLATE "C" LIMIT 10) q),
	(SELECT coalesce(jsonb_agg(q.id ORDER BY q.first, q.id), '[]'::jsonb)
		FROM (SELECT id, first FROM t ORDER BY first, id LIMIT 100) q)
FROM d`

// OnThisDay returns what was played on a day (MM-DD, "" = today) in each
// earlier year, in the user's timezone. 29 February is the 28th in other
// years.
func (s *Service) OnThisDay(ctx context.Context, u *db.User, date string, now time.Time) (*OnThisDay, error) {
	tz := s.tz(u)
	loc, err := time.LoadLocation(tz)
	if err != nil {
		tz, loc = "UTC", time.UTC
	}
	today := now.In(loc)
	if date == "" {
		date = today.Format("01-02")
	}
	day, err := time.Parse("01-02", date) // year 0 is a leap year
	if err != nil || len(date) != 5 {
		return nil, ErrBadDate
	}
	res := &OnThisDay{Date: date, Timezone: tz, Years: []OnThisDayYear{}}

	var first *time.Time
	if err := s.Pool.QueryRow(ctx, `SELECT min(played_at) FROM plays WHERE user_id = $1 AND NOT blacklisted`, u.ID).Scan(&first); err != nil {
		return nil, err
	}
	if first == nil {
		return res, nil
	}
	since := first.In(loc).Format(dayLayout)
	res.Since = &since
	res.HasFullYear = since <= today.AddDate(-1, 0, 0).Format(dayLayout)

	from := max(first.In(loc).Year(), today.Year()-onThisDayYears)
	for year := today.Year() - 1; year >= from; year-- {
		d := day.Day()
		if day.Month() == time.February && d == 29 && time.Date(year, time.February, 29, 12, 0, 0, 0, loc).Month() != time.February {
			d = 28
		}
		// Midnight to midnight: a day may have 23 or 25 hours.
		start := time.Date(year, day.Month(), d, 0, 0, 0, 0, loc)
		end := time.Date(year, day.Month(), d+1, 0, 0, 0, 0, loc)
		y := OnThisDayYear{Year: year, YearsAgo: today.Year() - year, Date: start.Format(dayLayout)}
		err := s.Pool.QueryRow(ctx, onThisDaySQL, u.ID, start, end).Scan(&y.Plays, &y.DurationMs,
			&y.Tracks, &y.Artists, &y.NewArtists, &y.TrackIDs)
		if err != nil {
			return nil, err
		}
		if y.Plays > 0 {
			res.Years = append(res.Years, y)
		}
	}
	return res, nil
}
