package httpapi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/importer"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/notify"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// Version is set at build time (-ldflags "-X github.com/Federico-Baldan/your_spoti-plusplus/internal/httpapi.Version=...").
var Version = "dev"

func (a *API) registerUser() {
	rt := a.Router
	rt.Handle("GET /api/oauth/spotify", Public, func(w http.ResponseWriter, r *http.Request) error {
		a.Auth.HandleLogin(w, r)
		return nil
	})
	rt.Handle("GET /api/oauth/spotify/callback", Public, func(w http.ResponseWriter, r *http.Request) error {
		a.Auth.HandleCallback(w, r)
		return nil
	})
	rt.Handle("POST /api/logout", Public, func(w http.ResponseWriter, r *http.Request) error {
		a.Auth.Logout(w, r)
		return nil
	})
	rt.Handle("GET /api/oauth/spotify/me", Logged, a.spotifyMe)
	rt.Handle("GET /api/me", Optional, a.me)
	rt.Handle("POST /api/settings", Logged, a.saveSettings)
	rt.Handle("POST /api/generate-public-token", Logged, a.generatePublicToken)
	rt.Handle("POST /api/delete-public-token", Logged, a.deletePublicToken)
	rt.Handle("GET /api/accounts", LoggedOrGuest, a.accounts)
	rt.Handle("PUT /api/admin/{id}", Admin, a.setAdmin)
	rt.Handle("DELETE /api/account/{id}", Admin, a.deleteAccount)
	rt.Handle("PUT /api/rename", Logged, a.rename)
	rt.Handle("GET /api/version", Public, func(w http.ResponseWriter, r *http.Request) error {
		return OK(w, map[string]any{"update": false, "version": Version})
	})
	rt.Handle("GET /api/global/preferences", Public, func(w http.ResponseWriter, r *http.Request) error {
		p, err := db.GetGlobalPreferences(r.Context(), a.Pool)
		if err != nil {
			return err
		}
		return OK(w, p)
	})
	rt.Handle("POST /api/global/preferences", Admin, a.saveGlobalPreferences)
}

func ms(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UnixMilli()
}

// UserJSON is the user object of /api/me.
func UserJSON(u *db.User, guest bool) map[string]any {
	m := map[string]any{
		"_id":             u.ID,
		"id":              u.ID,
		"username":        u.Username,
		"admin":           u.Admin,
		"lastTimestamp":   ms(u.LastTimestamp),
		"settings":        u.Settings,
		"firstListenedAt": u.FirstListenedAt,
	}
	if !guest {
		m["spotifyId"] = u.SpotifyID
		m["expiresIn"] = ms(u.TokenExpiresAt)
		missing := spotify.MissingScopes(u.Scopes)
		if missing == nil {
			missing = []string{}
		}
		m["missingScopes"] = missing
		// The share link keeps working when an admin loses their rights, so an
		// admin view or another link never gets it.
		m["publicToken"] = u.PublicToken
		m["hasSpotifyToken"] = u.RefreshToken != "" || u.AccessToken != ""
	}
	return m
}

func (a *API) me(w http.ResponseWriter, r *http.Request) error {
	id := Me(r)
	if id == nil {
		return OK(w, map[string]any{"status": false})
	}
	user := UserJSON(id.User, id.Guest)
	// The zone the statistics are grouped in (see stats.Service).
	zone := a.Cfg.DefaultTimezone
	if tz := id.User.Settings.Timezone; tz != nil && *tz != "" {
		zone = *tz
	}
	user["effectiveTimezone"] = zone
	if !id.Guest {
		var expires *time.Time
		if at := id.User.AuthorizedAt; at != nil && id.User.RefreshToken != "" {
			t := at.Add(spotify.RefreshTokenLifetime)
			expires = &t
		}
		user["spotifyLoginExpiresAt"] = ms(expires)
	}
	if !id.Guest && a.Spotify != nil {
		// End of a pause Spotify demanded (quota, long rate limit), else null.
		var until *time.Time
		if t := a.Spotify.BlockedUntil(); !t.IsZero() {
			until = &t
		}
		user["spotifyBlockedUntil"] = ms(until)
	}
	out := map[string]any{"status": true, "user": user, "guest": id.Guest}
	if id.ViewedBy != nil {
		out["viewedBy"] = map[string]string{"id": id.ViewedBy.ID, "username": id.ViewedBy.Username}
	}
	return OK(w, out)
}

func (a *API) spotifyMe(w http.ResponseWriter, r *http.Request) error {
	m, err := a.Spotify.Me(r.Context(), Me(r).User.ID)
	if err != nil {
		return spotifyError(err)
	}
	return OK(w, m)
}

