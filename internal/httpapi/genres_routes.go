package httpapi

import (
	"net/http"
	"unicode/utf8"
)

// registerGenres adds the genre statistics (stats/genres.go). Only the own
// plays; also for public links.
func (a *API) registerGenres() {
	rt := a.Router
	rt.Handle("GET /api/genres/top", LoggedOrGuest, func(w http.ResponseWriter, r *http.Request) error {
		start, end, err := queryInterval(r)
		if err != nil {
			return err
		}
		nb, offset, err := queryPage(r)
		if err != nil {
			return err
		}
		res, err := a.Stats.TopGenres(r.Context(), Me(r).User, start, end, nb, offset)
		if err != nil {
			return err
		}
		return OK(w, res)
	})
	rt.Handle("GET /api/genres/timeline", LoggedOrGuest, splitRoute(a.Stats.GenreTimeline))
	rt.Handle("GET /api/genres/artists", LoggedOrGuest, func(w http.ResponseWriter, r *http.Request) error {
		start, end, err := queryInterval(r)
		if err != nil {
			return err
		}
		genre := r.URL.Query().Get("genre")
		if genre == "" || utf8.RuneCountInString(genre) > 100 {
			return BadRequest("genre: 1 to 100 characters")
		}
		res, err := a.Stats.GenreArtists(r.Context(), Me(r).User, genre, start, end, 50)
		if err != nil {
			return err
		}
		return OK(w, res)
	})
}
