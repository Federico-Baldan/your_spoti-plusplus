package notify

// Events about an account's own music. Everything comes from stored data:
// nothing here calls Spotify.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

const (
	recentRelease  = 30 * 24 * time.Hour // as the new releases page marks them
	heavyPlays     = 15                  // plays in heavyWindow for a new favourite
	heavyWindow    = 30 * 24 * time.Hour
	heavyHistory   = 60 * 24 * time.Hour // a younger history makes every artist new
	skipWindow     = 90 * 24 * time.Hour
	skipMinimum    = 5 // playbacks
	topSize        = 10
	topStep        = 3 // places an artist has to move to be told
	versionsAtOnce = 20
)

func key(parts ...any) string {
	s := make([]string, len(parts))
	for i, p := range parts {
		s[i] = fmt.Sprint(p)
	}
	return strings.Join(s, ":")
}

// personal queues a message to the account.
func (r *run) personal(ctx context.Context, u *db.User, event, dedupe, title, body, path string) error {
	return r.add(ctx, note{key: dedupe, event: event, user: u, title: title, body: r.withLink(body, path)})
}

// releases is the daily list of new releases of followed artists.
func (r *run) releases(ctx context.Context) error {
	return r.scheduled(ctx, "new_releases", everyDay, func(u *db.User, m mark, at time.Time) error {
		if r.NoReleases || (u.Settings.ReleasesTracking != nil && !*u.Settings.ReleasesTracking) {
			return nil
		}
		rows, err := r.pool.Query(ctx, `SELECT coalesce((SELECT string_agg(x->>'name', ', ') FROM jsonb_array_elements(r.artists) x), ''), r.name
			FROM releases r WHERE r.discovered_at > $2 AND r.discovered_at <= $3 AND r.sort_date >= $4
				AND EXISTS (SELECT 1 FROM artist_releases a JOIN followed_artists f ON f.artist_id = a.artist_id
					WHERE a.release_id = r.id AND f.user_id = $1)
			ORDER BY r.sort_date DESC, r.id`, u.ID, m.since, r.now, r.now.Add(-recentRelease))
		if err != nil {
			return err
		}
		var artists, name string
		var list []string
		if _, err := pgx.ForEachRow(rows, []any{&artists, &name}, func() error {
			list = append(list, artists+" – "+name)
			return nil
		}); err != nil || len(list) == 0 {
			return err
		}
		lang := r.lang(ctx, u)
		return r.personal(ctx, u, "new_releases", key("releases", u.ID, at.Unix()),
			text(lang, "new_releases.title", args{"n": len(list)}), lines(lang, list), "/new-releases")
	})
}

