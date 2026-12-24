package notify_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

// jump sets the clock, with both accounts in sync.
func (e *env) jump(to string) {
	e.t.Helper()
	e.later(at(to).Sub(e.now))
}

// plays stores n plays of the track, one per hour from the start.
func (e *env) plays(u *db.User, track, artist string, start time.Time, n int) {
	e.t.Helper()
	for i := range n {
		e.exec(`INSERT INTO plays (user_id, track_id, album_id, primary_artist_id, artist_ids, played_at, duration_ms, source)
			VALUES ($1, $2, 'al', $3, ARRAY[$3], $4, 180000, 'live')`, u.ID, track, artist, start.Add(time.Duration(i)*time.Hour))
	}
}

func (e *env) catalog() {
	e.t.Helper()
	e.exec(`INSERT INTO artists (id, name) VALUES ('a1', 'Alpha'), ('a2', 'Beta')`)
	e.exec(`INSERT INTO tracks (id, name, album_id, artist_ids) VALUES ('t1', 'One', 'al', '{a1}'), ('t2', 'Two', 'al', '{a2}')`)
}

func TestNewReleasesDigest(t *testing.T) {
	e := newEnv(t)
	release := func(id, name, artist, date string, found time.Time) {
		e.exec(`INSERT INTO releases (id, name, album_type, artists, release_date, release_date_precision, sort_date, discovered_at)
			VALUES ($1, $2, 'album', jsonb_build_array(jsonb_build_object('id', $3::text, 'name', 'Artist ' || $3)), $4::text, 'day', $4::text::date, $5)`,
			id, name, artist, date, found)
		e.exec(`INSERT INTO artist_releases (artist_id, release_id, album_group) VALUES ($1, $2, 'album')`, artist, id)
	}
	e.exec(`INSERT INTO followed_artists (user_id, artist_id) VALUES ($1, 'mine'), ($2, 'theirs')`, e.admin.ID, e.user.ID)
	release("r0", "Found before", "mine", "2027-03-01", e.now.Add(-time.Hour))
	e.quiet("baseline")
	release("r1", "Fresh Album", "mine", "2027-03-09", e.now.Add(time.Hour))
	release("r2", "Old Album", "mine", "2020-01-01", e.now.Add(time.Hour))
	release("r3", "Not Followed", "theirs", "2027-03-09", e.now.Add(time.Hour))
	e.later(2 * time.Hour)
	e.quiet("waits for the digest time")
	e.later(19 * time.Hour) // next day 09:00
	m := e.one("digest", "Fresh Album", "Artist mine")
	lacks(t, "only new ones of followed artists", m, "Found before", "Old Album", "Not Followed")
	e.later(24 * time.Hour)
	e.quiet("nothing new")

	// switched off for the account: nothing, although others keep the cache filled
	e.exec(`UPDATE users SET settings = settings || '{"releasesTracking": false}' WHERE id = $1`, e.admin.ID)
	release("r4", "While Off", "mine", "2027-03-11", e.now.Add(time.Hour))
	e.later(24 * time.Hour)
	e.quiet("switched off")
}

func TestHeavyNewArtist(t *testing.T) {
	e := newEnv(t)
	e.catalog()
	e.events(e.user, map[string]bool{"heavy_artist": true})
	e.plays(e.user, "t1", "a1", e.now.Add(-90*24*time.Hour), 30) // long known
	e.quiet("baseline")
	e.plays(e.user, "t2", "a2", e.now.Add(-10*24*time.Hour), 15)
	e.later(24 * time.Hour)
	m := e.one("new favourite", "Beta", "15")
	lacks(t, "old artist", m, "Alpha")
	e.later(24 * time.Hour)
	e.quiet("once per artist")
}

type item struct {
	ID      string `json:"id"`
	AddedAt string `json:"added_at,omitempty"`
	AddedBy string `json:"added_by,omitempty"`
}

