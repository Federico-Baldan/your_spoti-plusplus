package stats

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

// Spoken audio (podcast episodes and audiobooks) is kept apart from the music
// statistics, which only read plays. Two sources:
//
//   - streaming_history (Spotify data export): the listened time of every
//     entry, used up to the newest entry of the extended export.
//   - playback_events (skip tracker): episodes that started after that. The
//     position is not listened time: an episode resumes in the middle and can
//     be moved, so it is the distance travelled, at most the time observed.
//
// Parameters: $1 user id, $2 start, $3 end, $4 kind (” = all).
const spokenCTE = `cutoff AS (
	SELECT max(ts) AS ts FROM streaming_history WHERE user_id = $1 AND format = 'full-privacy'),
spoken AS (
	SELECT h.ts AS at, h.ms_played::bigint AS ms, h.item_type AS kind, coalesce(split_part(h.uri, ':', 2), '') AS uri_type,
		coalesce(split_part(h.uri, ':', 3), '') AS id, coalesce(h.episode_name, '') AS name, coalesce(h.show_name, '') AS show
	FROM streaming_history h
	WHERE h.user_id = $1 AND h.item_type IN ('episode', 'audiobook') AND h.ms_played > 0
		AND h.ts >= $2 AND h.ts < $3 AND $4::text IN ('', h.item_type)
	UNION ALL
	SELECT e.ended_at, l.ms, 'episode', 'episode', e.track_id,
		coalesce(e.state_start->'item'->>'name', ''), coalesce(e.state_start->'item'->'show'->>'name', '')
	FROM playback_events e
	CROSS JOIN LATERAL (SELECT coalesce((e.state_start->>'progress_ms')::bigint, 0) AS pos) s
	CROSS JOIN LATERAL (SELECT e.started_at + s.pos * interval '1 millisecond' AS seen) f
	CROSS JOIN LATERAL (SELECT greatest(0, least(e.progress_ms - s.pos,
		(extract(epoch FROM e.ended_at - f.seen) * 1000)::bigint - e.paused_ms)) AS ms) l
	CROSS JOIN cutoff c
	WHERE e.user_id = $1 AND e.item_type = 'episode' AND l.ms > 0 AND (c.ts IS NULL OR f.seen > c.ts)
		AND e.ended_at >= $2 AND e.ended_at < $3 AND $4::text IN ('', 'episode'))`

// SpokenSummary is the answer of GET /api/podcasts/summary.
type SpokenSummary struct {
	Ms       int64 `json:"ms"`       // time listened to spoken audio
	Episodes int   `json:"episodes"` // episodes and audiobook chapters
	Shows    int   `json:"shows"`    // podcasts and audiobooks
	// MusicMs is the music of the same range, for comparison: the sum of the
	// track lengths, as everywhere in the statistics.
	MusicMs int64 `json:"musicMs"`
	// Ever: there is spoken audio at any time.
	Ever bool `json:"ever"`
	// ImportedUntil is the newest entry of the imported extended history.
	ImportedUntil *time.Time `json:"importedUntil"`
}

// SpokenShow is a podcast or audiobook. The data export has no show ids, so
// shows are told apart by name ("" = unknown).
type SpokenShow struct {
	Name         string    `json:"name"`
	Kind         string    `json:"kind"`
	Episodes     int       `json:"episodes"`
	Ms           int64     `json:"ms"`
	LastPlayedAt time.Time `json:"lastPlayedAt"`
}

// SpokenEpisode is a podcast episode or an audiobook chapter.
type SpokenEpisode struct {
	Name         string    `json:"name"`
	Show         string    `json:"show"`
	Kind         string    `json:"kind"`
	Ms           int64     `json:"ms"`
	LastPlayedAt time.Time `json:"lastPlayedAt"`
	URL          string    `json:"url"` // on open.spotify.com, "" without id
}

// episodeKey tells episodes apart: by id; chapters of one audiobook may only
// carry the id of the book.
const episodeKey = `kind, id, CASE WHEN id = '' OR kind = 'audiobook' THEN name ELSE '' END`

