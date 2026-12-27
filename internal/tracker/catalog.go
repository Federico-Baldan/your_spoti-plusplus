package tracker

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/metrics"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// LookupError is returned by EnsureCatalog when Spotify did not answer an
// album or artist lookup. Tracks, albums and artists are stored nevertheless,
// with the details known from the tracks.
type LookupError struct{ Err error }

func (e *LookupError) Error() string { return "spotify catalog lookup: " + e.Err.Error() }
func (e *LookupError) Unwrap() error { return e.Err }

// EnsureCatalog stores the given tracks and fetches their albums and artists
// from Spotify when they are not in the database yet (one request per id:
// Spotify removed the batch endpoints for Development Mode apps).
func EnsureCatalog(ctx context.Context, pool *pgxpool.Pool, sp *spotify.Client, userID string, tracks []spotify.Track) error {
	if len(tracks) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var rows []db.Track
	var albumIDs, artistIDs []string
	albumOf := map[string]spotify.SimpleAlbum{}
	artistOf := map[string]spotify.SimpleArtist{}
	addArtists := func(artists []spotify.SimpleArtist) {
		for _, a := range artists {
			if a.ID != "" {
				artistIDs = append(artistIDs, a.ID)
				if artistOf[a.ID].Name == "" {
					artistOf[a.ID] = a
				}
			}
		}
	}
	for _, tr := range tracks {
		if tr.ID == "" || seen[tr.ID] {
			continue
		}
		seen[tr.ID] = true
		rows = append(rows, TrackRow(tr))
		if tr.Album.ID != "" {
			albumIDs = append(albumIDs, tr.Album.ID)
			if albumOf[tr.Album.ID].Name == "" {
				albumOf[tr.Album.ID] = tr.Album
			}
		}
		addArtists(tr.Artists)
		addArtists(tr.Album.Artists)
	}
	missingTracks, err := db.MissingIDs(ctx, pool, "tracks", keys(seen))
	if err != nil {
		return err
	}
	if len(missingTracks) > 0 {
		var newRows []db.Track
		missing := map[string]bool{}
		for _, id := range missingTracks {
			missing[id] = true
		}
		for _, r := range rows {
			if missing[r.ID] {
				newRows = append(newRows, r)
			}
		}
		if err := db.UpsertTracks(ctx, pool, newRows); err != nil {
			return err
		}
		metrics.CatalogFetched.WithLabelValues("track").Add(float64(len(newRows)))
	}

	// After the first failed lookup the rest is stored as placeholders.
	var failed error

	missingAlbums, err := db.MissingIDs(ctx, pool, "albums", uniq(albumIDs))
	if err != nil {
		return err
	}
	var albums []db.Album
	var doneAlbums, pendingAlbums []string
	for _, id := range missingAlbums {
		var full *spotify.Album
		if failed == nil {
			full, err = sp.GetAlbum(ctx, userID, id)
			switch {
			case spotify.IsStatus(err, 404) || spotify.IsStatus(err, 403):
				full = &spotify.Album{SimpleAlbum: albumOf[id]} // fall back to the simplified album
			case err != nil:
				failed, full = err, nil
			}
		}
		if full == nil {
			full = &spotify.Album{SimpleAlbum: albumOf[id]}
			full.ID = id
			pendingAlbums = append(pendingAlbums, id)
		} else {
			doneAlbums = append(doneAlbums, id)
		}
		albums = append(albums, AlbumRow(full))
		addArtists(full.Artists)
	}
	if err := db.UpsertAlbums(ctx, pool, albums); err != nil {
		return err
	}
	if err := markPending(ctx, pool, "albums", pendingAlbums, doneAlbums); err != nil {
		return err
	}
	metrics.CatalogFetched.WithLabelValues("album").Add(float64(len(doneAlbums)))

	missingArtists, err := db.MissingIDs(ctx, pool, "artists", uniq(artistIDs))
	if err != nil {
		return err
	}
	var artists []db.Artist
	var doneArtists, pendingArtists []string
	fetched := 0
	for _, id := range missingArtists {
		var a *spotify.Artist
		if failed == nil {
			a, err = sp.GetArtist(ctx, userID, id)
			switch {
			case spotify.IsStatus(err, 404) || spotify.IsStatus(err, 403):
				doneArtists = append(doneArtists, id)
				continue
			case err != nil:
				failed, a = err, nil
			}
		}
		if a == nil {
			s := artistOf[id]
			artists = append(artists, db.Artist{ID: id, Name: s.Name, URI: "spotify:artist:" + id})
			pendingArtists = append(pendingArtists, id)
			continue
		}
		doneArtists = append(doneArtists, id)
		artists = append(artists, ArtistRow(a))
		fetched++
	}
	if err := db.UpsertArtists(ctx, pool, artists); err != nil {
		return err
	}
	if err := markPending(ctx, pool, "artists", pendingArtists, doneArtists); err != nil {
		return err
	}
	metrics.CatalogFetched.WithLabelValues("artist").Add(float64(fetched))
	if failed != nil {
		return &LookupError{failed}
	}
	return nil
}