// heavy tells about an artist first heard recently and played a lot since.
func (r *run) heavy(ctx context.Context) error {
	return r.scheduled(ctx, "heavy_artist", everyDay, func(u *db.User, _ mark, _ time.Time) error {
		type artist struct {
			ID, Name string
			Plays    int
		}
		var found []artist
		err := rowsOf(ctx, r, func(a artist) error {
			found = append(found, a)
			return nil
		}, `SELECT p.primary_artist_id, a.name, count(*)::int FROM plays p JOIN artists a ON a.id = p.primary_artist_id
			WHERE p.user_id = $1 AND NOT p.blacklisted
				AND (SELECT min(played_at) FROM plays WHERE user_id = $1 AND NOT blacklisted) < $2
			GROUP BY p.primary_artist_id, a.name
			HAVING min(p.played_at) > $3 AND count(*) >= $4 ORDER BY count(*) DESC, p.primary_artist_id`,
			u.ID, r.now.Add(-heavyHistory), r.now.Add(-heavyWindow), heavyPlays)
		if err != nil {
			return err
		}
		lang := r.lang(ctx, u)
		for _, a := range found {
			if err := r.personal(ctx, u, "heavy_artist", key("heavy", u.ID, a.ID), text(lang, "heavy_artist.title", nil),
				text(lang, "heavy_artist.body", args{"artist": a.Name, "n": a.Plays}), "/artist/"+a.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// ---------- playlists ----------

type entry struct {
	ID      string     `json:"id"`
	AddedAt *time.Time `json:"added_at"`
	AddedBy string     `json:"added_by"`
}

type version struct {
	id            int64
	playlist      string
	name          string
	items, before []entry
	beforeTaken   time.Time
	shared        bool // collaborative and owned by the account
	public        bool
}

// ownMessages reports whether messages about u are read by u: all of them go
// to the server owner, who is u when it is the only account or the only admin.
// Otherwise the message must not name u's private playlists.
func (r *run) ownMessages(ctx context.Context, u *db.User) (own bool, err error) {
	err = r.pool.QueryRow(ctx, `SELECT count(*) = 1 OR (bool_or(id = $1 AND admin) AND count(*) FILTER (WHERE admin) = 1) FROM users`,
		u.ID).Scan(&own)
	return own, err
}

func counts(items []entry) map[string]int {
	m := map[string]int{}
	for _, it := range items {
		m[it.ID]++
	}
	return m
}

func duplicates(items []entry) (n int, ids []string) {
	seen := map[string]int{}
	for _, it := range items {
		seen[it.ID]++
		if seen[it.ID] == 2 {
			ids = append(ids, it.ID)
		}
		if seen[it.ID] > 1 {
			n++
		}
	}
	return n, ids
}

// trackNames are the names of the tracks, in the given order, as stored by
// the backups.
func (r *run) trackNames(ctx context.Context, ids []string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT coalesce(nullif(t.name, ''), x.id) || coalesce(' – ' ||
			(SELECT string_agg(a->>'name', ', ') FROM jsonb_array_elements(t.artists) a), '')
		FROM unnest($1::text[]) WITH ORDINALITY x(id, n) LEFT JOIN backup_tracks t ON t.id = x.id ORDER BY x.n`, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// playlists compares new backup versions with the one before.
func (r *run) playlists(ctx context.Context) error {
	for _, event := range []string{"songs_removed", "collaborator_added", "duplicates"} {
		for userID, m := range r.on[event] {
			u := r.user(userID)
			if u == nil {
				continue
			}
			versions, err := r.newVersions(ctx, u, m.cursor)
			if err != nil {
				return err
			}
			for _, v := range versions {
				if err := r.version(ctx, u, event, v); err != nil {
					return err
				}
				m.cursor = v.id
			}
			if len(versions) > 0 {
				if err := r.move(ctx, event, userID, r.now, m.cursor); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (r *run) newVersions(ctx context.Context, u *db.User, after int64) ([]version, error) {
	rows, err := r.pool.Query(ctx, `SELECT v.id, v.playlist_id, coalesce(nullif(b.name, ''), v.name), v.items, p.items, p.taken_at,
			b.collaborative AND b.owner_id = $3, b.public
		FROM playlist_versions v
		JOIN playlist_backups b USING (user_id, playlist_id)
		LEFT JOIN LATERAL (SELECT items, taken_at FROM playlist_versions p WHERE p.user_id = v.user_id
			AND p.playlist_id = v.playlist_id AND p.id < v.id ORDER BY p.id DESC LIMIT 1) p ON true
		WHERE v.user_id = $1 AND v.id > $2 ORDER BY v.id LIMIT $4`, u.ID, after, u.SpotifyID, versionsAtOnce)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (version, error) {
		var v version
		var items, before []byte
		var taken *time.Time
		if err := row.Scan(&v.id, &v.playlist, &v.name, &items, &before, &taken, &v.shared, &v.public); err != nil {
			return v, err
		}
		if taken == nil { // the first version: nothing to compare with
			return v, nil
		}
		v.beforeTaken = *taken
		return v, errors.Join(json.Unmarshal(items, &v.items), json.Unmarshal(before, &v.before))
	})
}

func (r *run) version(ctx context.Context, u *db.User, event string, v version) error {
	if v.beforeTaken.IsZero() {
		return nil
	}
	var ids []string
	n := 0
	switch event {
	case "songs_removed":
		// What the app's own cleanup moved is not gone.
		var moved []string
		if err := r.pool.QueryRow(ctx, `SELECT coalesce(array_agg(i->>'id'), '{}') FROM cleanup_actions c,
				jsonb_array_elements(c.items) i
			WHERE c.user_id = $1 AND c.source_id = $2 AND c.undone_at IS NULL AND c.created_at >= $3`,
			u.ID, v.playlist, v.beforeTaken.Add(-time.Hour)).Scan(&moved); err != nil {
			return err
		}
		now, seen := counts(v.items), map[string]bool{}
		for _, it := range v.before {
			if now[it.ID] == 0 && !seen[it.ID] && !slices.Contains(moved, it.ID) {
				seen[it.ID] = true
				ids = append(ids, it.ID)
			}
		}
		n = len(ids)
	case "collaborator_added":
		if !v.shared {
			return nil
		}
		had := counts(v.before)
		for _, it := range v.items {
			if had[it.ID] == 0 && it.AddedBy != "" && it.AddedBy != u.SpotifyID &&
				it.AddedAt != nil && it.AddedAt.After(v.beforeTaken.Add(-time.Hour)) {
				ids = append(ids, it.ID)
			}
		}
		n = len(ids)
	case "duplicates":
		was, _ := duplicates(v.before)
		is, dup := duplicates(v.items)
		if is <= was {
			return nil
		}
		old := counts(v.before)
		for _, id := range dup {
			if counts(v.items)[id] > max(old[id], 1) {
				ids = append(ids, id)
			}
		}
		n = is - was
	}
	if n == 0 {
		return nil
	}
	names, err := r.trackNames(ctx, ids)
	if err != nil {
		return err
	}
	lang := r.lang(ctx, u)
	name, path := v.name, "/backups/"+v.playlist
	own, err := r.ownMessages(ctx, u)
	if err != nil {
		return err
	}
	if !own && !v.public {
		// the address of a private playlist would open it on Spotify
		name, path = text(lang, "private_playlist", nil), "/backups"
	}
	return r.personal(ctx, u, event, key(event, v.id), text(lang, event+".title", args{"n": n, "playlist": name}),
		lines(lang, names), path)
}

// skipped tells once a week about songs in the account's own playlists that
// are mostly skipped.
func (r *run) skipped(ctx context.Context) error {
	return r.scheduled(ctx, "often_skipped", mondays, func(u *db.User, _ mark, at time.Time) error {
		type song struct {
			ID, Playlist string
			Public       bool
		}
		var found []song
		err := rowsOf(ctx, r, func(s song) error {
			found = append(found, s)
			return nil
		}, `WITH s AS (SELECT track_id FROM playback_events WHERE user_id = $1 AND item_type = 'track' AND started_at > $2
				GROUP BY track_id HAVING count(*) >= $3 AND count(*) FILTER (WHERE skipped) >= 0.7 * count(*)),
			mine AS (SELECT DISTINCT ON (v.playlist_id) v.playlist_id, b.name, b.public, v.items FROM playlist_versions v
				JOIN playlist_backups b USING (user_id, playlist_id)
				WHERE v.user_id = $1 AND b.deleted_at IS NULL AND b.readable
					AND (b.owner_id = $4 OR b.collaborative OR v.playlist_id = 'liked')
				ORDER BY v.playlist_id, v.id DESC)
			SELECT DISTINCT ON (s.track_id) s.track_id, mine.name, mine.public FROM s
			JOIN mine ON mine.items @> jsonb_build_array(jsonb_build_object('id', s.track_id))
			ORDER BY s.track_id, mine.playlist_id`, u.ID, r.now.Add(-skipWindow), skipMinimum, u.SpotifyID)
		if err != nil {
			return err
		}
		own, err := r.ownMessages(ctx, u)
		if err != nil {
			return err
		}
		lang := r.lang(ctx, u)
		var ids []string
		var playlists []string
		for _, s := range found {
			if !own && !s.Public {
				s.Playlist = text(lang, "private_playlist", nil)
			}
			fresh, err := r.once(ctx, key("skipped", u.ID, s.ID), "often_skipped", u.ID)
			if err != nil {
				return err
			}
			if fresh {
				ids, playlists = append(ids, s.ID), append(playlists, s.Playlist)
			}
		}
		if len(ids) == 0 {
			return nil
		}
		names, err := r.trackNames(ctx, ids)
		if err != nil {
			return err
		}
		for i := range names {
			names[i] = text(lang, "often_skipped.line", args{"track": names[i], "playlist": playlists[i]})
		}
		return r.personal(ctx, u, "often_skipped", key("often_skipped", u.ID, at.Unix()),
			text(lang, "often_skipped.title", args{"n": len(names)}), lines(lang, names), "/cleanup")
	})
}

// ---------- recaps ----------

// recap is the summary of the plays in [from, to); "" without plays.
func (r *run) recap(ctx context.Context, u *db.User, lang string, from, to time.Time) (string, error) {
	var plays, minutes int
	var artist, track string
	err := r.pool.QueryRow(ctx, `WITH p AS (SELECT * FROM plays WHERE user_id = $1 AND NOT blacklisted AND played_at >= $2 AND played_at < $3)
		SELECT (SELECT count(*) FROM p)::int, (SELECT coalesce(sum(duration_ms), 0) / 60000 FROM p)::int,
			coalesce((SELECT a.name FROM p JOIN artists a ON a.id = p.primary_artist_id GROUP BY a.id, a.name
				ORDER BY count(*) DESC, a.id LIMIT 1), ''),
			coalesce((SELECT t.name FROM p JOIN tracks t ON t.id = p.track_id GROUP BY t.id, t.name
				ORDER BY count(*) DESC, t.id LIMIT 1), '')`, u.ID, from, to).Scan(&plays, &minutes, &artist, &track)
	if err != nil || plays == 0 {
		return "", err
	}
	out := []string{text(lang, "recap.body", args{"plays": plays, "minutes": minutes})}
	if artist != "" {
		out = append(out, text(lang, "recap.artist", args{"artist": artist}))
	}
	if track != "" {
		out = append(out, text(lang, "recap.track", args{"track": track}))
	}
	return strings.Join(out, "\n"), nil
}

func (r *run) recaps(ctx context.Context) error {
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()) }
	for _, c := range []struct {
		event string
		on    func(time.Time) bool
		// span is the period told at the digest time at, and its name.
		span func(at time.Time) (from, to time.Time, period string)
	}{
		{"weekly", mondays, func(at time.Time) (time.Time, time.Time, string) {
			to := day(at)
			from := to.AddDate(0, 0, -7)
			return from, to, from.Format("2006-01-02") + " – " + to.AddDate(0, 0, -1).Format("2006-01-02")
		}},
		{"monthly", firstDays, func(at time.Time) (time.Time, time.Time, string) {
			to := day(at)
			from := to.AddDate(0, -1, 0)
			return from, to, from.Format("2006-01")
		}},
		{"yearly", newYearDay, func(at time.Time) (time.Time, time.Time, string) {
			to := time.Date(at.Year(), 1, 1, 0, 0, 0, 0, at.Location())
			from := to.AddDate(-1, 0, 0)
			return from, to, strconv.Itoa(from.Year())
		}},
	} {
		if err := r.scheduled(ctx, c.event, c.on, func(u *db.User, _ mark, at time.Time) error {
			lang := r.lang(ctx, u)
			from, to, period := c.span(at)
			body, err := r.recap(ctx, u, lang, from, to)
			if err != nil || body == "" {
				return err
			}
			return r.personal(ctx, u, c.event, key(c.event, u.ID, period),
				text(lang, c.event+".title", args{"period": period}), body, "/")
		}); err != nil {
			return err
		}
	}
	return r.scheduled(ctx, "on_this_day", everyDay, func(u *db.User, _ mark, at time.Time) error {
		res, err := r.stats().OnThisDay(ctx, u, at.Format("01-02"), at)
		if err != nil || len(res.Years) == 0 {
			return err
		}
		lang := r.lang(ctx, u)
		var list []string
		for _, y := range res.Years {
			track := ""
			if len(y.Tracks) > 0 {
				track = y.Tracks[0].Name
			}
			list = append(list, text(lang, "on_this_day.line", args{"year": y.Year, "plays": y.Plays, "track": track}))
		}
		return r.personal(ctx, u, "on_this_day", key("onthisday", u.ID, at.Format("2006-01-02")),
			text(lang, "on_this_day.title", nil), lines(lang, list), "/on-this-day")
	})
}

// top tells who entered, climbed or fell in Spotify's top artists of the last
// weeks, between the two newest stored lists.
func (r *run) top(ctx context.Context) error {
	type artist struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	for userID, m := range r.on["top_changes"] {
		u := r.user(userID)
		if u == nil {
			continue
		}
		rows, err := r.pool.Query(ctx, `SELECT id, items FROM spotify_top_snapshots
			WHERE user_id = $1 AND kind = 'artists' AND time_range = 'short_term' ORDER BY id DESC LIMIT 2`, userID)
		if err != nil {
			return err
		}
		var ids []int64
		var lists [][]artist
		var id int64
		var raw []byte
		if _, err := pgx.ForEachRow(rows, []any{&id, &raw}, func() error {
			var list []artist
			ids = append(ids, id)
			err := json.Unmarshal(raw, &list)
			lists = append(lists, list)
			return err
		}); err != nil {
			return err
		}
		if len(ids) == 0 || ids[0] <= m.cursor {
			continue
		}
		if len(ids) == 2 {
			now, before := lists[0], lists[1]
			place := map[string]int{}
			for i, a := range before {
				place[a.ID] = i
			}
			var entered, up, down []string
			for i, a := range now {
				old, was := place[a.ID]
				switch {
				case i < topSize && (!was || old >= topSize):
					entered = append(entered, a.Name)
				case was && i < topSize && old-i >= topStep:
					up = append(up, a.Name)
				case was && old < topSize && (i >= topSize || i-old >= topStep):
					down = append(down, a.Name)
				}
			}
			// Gone from the list altogether.
			for i, a := range before {
				if i < topSize && !slices.ContainsFunc(now, func(n artist) bool { return n.ID == a.ID }) {
					down = append(down, a.Name)
				}
			}
			lang := r.lang(ctx, u)
			var body []string
			for _, c := range []struct {
				text  string
				names []string
			}{{"top_changes.new", entered}, {"top_changes.up", up}, {"top_changes.down", down}} {
				if len(c.names) > 0 {
					body = append(body, text(lang, c.text, args{"names": strings.Join(c.names, ", ")}))
				}
			}
			if len(body) > 0 {
				if err := r.personal(ctx, u, "top_changes", key("top", ids[0]), text(lang, "top_changes.title", nil),
					strings.Join(body, "\n"), "/spotify-top"); err != nil {
					return err
				}
			}
		}
		if err := r.move(ctx, "top_changes", userID, r.now, ids[0]); err != nil {
			return err
		}
	}
	return nil
}