// version stores a backup version of the playlist.
func (e *env) version(u *db.User, playlist string, items ...item) {
	e.t.Helper()
	b, _ := json.Marshal(items)
	e.exec(`INSERT INTO playlist_backups (user_id, playlist_id, name, owner_id, collaborative, public) VALUES ($1, $2, 'Road Trip', $3, $2 = 'shared', true)
		ON CONFLICT DO NOTHING`, u.ID, playlist, u.SpotifyID)
	e.exec(`INSERT INTO playlist_versions (user_id, playlist_id, name, taken_at, track_count, items, first)
		VALUES ($1, $2, 'Road Trip', $3, $4, $5, NOT EXISTS (SELECT 1 FROM playlist_versions WHERE user_id = $1 AND playlist_id = $2))`,
		u.ID, playlist, e.now, len(items), b)
}

func TestPlaylistChanges(t *testing.T) {
	e := newEnv(t)
	e.events(e.user, map[string]bool{"songs_removed": true, "collaborator_added": true, "duplicates": true})
	e.exec(`INSERT INTO backup_tracks (id, name) VALUES ('t1', 'One'), ('t2', 'Two'), ('t3', 'Three')`)
	e.version(e.user, "p", item{ID: "t1"}, item{ID: "t2"}, item{ID: "t3"})
	e.version(e.user, "shared", item{ID: "t1"})
	e.quiet("baseline")

	e.later(time.Hour)
	// t2 moved by the app's cleanup, t3 removed by someone
	e.exec(`INSERT INTO cleanup_actions (user_id, source_id, items, created_at) VALUES ($1, 'p', '[{"id":"t2"}]', $2)`, e.user.ID, e.now)
	e.version(e.user, "p", item{ID: "t1"})
	m := e.one("removed", "Road Trip", "Three")
	lacks(t, "cleanup is not a loss", m, "Two")

	e.later(time.Hour)
	now := e.now.Add(-time.Minute).Format(time.RFC3339)
	e.version(e.user, "shared", item{ID: "t1"}, item{ID: "t2", AddedBy: "friend", AddedAt: now},
		item{ID: "t3", AddedBy: e.user.SpotifyID, AddedAt: now})
	m = e.one("collaborator", "Road Trip", "Two")
	lacks(t, "own additions", m, "Three")

	e.later(time.Hour)
	e.version(e.user, "p", item{ID: "t1"}, item{ID: "t1"})
	e.one("duplicate", "Road Trip", "One")
	e.later(time.Hour)
	e.version(e.user, "p", item{ID: "t1"}, item{ID: "t1"}, item{ID: "t3"})
	e.quiet("no new duplicate")
}

func TestOftenSkippedSongs(t *testing.T) {
	e := newEnv(t)
	e.catalog()
	e.events(e.user, map[string]bool{"often_skipped": true})
	e.version(e.user, "p", item{ID: "t1"}, item{ID: "t2"})
	e.exec(`INSERT INTO backup_tracks (id, name) VALUES ('t1', 'One'), ('t2', 'Two')`)
	listen := func(track string, skipped, kept int) {
		for i := range skipped + kept {
			e.exec(`INSERT INTO playback_events (user_id, track_id, started_at, ended_at, progress_ms, duration_ms, skipped, end_reason)
				VALUES ($1, $2, $3, $3, 1, 2, $4, 'skipped')`, e.user.ID, track, e.now.Add(-time.Duration(i+1)*time.Hour), i < skipped)
		}
	}
	e.quiet("baseline")
	listen("t1", 4, 1)
	listen("t2", 1, 5)
	e.later(7 * 24 * time.Hour)
	m := e.one("skipped often", "One", "Road Trip")
	lacks(t, "mostly heard", m, "Two")
	e.later(7 * 24 * time.Hour)
	e.quiet("once per song")
}

