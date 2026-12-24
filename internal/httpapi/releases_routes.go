package httpapi

import (
	"net/http"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/playlists"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/releases"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// registerReleases adds the new releases of followed artists. All routes are
// for the logged in account only.
func (a *API) registerReleases() {
	a.Router.Handle("GET /api/new-releases", Logged, func(w http.ResponseWriter, r *http.Request) error {
		kind, err := QueryEnum(r, "type", "", "album", "single")
		if err != nil {
			return err
		}
		nb, err := QueryInt(r, "nb", false, 50, 1, 100)
		if err != nil {
			return err
		}
		offset, err := QueryInt(r, "offset", false, 0, 0, 100_000)
		if err != nil {
			return err
		}
		var since *time.Time
		t, err := QueryTime(r, "since", false, time.Time{})
		if err != nil {
			return err
		}
		if !t.IsZero() {
			since = &t
		}
		page, err := a.Releases.List(r.Context(), Me(r).User, kind, nb, offset, since)
		if err != nil {
			return err
		}
		return OK(w, page)
	})
	a.Router.Handle("POST /api/new-releases/seen", Logged, func(w http.ResponseWriter, r *http.Request) error {
		if err := a.Releases.MarkSeen(r.Context(), Me(r).User.ID); err != nil {
			return err
		}
		return NoContent(w)
	})
	// The refresh is only queued; the worker reads at its pace.
	a.Router.Handle("POST /api/new-releases/refresh", Logged, func(w http.ResponseWriter, r *http.Request) error {
		u := Me(r).User
		if a.Releases.Off(u) != "" {
			return Errorf(http.StatusConflict, "RELEASES_OFF", "new releases are switched off")
		}
		if !spotify.HasScopes(u.Scopes, releases.Scope) {
			return playlistsError(&playlists.MissingScopesError{Missing: []string{releases.Scope}})
		}
		at, ok, err := a.Releases.Refresh(r.Context(), u.ID)
		if err != nil {
			return err
		}
		if !ok {
			return Errorf(http.StatusTooManyRequests, "REFRESH_COOLDOWN", "next refresh possible at %s", at.UTC().Format(time.RFC3339))
		}
		WriteJSON(w, http.StatusAccepted, map[string]any{"refreshAt": at})
		return nil
	})
}
