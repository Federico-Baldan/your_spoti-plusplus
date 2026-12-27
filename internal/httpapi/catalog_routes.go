package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/ratelimit"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/tracker"
)

// registerCatalog adds artist/album/track pages, search and blacklist.
//
// Go's ServeMux rejects "/api/artist/search/{query}" next to
// "/api/artist/{id}/stats" (overlapping, neither more specific), so the
// two-segment artist paths share one route and are dispatched in the order
// Express matched them: stats, rank, then search.
func (a *API) registerCatalog() {
	rt := a.Router
	for name, kind := range map[string]stats.ItemKind{"artist": stats.KindArtist, "album": stats.KindAlbum, "track": stats.KindTrack} {
		rt.Handle("GET /api/"+name+"/{ids}", LoggedOrGuest, func(w http.ResponseWriter, r *http.Request) error {
			ids := strings.Split(r.PathValue("ids"), ",")
			if len(ids) == 1 {
				if err := a.ensureItem(r.Context(), Me(r), kind, ids[0]); err != nil {
					return err
				}
			}
			raw, err := a.Stats.Items(r.Context(), kind, ids)
			if err != nil {
				return err
			}
			if string(raw) == "[]" {
				return NotFound("not found")
			}
			return OK(w, raw)
		})
		rt.Handle("GET /api/"+name+"/{id}/{sub}", LoggedOrGuest, func(w http.ResponseWriter, r *http.Request) error {
			id, sub := r.PathValue("id"), r.PathValue("sub")
			if sub == "stats" || sub == "rank" {
				if err := a.ensureItem(r.Context(), Me(r), kind, id); err != nil {
					return err
				}
			}
			switch {
			case sub == "stats":
				return a.itemStats(w, r, kind, id)
			case sub == "rank":
				return a.itemRank(w, r, kind, id)
			case kind == stats.KindArtist && id == "search":
				return a.searchArtists(w, r, sub)
			}
			return NotFound("unknown API route")
		})
	}
	rt.Handle("GET /api/search/{query}", LoggedOrGuest, a.search)
	rt.Handle("POST /api/artist/blacklist/{id}", Logged, func(w http.ResponseWriter, r *http.Request) error {
		return a.setBlacklisted(w, r, true)
	})
	rt.Handle("POST /api/artist/unblacklist/{id}", Logged, func(w http.ResponseWriter, r *http.Request) error {
		return a.setBlacklisted(w, r, false)
	})
}

// lookupBurst lookups of unknown songs and artists at once per account, then
// one every lookupEvery.
const (
	lookupBurst = 30
	lookupEvery = 2 * time.Second
)

func (a *API) lookups() *ratelimit.Keyed {
	a.lookupOnce.Do(func() { a.lookupLimit = ratelimit.NewKeyed(lookupEvery, lookupBurst) })
	return a.lookupLimit
}

// ensureItem loads a track (with album and artists) or an artist that is not
// in the catalog yet from Spotify and stores it. The catalog only holds played
// items, but the song and artist pages are also linked for items that were
// never played (cleanup, backups, Spotify top lists). Albums are not loaded.
// Errors are only logged: the page then answers 404 as before.
// Guests (public link, admin view) get the catalog only: a lookup would spend
// the Spotify quota of the account's owner.
func (a *API) ensureItem(ctx context.Context, who *auth.Identity, kind stats.ItemKind, id string) error {
	if a.Spotify == nil || who.Guest || kind == stats.KindAlbum || !spotifyID(id) {
		return nil
	}
	if ok, err := a.Stats.Exists(ctx, kind, id); err != nil || ok {
		return err
	}
	// A page asks for statistics and rank at once: the second request waits
	// for the lookup of the first.
	userID := who.User.ID
	key := fmt.Sprint(userID, " ", kind, " ", id)
	done := make(chan struct{})
	if other, busy := a.loading.LoadOrStore(key, done); busy {
		select {
		case <-other.(chan struct{}):
		case <-ctx.Done():
		}
		return nil
	}
	defer func() {
		a.loading.Delete(key)
		close(done)
	}()
	// the waiting request needs the answer also when this one goes away
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	// an earlier lookup may have ended since the check above
	if ok, err := a.Stats.Exists(ctx, kind, id); err != nil || ok {
		return err
	}
	if !a.lookups().Allow(who.User.ID) {
		return nil // over the budget: not found for now
	}
	var err error
	if kind == stats.KindTrack {
		var t *spotify.Track
		if t, err = a.Spotify.GetTrack(ctx, userID, id); err == nil && t.ID != "" {
			err = tracker.EnsureCatalog(ctx, a.Pool, a.Spotify, userID, []spotify.Track{*t})
		}
	} else {
		var ar *spotify.Artist
		if ar, err = a.Spotify.GetArtist(ctx, userID, id); err == nil && ar.ID != "" {
			err = db.UpsertArtists(ctx, a.Pool, []db.Artist{tracker.ArtistRow(ar)})
		}
	}
	if err != nil && !spotify.IsStatus(err, 400) && !spotify.IsStatus(err, 404) && a.Log != nil {
		a.Log.Warn("load item from Spotify", "kind", kind, "id", id, "err", err)
	}
	return nil
}

func (a *API) itemStats(w http.ResponseWriter, r *http.Request, kind stats.ItemKind, id string) error {
	var raw json.RawMessage
	var err error
	u := Me(r).User
	switch kind {
	case stats.KindArtist:
		raw, err = a.Stats.ArtistStats(r.Context(), u, id)
	case stats.KindAlbum:
		raw, err = a.Stats.AlbumStats(r.Context(), u, id)
	default:
		raw, err = a.Stats.TrackStats(r.Context(), u, id)
	}
	if err != nil {
		return err
	}
	if raw == nil {
		return NotFound("not found")
	}
	return OK(w, raw)
}

func (a *API) itemRank(w http.ResponseWriter, r *http.Request, kind stats.ItemKind, id string) error {
	ok, err := a.Stats.Exists(r.Context(), kind, id)
	if err != nil {
		return err
	}
	if !ok {
		return NotFound("not found")
	}
	return sendRaw(w)(a.Stats.Rank(r.Context(), kind, Me(r).User, id))
}

// searchQuery validates the query (3 to 64 characters).
func searchQuery(q string) (string, error) {
	if n := utf8.RuneCountInString(q); n < 3 || n > 64 {
		return "", BadRequest("query: 3 to 64 characters")
	}
	return q, nil
}

func (a *API) search(w http.ResponseWriter, r *http.Request) error {
	q, err := searchQuery(r.PathValue("query"))
	if err != nil {
		return err
	}
	artists, tracks, albums, err := a.Stats.Search(r.Context(), Me(r).User, q)
	if err != nil {
		return err
	}
	return OK(w, map[string]json.RawMessage{"artists": artists, "tracks": tracks, "albums": albums})
}

func (a *API) searchArtists(w http.ResponseWriter, r *http.Request, query string) error {
	q, err := searchQuery(query)
	if err != nil {
		return err
	}
	return sendRaw(w)(a.Stats.SearchArtists(r.Context(), Me(r).User, q))
}

func (a *API) setBlacklisted(w http.ResponseWriter, r *http.Request, blacklisted bool) error {
	id := r.PathValue("id")
	if id == "" {
		return BadRequest("id is required")
	}
	if err := a.Stats.SetArtistBlacklisted(r.Context(), Me(r).User, id, blacklisted); err != nil {
		return err
	}
	return NoContent(w)
}
