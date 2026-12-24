package httpapi

import (
	"net/http"
	"time"
	"unicode/utf8"
)

// registerPodcasts adds the statistics of spoken audio (podcast episodes and
// audiobooks), see stats/podcasts.go.
func (a *API) registerPodcasts() {
	rt := a.Router
	rt.Handle("GET /api/podcasts/summary", LoggedOrGuest, func(w http.ResponseWriter, r *http.Request) error {
		start, end, kind, err := querySpoken(r)
		if err != nil {
			return err
		}
		res, err := a.Stats.SpokenSummary(r.Context(), Me(r).User, start, end, kind)
		if err != nil {
			return err
		}
		return OK(w, res)
	})
	rt.Handle("GET /api/podcasts/time_per", LoggedOrGuest, func(w http.ResponseWriter, r *http.Request) error {
		start, end, kind, err := querySpoken(r)
		if err != nil {
			return err
		}
		ts, err := queryTimeSplit(r)
		if err != nil {
			return err
		}
		return sendRaw(w)(a.Stats.SpokenTimeline(r.Context(), Me(r).User, start, end, ts, kind))
	})
	rt.Handle("GET /api/podcasts/shows", LoggedOrGuest, func(w http.ResponseWriter, r *http.Request) error {
		start, end, kind, err := querySpoken(r)
		if err != nil {
			return err
		}
		nb, offset, err := queryPage(r)
		if err != nil {
			return err
		}
		res, err := a.Stats.SpokenShows(r.Context(), Me(r).User, start, end, kind, nb, offset)
		if err != nil {
			return err
		}
		return OK(w, res)
	})
	rt.Handle("GET /api/podcasts/episodes", LoggedOrGuest, func(w http.ResponseWriter, r *http.Request) error {
		start, end, kind, err := querySpoken(r)
		if err != nil {
			return err
		}
		nb, offset, err := queryPage(r)
		if err != nil {
			return err
		}
		var show *string // nil = all shows, "" = the shows without a name
		if q := r.URL.Query(); q.Has("show") {
			v := q.Get("show")
			if utf8.RuneCountInString(v) > 500 {
				return BadRequest("show: at most 500 characters")
			}
			show = &v
		}
		res, err := a.Stats.SpokenEpisodes(r.Context(), Me(r).User, start, end, kind, show, nb, offset)
		if err != nil {
			return err
		}
		return OK(w, res)
	})
}

// querySpoken reads start, end and kind (episode, audiobook or both).
func querySpoken(r *http.Request) (start, end time.Time, kind string, err error) {
	if start, end, err = queryInterval(r); err != nil {
		return
	}
	kind, err = QueryEnum(r, "kind", "", "episode", "audiobook")
	return
}

// queryPage reads nb (required, 1-100) and offset.
func queryPage(r *http.Request) (nb, offset int, err error) {
	if nb, err = QueryInt(r, "nb", true, 0, 1, 100); err != nil {
		return
	}
	offset, err = QueryInt(r, "offset", false, 0, 0, 1_000_000)
	return
}
