package httpapi

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/export"
)

// registerExport adds the download of the own data (GET /api/export).
func (a *API) registerExport() {
	a.Router.Handle("GET /api/export", Logged, a.exportData)
}

const (
	// Every export holds a database connection while the client reads.
	maxExports    = 2
	exportTimeout = 30 * time.Minute
	// A client that takes nothing for this long is cut off.
	exportStall = 2 * time.Minute
)

// exportLimit allows one export per account and maxExports in total.
type exportLimit struct {
	mu      sync.Mutex
	running map[string]bool
}

func (l *exportLimit) acquire(userID string) (release func(), ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.running[userID] || len(l.running) >= maxExports {
		return nil, false
	}
	if l.running == nil {
		l.running = map[string]bool{}
	}
	l.running[userID] = true
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(l.running, userID)
	}, true
}

// stallGuard gives every write its own deadline and remembers whether
// anything was sent.
type stallGuard struct {
	w       http.ResponseWriter
	rc      *http.ResponseController
	started bool
}

func newStallGuard(w http.ResponseWriter) *stallGuard {
	return &stallGuard{w: w, rc: http.NewResponseController(w)}
}

func (g *stallGuard) Write(b []byte) (int, error) {
	g.started = true
	_ = g.rc.SetWriteDeadline(time.Now().Add(exportStall))
	return g.w.Write(b)
}

// done removes the deadline: the connection may serve further requests.
func (g *stallGuard) done() { _ = g.rc.SetWriteDeadline(time.Time{}) }

func (a *API) exportData(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	// Only the own account: not from a public link and not while an admin
	// views another account (the session would export the admin instead).
	if q.Has("token") || q.Has("viewAs") {
		return Errorf(http.StatusUnauthorized, "NOT_LOGGED", "exports are only available in your own account")
	}
	u := Me(r).User
	o := export.Options{UserID: u.ID, Datasets: export.Names(), Timezone: u.Timezone(a.Cfg.DefaultTimezone)}
	var err error
	if o.Format, err = QueryEnum(r, "format", "csv", export.Formats...); err != nil {
		return err
	}
	if v := q.Get("datasets"); v != "" {
		o.Datasets = strings.Split(v, ",")
		for _, name := range o.Datasets {
			if !slices.Contains(export.Names(), name) {
				return BadRequest("datasets: unknown name, one of %s expected", strings.Join(export.Names(), ", "))
			}
		}
	}
	for name, dst := range map[string]**time.Time{"start": &o.Start, "end": &o.End} {
		t, err := QueryTime(r, name, false, time.Time{})
		if err != nil {
			return err
		}
		if !t.IsZero() {
			*dst = &t
		}
	}
	if v := q.Get("ip"); v != "" {
		if o.IPAddresses, err = strconv.ParseBool(v); err != nil {
			return BadRequest("ip: true or false expected")
		}
	}

	release, ok := a.exports.acquire(u.ID)
	if !ok {
		return Errorf(http.StatusTooManyRequests, "EXPORT_BUSY", "an export is already running, try again when it is done")
	}
	defer release()
	ctx, cancel := context.WithTimeout(r.Context(), exportTimeout)
	defer cancel()

	h := w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Disposition", `attachment; filename="your_spoti-export-`+time.Now().UTC().Format("2006-01-02")+`.zip"`)
	out := newStallGuard(w)
	defer out.done()
	if err := export.Write(ctx, a.Pool, out, o); err != nil {
		if !out.started {
			h.Del("Content-Disposition")
			return err
		}
		// Part of the file is out: abort the connection so that the download
		// fails instead of ending like a complete one.
		if r.Context().Err() == nil {
			a.Log.Error("export failed", "user", u.Username, "err", err)
		}
		panic(http.ErrAbortHandler)
	}
	return nil
}
