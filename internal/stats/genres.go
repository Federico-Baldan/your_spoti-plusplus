package stats

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

// Genres come from the primary artist of a play: its Spotify genres, else the
// three MusicBrainz genres with the most votes. A play counts once in every
// genre, so the shares add up to more than 100 %.

// genreCTE follows playsCTE. $5 = use the MusicBrainz genres.
const genreCTE = `g AS (SELECT a.id AS artist_id, x.genre
	FROM (SELECT DISTINCT primary_artist_id AS id FROM p) d JOIN artists a ON a.id = d.id
	CROSS JOIN LATERAL (
		SELECT unnest(a.genres) AS genre
		UNION
		(SELECT m.genre FROM artist_genres m WHERE $5::boolean AND cardinality(a.genres) = 0 AND m.artist_id = a.id
			ORDER BY m.weight DESC, m.genre LIMIT 3)
	) x WHERE x.genre <> '')`

// timelineGenres is the number of lines of the genre timeline.
const timelineGenres = 6

// GenreTotal counts plays and their listening time.
type GenreTotal struct {
	Count      int64 `json:"count"`
	DurationMs int64 `json:"duration_ms"`
}

// GenreArtist is an artist of a genre with its plays.
type GenreArtist struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Count      int64  `json:"count"`
	DurationMs int64  `json:"duration_ms"`
}

// Genre is one entry of the genre ranking.
type Genre struct {
	Genre      string        `json:"genre"`
	Count      int64         `json:"count"`
	DurationMs int64         `json:"duration_ms"`
	Artists    []GenreArtist `json:"artists"` // the three most played
}

// TopGenresResult is the answer of GET /api/genres/top.
type TopGenresResult struct {
	Genres     []Genre    `json:"genres"`
	GenreCount int        `json:"genreCount"` // all genres of the period
	Total      GenreTotal `json:"total"`      // all plays of the period
	Covered    GenreTotal `json:"covered"`    // plays with at least one genre
	// MusicBrainz: the lookup is on. Pending: artists of the period it has
	// not asked for yet.
	MusicBrainz bool `json:"musicbrainz"`
	Pending     int  `json:"pending"`
}

// sortColumn is the aggregate the user's metric ranks by.
func sortColumn(u *db.User) string {
	if sortByCount(u) {
		return "cnt"
	}
	return "dur"
}

// TopGenres ranks the genres of the period.
func (s *Service) TopGenres(ctx context.Context, u *db.User, start, end time.Time, nb, offset int) (*TopGenresResult, error) {
	by := sortColumn(u)
	raw, err := s.jsonValue(ctx, `WITH `+playsCTE+`, `+genreCTE+`,
		s AS (SELECT g.genre, count(*) AS cnt, sum(p.duration_ms) AS dur FROM p JOIN g ON g.artist_id = p.primary_artist_id GROUP BY g.genre),
		top AS (SELECT * FROM s ORDER BY `+by+` DESC, genre COLLATE "C" OFFSET $6 LIMIT $7),
		r AS (SELECT g.genre, p.primary_artist_id AS id, count(*) AS cnt, sum(p.duration_ms) AS dur
			FROM p JOIN g ON g.artist_id = p.primary_artist_id WHERE g.genre IN (SELECT genre FROM top)
			GROUP BY g.genre, p.primary_artist_id),
		rk AS (SELECT r.*, row_number() OVER (PARTITION BY genre ORDER BY `+by+` DESC, id COLLATE "C") AS n FROM r)
		SELECT jsonb_build_object(
			'genres', coalesce((SELECT jsonb_agg(jsonb_build_object('genre', top.genre, 'count', top.cnt, 'duration_ms', top.dur,
				'artists', (SELECT jsonb_agg(jsonb_build_object('id', rk.id, 'name', a.name, 'count', rk.cnt, 'duration_ms', rk.dur) ORDER BY rk.n)
					FROM rk JOIN artists a ON a.id = rk.id WHERE rk.genre = top.genre AND rk.n <= 3))
				ORDER BY top.`+by+` DESC, top.genre COLLATE "C") FROM top), '[]'::jsonb),
			'genreCount', (SELECT count(*) FROM s),
			'total', (SELECT jsonb_build_object('count', count(*), 'duration_ms', coalesce(sum(duration_ms), 0)) FROM p),
			'covered', (SELECT jsonb_build_object('count', count(*), 'duration_ms', coalesce(sum(duration_ms), 0)) FROM p
				WHERE primary_artist_id IN (SELECT artist_id FROM g)),
			'pending', CASE WHEN $5::boolean THEN (SELECT count(*) FROM (SELECT DISTINCT primary_artist_id AS id FROM p) d
				LEFT JOIN artists a ON a.id = d.id LEFT JOIN artist_genre_lookups l ON l.artist_id = d.id
				WHERE coalesce(cardinality(a.genres), 0) = 0 AND (l.artist_id IS NULL OR l.status = 'mapped')) ELSE 0 END)`,
		append(s.rangeArgs(u, start, end), s.MusicBrainz, offset, nb)...)
	if err != nil {
		return nil, err
	}
	res := &TopGenresResult{MusicBrainz: s.MusicBrainz}
	return res, json.Unmarshal(raw, res)
}