func markPending(ctx context.Context, pool *pgxpool.Pool, kind string, pending, done []string) error {
	if len(pending) > 0 {
		if _, err := pool.Exec(ctx, `INSERT INTO catalog_pending (kind, id) SELECT $1, unnest($2::text[])
			ON CONFLICT DO NOTHING`, kind, pending); err != nil {
			return err
		}
	}
	if len(done) > 0 {
		if _, err := pool.Exec(ctx, `DELETE FROM catalog_pending WHERE kind = $1 AND id = ANY($2)`, kind, done); err != nil {
			return err
		}
	}
	return nil
}

// enrichBatch limits the lookups of one sync for placeholders.
const enrichBatch = 20

// serverErrorLimit ends a pass: that many server errors in a row are an outage.
const serverErrorLimit = 3

var enriching sync.Mutex

// oneID reports an answer that is about the asked id only (bad request, server
// error, unreadable); server says it was a server error. A rate limit, the
// login and the network concern every id.
func oneID(err error) (ok, server bool) {
	var syntax *json.SyntaxError
	var typ *json.UnmarshalTypeError
	if errors.As(err, &syntax) || errors.As(err, &typ) {
		return true, false
	}
	var se *spotify.Error
	if errors.Is(err, spotify.ErrRefreshFailed) || !errors.As(err, &se) {
		return false, false
	}
	return se.Status == http.StatusBadRequest || se.Status >= 500, se.Status >= 500
}

// enrichPending fetches albums and artists that are only placeholders. An id
// that fails on its own is pushed back (1 h, doubled each time, at most a
// week); anything else ends the pass and the next sync continues.
func enrichPending(ctx context.Context, pool *pgxpool.Pool, sp *spotify.Client, userID string) error {
	// The placeholders are shared and nothing claims them: one pass at a time,
	// or the accounts synced together all ask for the same ids.
	if !enriching.TryLock() {
		return nil
	}
	defer enriching.Unlock()
	// Only rows that still exist: deleted plays can leave entries behind.
	rows, err := pool.Query(ctx, `SELECT kind, id FROM catalog_pending c
		WHERE retry_at <= now() AND ((kind = 'albums' AND EXISTS (SELECT 1 FROM albums WHERE id = c.id))
			OR (kind = 'artists' AND EXISTS (SELECT 1 FROM artists WHERE id = c.id)))
		ORDER BY failures, kind, id LIMIT $1`, enrichBatch)
	if err != nil {
		return err
	}
	type entry struct{ Kind, ID string }
	pending, err := pgx.CollectRows(rows, pgx.RowToStructByPos[entry])
	if err != nil {
		return err
	}
	// back-filling uses at most half of the day's requests
	ctx = spotify.Bulk(ctx)
	var failed error
	serverErrors := 0
	for _, p := range pending {
		if p.Kind == "albums" {
			var a *spotify.Album
			if a, err = sp.GetAlbum(ctx, userID, p.ID); err == nil {
				err = db.UpsertAlbums(ctx, pool, []db.Album{AlbumRow(a)})
			}
		} else {
			var a *spotify.Artist
			if a, err = sp.GetArtist(ctx, userID, p.ID); err == nil {
				err = db.UpsertArtists(ctx, pool, []db.Artist{ArtistRow(a)})
			}
		}
		if err != nil && !spotify.IsStatus(err, 404) && !spotify.IsStatus(err, 403) {
			var se *spotify.Error
			if errors.As(err, &se) && se.Budget() {
				return failed // the rest waits for tomorrow's budget
			}
			one, server := oneID(err)
			if !one {
				return errors.Join(failed, err)
			}
			if _, dbErr := pool.Exec(ctx, `UPDATE catalog_pending SET failures = failures + 1,
				retry_at = now() + least(power(2, least(failures, 8)), 168) * interval '1 hour'
				WHERE kind = $1 AND id = $2`, p.Kind, p.ID); dbErr != nil {
				return errors.Join(err, dbErr)
			}
			failed = err
			if server {
				if serverErrors++; serverErrors >= serverErrorLimit {
					break
				}
			}
			continue
		}
		serverErrors = 0
		if err := markPending(ctx, pool, p.Kind, nil, []string{p.ID}); err != nil {
			return err
		}
	}
	return failed
}