// spotifyError maps Spotify client errors to API errors.
func spotifyError(err error) error {
	var se *spotify.Error
	switch {
	case errors.Is(err, spotify.ErrNoToken), errors.Is(err, spotify.ErrRevoked):
		return Errorf(http.StatusBadRequest, "SPOTIFY_RELOGIN", "please log in with Spotify again")
	case errors.As(err, &se):
		if se.Status == http.StatusTooManyRequests {
			// Spotify's quota or rate limit, which the web UI explains.
			return &Error{Status: se.Status, Code: "SPOTIFY_LIMIT", Message: se.Message,
				RetryAfter: int(math.Ceil(se.RetryAfter.Seconds()))}
		}
		code := se.Reason
		if code == "" {
			code = "SPOTIFY_ERROR"
		}
		status := se.Status
		// 401 means "no session here" to the web app.
		if status < 400 || status >= 500 || status == http.StatusUnauthorized {
			status = http.StatusBadGateway
		}
		return &Error{Status: status, Code: code, Message: se.Message}
	}
	return err
}

func (a *API) saveSettings(w http.ResponseWriter, r *http.Request) error {
	// Only the sent fields change; null removes timezone and dateFormat.
	var body map[string]any
	if err := DecodeJSON(r, &body); err != nil {
		return err
	}
	u := Me(r).User
	s := u.Settings
	var changed []string // only these are written
	for k, v := range body {
		changed = append(changed, k)
		switch k {
		case "historyLine":
			x, ok := v.(bool)
			if !ok {
				return BadRequest("historyLine: boolean expected")
			}
			s.HistoryLine = x
		case "preferredStatsPeriod":
			x, _ := v.(string)
			if !oneOf(x, "day", "week", "month", "year") {
				return BadRequest("preferredStatsPeriod: day, week, month or year")
			}
			s.PreferredStatsPeriod = x
		case "nbElements":
			x, ok := v.(float64)
			if !ok || x != math.Trunc(x) || x < 5 || x > 50 {
				return BadRequest("nbElements: a whole number from 5 to 50")
			}
			s.NbElements = int(x)
		case "metricUsed":
			x, _ := v.(string)
			if !oneOf(x, "number", "duration") {
				return BadRequest("metricUsed: number or duration")
			}
			s.MetricUsed = x
		case "darkMode":
			x, _ := v.(string)
			if !oneOf(x, "follow", "dark", "light") {
				return BadRequest("darkMode: follow, dark or light")
			}
			s.DarkMode = x
		case "timezone":
			if v == nil {
				s.Timezone = nil
				continue
			}
			x, _ := v.(string)
			zone, err := db.ResolveTimezone(r.Context(), a.Pool, x)
			if errors.Is(err, db.ErrUnknownTimezone) {
				return BadRequest("timezone: unknown timezone %q", x)
			} else if err != nil {
				return err
			}
			s.Timezone = &zone
		case "dateFormat":
			if v == nil {
				s.DateFormat = "default"
				continue
			}
			x, _ := v.(string)
			if x == "" || len(x) > 32 {
				return BadRequest("dateFormat: invalid")
			}
			s.DateFormat = x
		case "skipTracking":
			x, ok := v.(bool)
			if !ok {
				return BadRequest("skipTracking: boolean expected")
			}
			s.SkipTracking = &x
		case "releasesTracking":
			x, ok := v.(bool)
			if !ok {
				return BadRequest("releasesTracking: boolean expected")
			}
			s.ReleasesTracking = &x
		case "affinitySharing":
			x, ok := v.(bool)
			if !ok {
				return BadRequest("affinitySharing: boolean expected")
			}
			s.AffinitySharing = &x
		case "language":
			x, _ := v.(string)
			if !slices.Contains(notify.Languages, x) {
				return BadRequest("language: one of %s", strings.Join(notify.Languages, ", "))
			}
			s.Language = &x
		default:
			// unknown fields are ignored
			changed = changed[:len(changed)-1]
		}
	}
	if err := db.MergeSettings(r.Context(), a.Pool, u.ID, s, changed...); err != nil {
		return err
	}
	return NoContent(w)
}

func oneOf(v string, values ...string) bool {
	for _, x := range values {
		if v == x {
			return true
		}
	}
	return false
}

func (a *API) generatePublicToken(w http.ResponseWriter, r *http.Request) error {
	token := newUUID()
	if _, err := a.Pool.Exec(r.Context(), `UPDATE users SET public_token = $2 WHERE id = $1`, Me(r).User.ID, token); err != nil {
		return err
	}
	return OK(w, token)
}

func (a *API) deletePublicToken(w http.ResponseWriter, r *http.Request) error {
	if _, err := a.Pool.Exec(r.Context(), `UPDATE users SET public_token = NULL WHERE id = $1`, Me(r).User.ID); err != nil {
		return err
	}
	return NoContent(w)
}

func (a *API) accounts(w http.ResponseWriter, r *http.Request) error {
	users, err := db.ListUsers(r.Context(), a.Pool)
	if err != nil {
		return err
	}
	// A public link shares one account, not the list of all of them. Admins
	// manage all accounts; everybody else sees those open to affinity.
	me := Me(r)
	switch {
	case me.Guest && me.ViewedBy == nil:
		users = []*db.User{me.User}
	case me.ViewedBy == nil && !me.User.Admin:
		users = slices.DeleteFunc(users, func(u *db.User) bool { return u.ID != me.User.ID && !u.Settings.SharesAffinity() })
	}
	out := make([]map[string]any, 0, len(users))
	for _, u := range users {
		out = append(out, map[string]any{"id": u.ID, "username": u.Username, "admin": u.Admin,
			"firstListenedAt": u.FirstListenedAt, "affinity": u.Settings.SharesAffinity()})
	}
	return OK(w, out)
}