// GenreTimeline is per time bucket the value (plays or listening time) of the
// leading genres of the period and the total of all plays.
func (s *Service) GenreTimeline(ctx context.Context, u *db.User, start, end time.Time, ts TimeSplit) (json.RawMessage, error) {
	b := newBucket(ts)
	on := "true"
	group := "t.total"
	for i, c := range b.cols {
		if i == 0 {
			on = "v." + c + " = t." + c
		} else {
			on += " AND v." + c + " = t." + c
		}
		group += ", t." + c
	}
	value := sumExpr(u)
	sql := `WITH ` + playsCTE + `, ` + genreCTE + `,
		top AS (SELECT g.genre FROM p JOIN g ON g.artist_id = p.primary_artist_id GROUP BY g.genre
			ORDER BY sum(` + value + `) DESC, g.genre COLLATE "C" LIMIT $6),
		t AS (SELECT ` + b.list("", true) + `sum(` + value + `) AS total FROM p ` + b.groupBy("") + ` HAVING count(*) > 0),
		v AS (SELECT ` + b.list("p.", true) + `g.genre, sum(` + value + `) AS n FROM p JOIN g ON g.artist_id = p.primary_artist_id
			WHERE g.genre IN (SELECT genre FROM top) GROUP BY ` + b.list("p.", true) + `g.genre)
		SELECT jsonb_build_object('_id', ` + b.id("t.") + `,
			'genres', coalesce(jsonb_object_agg(v.genre, v.n) FILTER (WHERE v.genre IS NOT NULL), '{}'::jsonb), 'total', t.total)
		FROM t LEFT JOIN v ON ` + on + ` GROUP BY ` + group + ` ` + b.orderBy("t.")
	return s.jsonRows(ctx, sql, append(s.rangeArgs(u, start, end), s.MusicBrainz, timelineGenres)...)
}

// GenreArtists are the most played artists of one genre.
func (s *Service) GenreArtists(ctx context.Context, u *db.User, genre string, start, end time.Time, nb int) ([]GenreArtist, error) {
	raw, err := s.jsonRows(ctx, `WITH `+playsCTE+`, `+genreCTE+`,
		r AS (SELECT p.primary_artist_id AS id, count(*) AS cnt, sum(p.duration_ms) AS dur
			FROM p JOIN g ON g.artist_id = p.primary_artist_id AND g.genre = $6 GROUP BY p.primary_artist_id)
		SELECT jsonb_build_object('id', r.id, 'name', a.name, 'count', r.cnt, 'duration_ms', r.dur)
		FROM r JOIN artists a ON a.id = r.id ORDER BY r.`+sortColumn(u)+` DESC, r.id COLLATE "C" LIMIT $7`,
		append(s.rangeArgs(u, start, end), s.MusicBrainz, genre, nb)...)
	if err != nil {
		return nil, err
	}
	out := []GenreArtist{}
	return out, json.Unmarshal(raw, &out)
}