// SpokenSummary totals the spoken audio of [start, end).
func (s *Service) SpokenSummary(ctx context.Context, u *db.User, start, end time.Time, kind string) (*SpokenSummary, error) {
	var r SpokenSummary
	err := s.Pool.QueryRow(ctx, `WITH `+spokenCTE+`
		SELECT coalesce(sum(ms), 0)::bigint,
			(SELECT count(*) FROM (SELECT 1 FROM spoken GROUP BY `+episodeKey+`) e),
			count(DISTINCT (kind, show)),
			(SELECT coalesce(sum(duration_ms), 0)::bigint FROM plays
				WHERE user_id = $1 AND NOT blacklisted AND played_at >= $2 AND played_at < $3),
			EXISTS (SELECT 1 FROM streaming_history
					WHERE user_id = $1 AND item_type IN ('episode', 'audiobook') AND ms_played > 0)
				OR EXISTS (SELECT 1 FROM playback_events WHERE user_id = $1 AND item_type = 'episode'
					AND progress_ms > coalesce((state_start->>'progress_ms')::bigint, 0)),
			(SELECT ts FROM cutoff)
		FROM spoken`, u.ID, start, end, kind).Scan(&r.Ms, &r.Episodes, &r.Shows, &r.MusicMs, &r.Ever, &r.ImportedUntil)
	if err != nil {
		return nil, err
	}
	if r.ImportedUntil != nil {
		t := r.ImportedUntil.UTC()
		r.ImportedUntil = &t
	}
	return &r, nil
}

// SpokenTimeline is, per bucket in the user's timezone, count = time of spoken
// audio and music = time of music.
func (s *Service) SpokenTimeline(ctx context.Context, u *db.User, start, end time.Time, ts TimeSplit, kind string) (json.RawMessage, error) {
	b := newBucket(ts)
	sql := `WITH ` + spokenCTE + `,
		x AS (SELECT at, ms, 0::bigint AS music FROM spoken
			UNION ALL SELECT played_at, 0, duration_ms FROM plays
				WHERE user_id = $1 AND NOT blacklisted AND played_at >= $2 AND played_at < $3),
		p AS (SELECT x.ms, x.music, extract(year FROM l.t)::int AS year, extract(month FROM l.t)::int AS month,
				extract(day FROM l.t)::int AS day, extract(hour FROM l.t)::int AS hour, ys_week(l.t) AS week
			FROM x CROSS JOIN LATERAL (SELECT x.at AT TIME ZONE $5::text AS t) l)
		SELECT jsonb_build_object('_id', ` + b.id("") + `, 'count', sum(ms), 'music', sum(music))
		FROM p ` + b.groupBy("") + ` HAVING count(*) > 0 ` + b.orderBy("")
	return s.jsonRows(ctx, sql, u.ID, start, end, kind, s.tz(u))
}

// SpokenShows ranks podcasts and audiobooks by time listened.
func (s *Service) SpokenShows(ctx context.Context, u *db.User, start, end time.Time, kind string, nb, offset int) ([]SpokenShow, error) {
	rows, err := s.Pool.Query(ctx, `WITH `+spokenCTE+`
		SELECT show, kind, count(DISTINCT (id, CASE WHEN id = '' OR kind = 'audiobook' THEN name ELSE '' END)),
			sum(ms)::bigint AS total, max(at)
		FROM spoken GROUP BY show, kind ORDER BY total DESC, show COLLATE "C", kind LIMIT $5 OFFSET $6`,
		u.ID, start, end, kind, nb, offset)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (SpokenShow, error) {
		var x SpokenShow
		err := row.Scan(&x.Name, &x.Kind, &x.Episodes, &x.Ms, &x.LastPlayedAt)
		x.LastPlayedAt = x.LastPlayedAt.UTC()
		return x, err
	})
	if out == nil {
		out = []SpokenShow{}
	}
	return out, err
}

// SpokenEpisodes ranks episodes and chapters by time listened; show != nil
// keeps those of one show.
func (s *Service) SpokenEpisodes(ctx context.Context, u *db.User, start, end time.Time, kind string, show *string, nb, offset int) ([]SpokenEpisode, error) {
	rows, err := s.Pool.Query(ctx, `WITH `+spokenCTE+`
		SELECT max(name), max(show), kind, sum(ms)::bigint AS total, max(at), id, max(uri_type)
		FROM spoken WHERE $7::text IS NULL OR show = $7
		GROUP BY `+episodeKey+` ORDER BY total DESC, max(name) COLLATE "C", id COLLATE "C" LIMIT $5 OFFSET $6`,
		u.ID, start, end, kind, nb, offset, show)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (SpokenEpisode, error) {
		var x SpokenEpisode
		var id, uriType string
		err := row.Scan(&x.Name, &x.Show, &x.Kind, &x.Ms, &x.LastPlayedAt, &id, &uriType)
		x.LastPlayedAt = x.LastPlayedAt.UTC()
		x.URL = spotifyPage(uriType, id)
		return x, err
	})
	if out == nil {
		out = []SpokenEpisode{}
	}
	return out, err
}

// spotifyPage links an episode, chapter or audiobook ("" without a plain id).
func spotifyPage(typ, id string) string {
	switch typ {
	case "episode", "chapter", "audiobook":
	default:
		return ""
	}
	if id == "" {
		return ""
	}
	for _, c := range id {
		if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9') {
			return ""
		}
	}
	return "https://open.spotify.com/" + typ + "/" + id
}
