package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
)

// registerOnThisDay adds GET /api/on-this-day?date=MM-DD (default today):
// what was played on that day in earlier years.
func (a *API) registerOnThisDay() {
	a.Router.Handle("GET /api/on-this-day", LoggedOrGuest, func(w http.ResponseWriter, r *http.Request) error {
		res, err := a.Stats.OnThisDay(r.Context(), Me(r).User, r.URL.Query().Get("date"), time.Now())
		if errors.Is(err, stats.ErrBadDate) {
			return BadRequest("%v", err)
		}
		if err != nil {
			return err
		}
		return OK(w, res)
	})
}