// All messages go to the server owner: the name of another account's private
// playlist is not in them, nor its address (which would open it on Spotify).
func TestPrivatePlaylistNamesStayWithTheirOwner(t *testing.T) {
	e := newEnv(t)
	e.catalog()
	e.exec(`INSERT INTO backup_tracks (id, name) VALUES ('t1', 'One'), ('t2', 'Two')`)
	e.events(e.user, map[string]bool{"songs_removed": true, "often_skipped": true})
	e.events(e.admin, map[string]bool{"songs_removed": true})
	for _, u := range []*db.User{e.user, e.admin} {
		e.version(u, "secretid", item{ID: "t1"}, item{ID: "t2"})
	}
	e.exec(`UPDATE playlist_backups SET public = false`)
	e.quiet("baseline")

	e.later(time.Hour)
	e.version(e.user, "secretid", item{ID: "t1"})
	m := e.one("another account", "a private playlist", "Two")
	lacks(t, "another account", m, "Road Trip", "secretid")

	for i := range 5 {
		e.exec(`INSERT INTO playback_events (user_id, track_id, started_at, ended_at, progress_ms, duration_ms, skipped, end_reason)
			VALUES ($1, 't1', $2, $2, 1, 2, true, 'skipped')`, e.user.ID, e.now.Add(-time.Duration(i+1)*time.Minute))
	}
	e.later(7 * 24 * time.Hour)
	m = e.one("often skipped", "One (in a private playlist)")
	lacks(t, "often skipped", m, "Road Trip", "secretid")

	// the only admin runs the server: the messages are their own
	e.later(time.Hour)
	e.version(e.admin, "secretid", item{ID: "t1"})
	e.one("own", "Road Trip", "/backups/secretid")
}

func TestRecaps(t *testing.T) {
	e := newEnv(t)
	e.catalog()
	e.events(e.user, map[string]bool{"weekly": true, "monthly": true, "yearly": true})
	e.plays(e.admin, "t2", "a2", at("2027-03-10T10:00:00Z"), 3)
	e.quiet("baseline: the past week is not sent at once")
	e.plays(e.user, "t1", "a1", at("2027-03-10T13:00:00Z"), 4)
	e.jump("2027-03-15T09:05:00Z") // Monday
	m := e.one("week", "Alpha", "One", "4 plays", "12 minutes")
	lacks(t, "only the own listening", m, "Beta")
	e.quiet("once")
	// the last week of March was silent, so: the month only
	e.jump("2027-04-01T09:05:00Z")
	e.one("month", "2027-03", "Alpha", "4 plays")
	e.jump("2028-01-02T09:05:00Z")
	e.one("year in review", "2027", "Alpha")
}

func TestOnThisDayAndTopChanges(t *testing.T) {
	e := newEnv(t)
	e.catalog()
	e.events(e.user, map[string]bool{"on_this_day": true, "top_changes": true})
	e.plays(e.user, "t1", "a1", at("2025-03-11T10:00:00Z"), 2)
	snapshot := func(taken time.Time, names ...string) {
		ids, items := []string{}, []map[string]string{}
		for _, n := range names {
			ids = append(ids, "id-"+n)
			items = append(items, map[string]string{"id": "id-" + n, "name": n})
		}
		b, _ := json.Marshal(items)
		e.exec(`INSERT INTO spotify_top_snapshots (user_id, kind, time_range, taken_at, ids, items)
			VALUES ($1, 'artists', 'short_term', $2, $3, $4)`, e.user.ID, taken, ids, b)
	}
	var names []string
	for i := range 12 {
		names = append(names, fmt.Sprintf("Band%02d", i))
	}
	snapshot(e.now, names...)
	e.quiet("baseline")
	e.later(time.Hour)
	// Band05 to the top, Newcomer enters, Band09 leaves the top ten
	changed := append([]string{"Band05", "Band00", "Band01", "Band02", "Band03", "Band04", "Newcomer", "Band06", "Band07", "Band08"}, "Band09")
	snapshot(e.now, changed...)
	m := e.one("top list", "Newcomer", "Band05", "Band09")
	lacks(t, "small moves", m, "Band00")

	e.jump("2027-03-11T09:30:00Z")
	e.one("on this day", "2025", "One")
	e.later(24 * time.Hour)
	e.quiet("nothing on the 12th")
}
