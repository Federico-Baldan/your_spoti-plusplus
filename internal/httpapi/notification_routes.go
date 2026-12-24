package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/notify"
)

// testGap is the pause between two test notifications.
const testGap = 10 * time.Second

// testLimit allows one test notification per testGap.
type testLimit struct {
	mu   sync.Mutex
	last time.Time
}

func (l *testLimit) allow() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Since(l.last) < testGap {
		return false
	}
	l.last = time.Now()
	return true
}

type notificationInstance struct {
	Mode string `json:"mode"` // how Apprise is addressed: key, urls or ""
	notify.Instance
	LastError *notify.Failure `json:"lastError"`
}

type notificationView struct {
	Configured bool                  `json:"configured"`
	Events     map[string]bool       `json:"events"`             // the account's own
	Instance   *notificationInstance `json:"instance,omitempty"` // admins only
}

// decodeStrict reads a JSON body and refuses unknown fields.
func decodeStrict(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	return decodeBody(dec, v)
}

func notifyError(err error) error {
	if errors.Is(err, notify.ErrInvalid) {
		return BadRequest("%v", err)
	}
	return err
}

// registerNotifications adds the notification settings (internal/notify). The
// address of Apprise is set in the environment and never leaves the server.
func (a *API) registerNotifications() {
	rt := a.Router
	rt.Handle("GET /api/notifications", Logged, func(w http.ResponseWriter, r *http.Request) error {
		u := Me(r).User
		events, err := a.Notify.Personal(r.Context(), u)
		if err != nil {
			return err
		}
		view := notificationView{Configured: a.Notify.Mode() != "", Events: events}
		if u.Admin {
			in, err := a.Notify.Instance(r.Context())
			if err != nil {
				return err
			}
			last, err := a.Notify.LastError(r.Context())
			if err != nil {
				return err
			}
			view.Instance = &notificationInstance{Mode: a.Notify.Mode(), Instance: in, LastError: last}
		}
		return OK(w, view)
	})
	rt.Handle("PUT /api/notifications", Logged, func(w http.ResponseWriter, r *http.Request) error {
		var body struct {
			Events map[string]bool `json:"events"`
		}
		if err := decodeStrict(r, &body); err != nil {
			return err
		}
		if err := a.Notify.SavePersonal(r.Context(), Me(r).User.ID, body.Events); err != nil {
			return notifyError(err)
		}
		return NoContent(w)
	})
	rt.Handle("PUT /api/notifications/instance", Admin, func(w http.ResponseWriter, r *http.Request) error {
		// Fields left out keep their value.
		in, err := a.Notify.Instance(r.Context())
		if err != nil {
			return err
		}
		if err := decodeStrict(r, &in); err != nil {
			return err
		}
		if err := a.Notify.SaveInstance(r.Context(), in); err != nil {
			return notifyError(err)
		}
		return NoContent(w)
	})
	rt.Handle("POST /api/notifications/test", Admin, func(w http.ResponseWriter, r *http.Request) error {
		var body struct {
			Category string `json:"category"`
		}
		if err := decodeStrict(r, &body); err != nil {
			return err
		}
		if body.Category != "" && !slices.Contains(notify.Categories, body.Category) {
			return BadRequest("category: unknown")
		}
		if a.Notify.Mode() == "" {
			return Errorf(http.StatusConflict, "NOT_CONFIGURED", "Apprise is not set up")
		}
		if !a.notifyTests.allow() {
			return Errorf(http.StatusTooManyRequests, "TEST_BUSY", "wait a few seconds before the next test")
		}
		lang := ""
		if l := Me(r).User.Settings.Language; l != nil {
			lang = *l
		}
		code := notify.Code(a.Notify.Test(r.Context(), body.Category, lang))
		return OK(w, map[string]any{"sent": code == "", "code": code})
	})
}