func (a *API) setAdmin(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Status *bool `json:"status"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		return err
	}
	if body.Status == nil {
		return BadRequest("status is required")
	}
	id := r.PathValue("id")
	return db.InTx(r.Context(), a.Pool, func(tx pgx.Tx) error {
		admins, err := lockedAdmins(r.Context(), tx)
		if err != nil {
			return err
		}
		var admin bool
		if err := tx.QueryRow(r.Context(), `SELECT admin FROM users WHERE id = $1`, id).Scan(&admin); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return NotFound("user not found")
			}
			return err
		}
		if !*body.Status && admin && admins < 2 {
			return Errorf(http.StatusBadRequest, "CANNOT_HAVE_ZERO_ADMIN", "at least one admin is required")
		}
		if _, err := tx.Exec(r.Context(), `UPDATE users SET admin = $2 WHERE id = $1`, id, *body.Status); err != nil {
			return err
		}
		return NoContent(w)
	})
}

// lockedAdmins counts the admins and keeps other changes of the accounts out
// until the transaction ends (as the login does), so that two admins cannot
// remove each other at the same time.
func lockedAdmins(ctx context.Context, tx pgx.Tx) (int, error) {
	if _, err := tx.Exec(ctx, `LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return 0, err
	}
	var n int
	err := tx.QueryRow(ctx, `SELECT count(*) FROM users WHERE admin`).Scan(&n)
	return n, err
}

func (a *API) deleteAccount(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	var imports []string // files of its imports, gone with the account
	err := db.InTx(r.Context(), a.Pool, func(tx pgx.Tx) error {
		// The count first: the lock must be held before anything is read.
		admins, err := lockedAdmins(r.Context(), tx)
		if err != nil {
			return err
		}
		var u struct{ admin bool }
		if err := tx.QueryRow(r.Context(), `SELECT admin FROM users WHERE id = $1`, id).Scan(&u.admin); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return NotFound("user not found")
			}
			return err
		}
		if u.admin && admins < 2 {
			return Errorf(http.StatusBadRequest, "CANNOT_HAVE_ZERO_ADMIN", "cannot delete the last admin")
		}
		rows, err := tx.Query(r.Context(), `SELECT jsonb_array_elements_text(files) FROM import_states
			WHERE user_id = $1 AND jsonb_typeof(files) = 'array'`, id)
		if err != nil {
			return err
		}
		if imports, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM users WHERE id = $1`, id); err != nil {
			return err
		}
		return deleteOrphans(r.Context(), tx)
	})
	if err != nil {
		return err
	}
	importer.RemoveFiles(imports)
	return NoContent(w)
}

// deleteOrphans removes tracks nobody played or marked, albums without tracks
// and artists without albums and tracks.
func deleteOrphans(ctx context.Context, q db.Querier) error {
	stmts := []string{
		`DELETE FROM tracks t WHERE NOT EXISTS (SELECT 1 FROM plays p WHERE p.track_id = t.id)
			AND NOT EXISTS (SELECT 1 FROM playback_events e WHERE e.track_id = t.id)
			AND NOT EXISTS (SELECT 1 FROM superlikes s WHERE s.track_id = t.id)
			AND NOT EXISTS (SELECT 1 FROM track_contexts c WHERE c.track_id = t.id)`,
		`DELETE FROM albums a WHERE NOT EXISTS (SELECT 1 FROM tracks t WHERE t.album_id = a.id)`,
		`DELETE FROM artists ar WHERE NOT EXISTS (SELECT 1 FROM albums a WHERE ar.id = ANY (a.artist_ids))
			AND NOT EXISTS (SELECT 1 FROM tracks t WHERE ar.id = ANY (t.artist_ids))`,
	}
	for _, s := range stmts {
		if _, err := q.Exec(ctx, s); err != nil {
			return err
		}
	}
	return nil
}

func (a *API) rename(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		NewName string `json:"newName"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		return err
	}
	name := strings.TrimSpace(body.NewName)
	if n := len([]rune(name)); n < 2 || n > 64 {
		return BadRequest("newName: 2 to 64 characters")
	}
	if _, err := a.Pool.Exec(r.Context(), `UPDATE users SET username = $2 WHERE id = $1`, Me(r).User.ID, name); err != nil {
		return err
	}
	return NoContent(w)
}

func (a *API) saveGlobalPreferences(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		AllowRegistrations *bool `json:"allowRegistrations"`
		AllowAffinity      *bool `json:"allowAffinity"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		return err
	}
	p, err := db.MergeGlobalPreferences(r.Context(), a.Pool, body.AllowRegistrations, body.AllowAffinity)
	if err != nil {
		return err
	}
	return OK(w, p)
}
