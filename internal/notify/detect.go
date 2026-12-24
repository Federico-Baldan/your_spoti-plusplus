package notify

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

const (
	staleSync   = 6 * time.Hour
	skipsGrace  = 30 * time.Minute
	staleLock   = 15 * time.Minute // as playlists: a cleanup still locked runs
	listedLines = 10
	// The quota problem stays open this long after a pause ends: while the
	// quota is still used up, the next request starts another pause.
	quotaQuiet = 15 * time.Minute
)

// run is one look for events.
type run struct {
	*Service
	now   time.Time
	in    Instance
	users []*db.User
	// on are the enabled events: event -> user id ("" = the server) -> since
	// when it was last looked at.
	on map[string]map[string]mark
}

type mark struct {
	since  time.Time
	cursor int64
	fresh  bool // switched on just now
}

// note is a message about to be queued.
type note struct {
	key, event string
	user       *db.User // personal events; nil = the server's
	typ        string
	title      string
	body       string
}

func (s *Service) detect(ctx context.Context) error {
	in, err := s.Instance(ctx)
	if err != nil {
		return err
	}
	users, err := db.ListUsers(ctx, s.pool)
	if err != nil {
		return err
	}
	r := &run{Service: s, now: s.Now(), in: in, users: users}
	if err := r.marks(ctx); err != nil {
		return err
	}
	// One failing kind must not hold up the others.
	var errs []error
	for _, step := range []func(context.Context) error{
		r.problems, r.expiry, r.partial, r.security, r.system, r.releases, r.heavy, r.playlists, r.skipped, r.recaps, r.top,
	} {
		errs = append(errs, step(ctx))
	}
	return errors.Join(errs...)
}

// marks creates the watermarks of newly enabled events and removes those of
// disabled ones.
func (r *run) marks(ctx context.Context) error {
	events, ids := []string{}, []string{}
	for _, e := range Events {
		if !e.Personal() {
			if r.in.Events[e.Key] {
				events, ids = append(events, e.Key), append(ids, "")
			}
		}
	}
	for _, u := range r.users {
		own, err := r.Personal(ctx, u)
		if err != nil {
			return err
		}
		for key, on := range own {
			if on {
				events, ids = append(events, key), append(ids, u.ID)
			}
		}
	}
	if _, err := r.pool.Exec(ctx, `DELETE FROM notify_watermarks w WHERE NOT EXISTS
		(SELECT 1 FROM unnest($1::text[], $2::text[]) x(event, user_id) WHERE x.event = w.event AND x.user_id = w.user_id)`,
		events, ids); err != nil {
		return err
	}
	rows, err := r.pool.Query(ctx, `INSERT INTO notify_watermarks (event, user_id, since, cursor)
		SELECT x.event, x.user_id, $3, CASE
			WHEN x.event IN ('songs_removed', 'collaborator_added', 'duplicates')
				THEN coalesce((SELECT max(id) FROM playlist_versions v WHERE v.user_id = x.user_id), 0)
			WHEN x.event = 'top_changes' THEN coalesce((SELECT max(id) FROM spotify_top_snapshots t WHERE t.user_id = x.user_id), 0)
			ELSE 0 END
		FROM unnest($1::text[], $2::text[]) x(event, user_id)
		ON CONFLICT DO NOTHING RETURNING event, user_id`, events, ids, r.now)
	if err != nil {
		return err
	}
	fresh := map[string]bool{}
	var event, user string
	if _, err := pgx.ForEachRow(rows, []any{&event, &user}, func() error {
		fresh[event+" "+user] = true
		return nil
	}); err != nil {
		return err
	}
	rows, err = r.pool.Query(ctx, `SELECT event, user_id, since, cursor FROM notify_watermarks`)
	if err != nil {
		return err
	}
	r.on = map[string]map[string]mark{}
	var m mark
	_, err = pgx.ForEachRow(rows, []any{&event, &user, &m.since, &m.cursor}, func() error {
		if r.on[event] == nil {
			r.on[event] = map[string]mark{}
		}
		m.fresh = fresh[event+" "+user]
		r.on[event][user] = m
		return nil
	})
	return err
}

// move remembers how far an event was looked at.
func (r *run) move(ctx context.Context, event, user string, since time.Time, cursor int64) error {
	_, err := r.pool.Exec(ctx, `UPDATE notify_watermarks SET since = $3, cursor = $4 WHERE event = $1 AND user_id = $2`,
		event, user, since, cursor)
	return err
}

func (r *run) user(id string) *db.User {
	for _, u := range r.users {
		if u.ID == id {
			return u
		}
	}
	return nil
}

func language(u *db.User) string {
	if u != nil && u.Settings.Language != nil && slices.Contains(Languages, *u.Settings.Language) {
		return *u.Settings.Language
	}
	return ""
}

// serverLanguage is the language of the first admin who chose one.
func (s *Service) serverLanguage(ctx context.Context) string {
	var lang string
	err := s.pool.QueryRow(ctx, `SELECT settings->>'language' FROM users
		WHERE admin AND settings->>'language' = ANY($1) ORDER BY created_at, id LIMIT 1`, Languages).Scan(&lang)
	if err != nil {
		return Languages[0]
	}
	return lang
}

// lang is the language of a message to the account, or of a server message.
func (r *run) lang(ctx context.Context, u *db.User) string {
	if l := language(u); l != "" {
		return l
	}
	return r.serverLanguage(ctx)
}

func (r *run) location(u *db.User) *time.Location {
	if u != nil {
		if loc, err := time.LoadLocation(u.Timezone(r.DefaultTZ)); err == nil {
			return loc
		}
	}
	return r.ServerTZ
}

// add queues a message; the same key is only queued once, ever.
func (r *run) add(ctx context.Context, n note) error {
	e, _ := eventOf(n.event)
	var user *string
	if n.user != nil {
		user = &n.user.ID
	}
	if n.typ == "" {
		n.typ = "info"
	}
	_, err := r.pool.Exec(ctx, `INSERT INTO notify_outbox (dedupe_key, event, category, user_id, title, body, type,
			created_at, not_before, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8, $9) ON CONFLICT (dedupe_key) DO NOTHING`,
		n.key, n.event, e.Category, user, cut(n.title, 200), cut(n.body, maxBody), n.typ, r.now, r.now.Add(keep))
	return err
}

// once records the key and reports whether it was new: for lists whose
// entries are told only once.
func (r *run) once(ctx context.Context, key, event, userID string) (bool, error) {
	e, _ := eventOf(event)
	tag, err := r.pool.Exec(ctx, `INSERT INTO notify_outbox (dedupe_key, event, category, user_id, status,
			created_at, not_before, expires_at)
		VALUES ($1, $2, $3, nullif($4, ''), 'skipped', $5, $5, $5) ON CONFLICT (dedupe_key) DO NOTHING`,
		key, event, e.Category, userID, r.now)
	return tag.RowsAffected() > 0, err
}

// server queues a message of a server event, in the server's language.
func (r *run) server(ctx context.Context, key, event, typ, textKey string, a args, path string) error {
	lang := r.lang(ctx, nil)
	return r.add(ctx, note{key: key, event: event, typ: typ, title: text(lang, textKey+".title", a),
		body: r.withLink(text(lang, textKey+".body", a), path)})
}

func (r *run) withLink(body, path string) string {
	if r.BaseURL == "" || path == "" {
		return body
	}
	return body + "\n" + r.BaseURL + path
}

// lines joins at most listedLines entries and says how many are left out.
func lines(lang string, entries []string) string {
	if len(entries) > listedLines {
		entries = append(slices.Clone(entries[:listedLines]), text(lang, "more", args{"n": len(entries) - listedLines}))
	}
	return strings.Join(entries, "\n")
}

// ---------- problems ----------

// problem is something wrong right now.
type problem struct {
	event, userID string
	a             args
	path          string
}

var problemTypes = map[string]string{"reconnect": "failure", "quota": "warning", "sync_stale": "failure",
	"skips_failing": "warning", "backup_failed": "warning"}

// problems sends one message when a problem starts and one when it is gone.
func (r *run) problems(ctx context.Context) error {
	rows, err := r.pool.Query(ctx, `SELECT key, event, coalesce(user_id, ''), since FROM notify_problems`)
	if err != nil {
		return err
	}
	type open struct {
		event, userID string
		since         time.Time
	}
	known := map[string]open{}
	var key string
	var o open
	if _, err := pgx.ForEachRow(rows, []any{&key, &o.event, &o.userID, &o.since}, func() error {
		known[key] = o
		return nil
	}); err != nil {
		return err
	}

	active := map[string]problem{}
	held := map[string]bool{} // cannot be told now: stays as it is

	quota, err := r.quotaEnd(ctx)
	if err != nil {
		return err
	}
	paused := quota.Add(quotaQuiet).After(r.now)
	if _, told := known["quota"]; paused && (told || quota.After(r.now)) {
		active["quota"] = problem{event: "quota", a: args{"until": quota.In(r.ServerTZ).Format("2006-01-02 15:04")}}
	}
	disconnected := map[string]bool{}
	for _, u := range r.users {
		a := args{"account": u.Username}
		sync := "sync_stale:" + u.ID
		if u.RefreshToken == "" {
			disconnected[u.ID] = true
			active["reconnect:"+u.ID] = problem{"reconnect", u.ID, a, "/settings/account"}
			held[sync] = true
			continue
		}
		if paused {
			held[sync] = true
			continue
		}
		var last time.Time
		if err := r.pool.QueryRow(ctx, `SELECT greatest(coalesce(last_timestamp, created_at), coalesce(authorized_at, created_at))
			FROM users WHERE id = $1`, u.ID).Scan(&last); err != nil {
			return err
		}
		// Nothing could sync during a quota pause: a new problem counts from its end.
		if _, told := known[sync]; !told && quota.After(last) {
			last = quota
		}
		// A server that was off for a while first gets the time to catch up.
		if _, ok := known[sync]; r.now.Sub(last) >= staleSync && (ok || r.now.Sub(r.started) >= staleSync) {
			active[sync] = problem{event: "sync_stale", userID: u.ID, a: a}
		}
	}

	rows, err = r.pool.Query(ctx, `SELECT job, user_id, failed_at FROM job_failures`)
	if err != nil {
		return err
	}
	var job, userID string
	var failed time.Time
	if _, err := pgx.ForEachRow(rows, []any{&job, &userID, &failed}, func() error {
		u := r.user(userID)
		event := map[string]string{"backup": "backup_failed", "skips": "skips_failing"}[job]
		if u == nil || event == "" {
			return nil
		}
		k := event + ":" + userID
		switch {
		case disconnected[userID] || paused:
			held[k] = true
		case job == "skips" && (!r.SkipTracker || (u.Settings.SkipTracking != nil && !*u.Settings.SkipTracking)):
		case job == "skips" && r.now.Sub(failed) < skipsGrace:
		default:
			active[k] = problem{event: event, userID: userID, a: args{"account": u.Username}}
		}
		return nil
	}); err != nil {
		return err
	}

	for k, p := range active {
		if _, ok := known[k]; ok || !r.in.Events[p.event] {
			continue
		}
		if _, err := r.pool.Exec(ctx, `INSERT INTO notify_problems (key, event, user_id, since) VALUES ($1, $2, nullif($3, ''), $4)`,
			k, p.event, p.userID, r.now); err != nil {
			return err
		}
		if err := r.server(ctx, fmt.Sprintf("problem:%s:%d", k, r.now.UnixNano()), p.event, problemTypes[p.event], p.event, p.a, p.path); err != nil {
			return err
		}
	}
	for k, o := range known {
		if r.in.Events[o.event] {
			if _, still := active[k]; still || held[k] {
				continue
			}
		}
		if _, err := r.pool.Exec(ctx, `DELETE FROM notify_problems WHERE key = $1`, k); err != nil {
			return err
		}
		// "Recovered" only when the problem was told.
		var status string
		err := r.pool.QueryRow(ctx, `UPDATE notify_outbox SET status = CASE WHEN status = 'pending' THEN 'skipped' ELSE status END,
				title = '', body = '', done_at = coalesce(done_at, $3) WHERE event = $1 AND dedupe_key LIKE 'problem:' || $2 || ':%' AND created_at = $4
			RETURNING status`, o.event, k, r.now, o.since).Scan(&status)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if status != "sent" || !r.in.Events[o.event] {
			continue
		}
		a := args{}
		if u := r.user(o.userID); u != nil {
			a["account"] = u.Username
		}
		if err := r.server(ctx, fmt.Sprintf("recovered:%s:%d", k, r.now.UnixNano()), o.event, "success", o.event+".ok", a, ""); err != nil {
			return err
		}
	}
	return nil
}

// quotaEnd is the end of the latest quota pause, running or past (zero: none
// yet). It is stored, so that a restart does not report the problem as gone.
func (r *run) quotaEnd(ctx context.Context) (time.Time, error) {
	var stored string
	err := r.pool.QueryRow(ctx, `SELECT value FROM app_state WHERE key = 'quota_until'`).Scan(&stored)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, err
	}
	until, _ := time.Parse(time.RFC3339, stored)
	if q := r.QuotaUntil(); q.After(until) {
		until = q
		if err := r.setState(ctx, "quota_until", until.UTC().Format(time.RFC3339)); err != nil {
			return time.Time{}, err
		}
	}
	return until, nil
}

func (r *run) setState(ctx context.Context, key, value string) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO app_state (key, value) VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// expiry warns 14 and 3 days before a login ends.
func (r *run) expiry(ctx context.Context) error {
	if !r.in.Events["token_expiry"] {
		return nil
	}
	for _, u := range r.users {
		if u.RefreshToken == "" || u.AuthorizedAt == nil {
			continue
		}
		ends := u.AuthorizedAt.Add(spotify.RefreshTokenLifetime)
		left := ends.Sub(r.now)
		days := 14
		switch {
		case left <= 0 || left > 14*24*time.Hour:
			continue
		case left <= 3*24*time.Hour:
			days = 3
		}
		key := fmt.Sprintf("expiry:%s:%d:%d", u.ID, u.AuthorizedAt.Unix(), days)
		a := args{"account": u.Username, "date": ends.In(r.ServerTZ).Format("2006-01-02")}
		if err := r.server(ctx, key, "token_expiry", "warning", "token_expiry", a, "/settings/account"); err != nil {
			return err
		}
	}
	return nil
}

// rowsOf runs a query and calls add for every row, after reading them all.
func rowsOf[T any](ctx context.Context, r *run, add func(T) error, sql string, args ...any) error {
	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[T])
	if err != nil {
		return err
	}
	for _, v := range list {
		if err := add(v); err != nil {
			return err
		}
	}
	return nil
}

type idName struct {
	ID      string
	Account string
}

// partial tells about cleanups and imports that did not finish.
func (r *run) partial(ctx context.Context) error {
	if m, ok := r.on["cleanup_partial"][""]; ok {
		err := rowsOf(ctx, r, func(v idName) error {
			return r.server(ctx, "cleanup:"+v.ID, "cleanup_partial", "warning", "cleanup_partial", args{"account": v.Account}, "/cleanup")
		}, `SELECT c.id::text, u.username FROM cleanup_actions c JOIN users u ON u.id = c.user_id
			WHERE c.incomplete AND c.undone_at IS NULL AND c.created_at > $1 AND (c.locked_at IS NULL OR c.locked_at < $2)
			ORDER BY c.id`, m.since, r.now.Add(-staleLock))
		if err != nil {
			return err
		}
	}
	if m, ok := r.on["import_failed"][""]; ok {
		err := rowsOf(ctx, r, func(v idName) error {
			return r.server(ctx, "import_failed:"+v.ID, "import_failed", "failure", "import_failed", args{"account": v.Account}, "/settings/account")
		}, `SELECT i.id || ':' || extract(epoch FROM i.updated_at)::text, u.username FROM import_states i
			JOIN users u ON u.id = i.user_id WHERE i.status = 'failure' AND i.updated_at > $1 ORDER BY i.updated_at, i.id`, m.since)
		if err != nil {
			return err
		}
	}
	return nil
}

// ---------- security ----------

type named struct {
	ID      string
	Account string
	Name    string
}

const shares = `SELECT u.public_token, u.username, '' FROM users u WHERE u.public_token IS NOT NULL
	UNION ALL SELECT w.share_token, u.username, 'report' FROM reports w JOIN users u ON u.id = w.user_id
	WHERE w.share_token IS NOT NULL`

// shareKey does not store the secret of a link.
func shareKey(secret string) string {
	h := sha256.Sum256([]byte(secret))
	return "share:" + hex.EncodeToString(h[:16])
}

func (r *run) security(ctx context.Context) error {
	for _, c := range []struct {
		event, text, sql, path string
	}{
		{"new_account", "new_account", `SELECT 'account:' || id, username, '' FROM users WHERE created_at > $1 ORDER BY created_at, id`, "/settings/admin"},
		{"mcp_connected", "mcp_connected", `SELECT 'grant:' || g.id, u.username, c.name FROM oauth_grants g JOIN users u ON u.id = g.user_id
			JOIN oauth_clients c ON c.id = g.client_id WHERE g.created_at > $1 ORDER BY g.created_at, g.id`, "/settings/mcp"},
		{"api_key", "api_key", `SELECT 'apikey:' || k.id, u.username, k.name FROM api_keys k JOIN users u ON u.id = k.user_id
			WHERE k.created_at > $1 ORDER BY k.id`, "/settings/apiKeys"},
	} {
		m, ok := r.on[c.event][""]
		if !ok {
			continue
		}
		err := rowsOf(ctx, r, func(v named) error {
			return r.server(ctx, v.ID, c.event, "warning", c.text, args{"account": v.Account, "app": v.Name, "name": v.Name}, c.path)
		}, c.sql, m.since)
		if err != nil {
			return err
		}
	}
	m, ok := r.on["share_enabled"][""]
	if !ok {
		return nil
	}
	return rowsOf(ctx, r, func(v named) error {
		if m.fresh { // links that exist already are not news
			_, err := r.once(ctx, shareKey(v.ID), "share_enabled", "")
			return err
		}
		lang, a := r.lang(ctx, nil), args{"account": v.Account}
		body := "share_enabled.body"
		if v.Name == "report" {
			body = "share_enabled.report.body"
		}
		return r.add(ctx, note{key: shareKey(v.ID), event: "share_enabled", typ: "warning",
			title: text(lang, "share_enabled.title", a), body: text(lang, body, a)})
	}, shares)
}

// ---------- system ----------

func (r *run) system(ctx context.Context) error {
	if m, ok := r.on["import_finished"][""]; ok {
		err := rowsOf(ctx, r, func(v idName) error {
			return r.server(ctx, "import_done:"+v.ID, "import_finished", "success", "import_finished", args{"account": v.Account}, "")
		}, `SELECT i.id, u.username FROM import_states i JOIN users u ON u.id = i.user_id
			WHERE i.status = 'success' AND i.updated_at > $1 ORDER BY i.updated_at, i.id`, m.since)
		if err != nil {
			return err
		}
	}
	if r.Version == "" {
		return nil
	}
	var last string
	err := r.pool.QueryRow(ctx, `SELECT value FROM app_state WHERE key = 'version'`).Scan(&last)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if last == r.Version {
		return nil
	}
	if _, ok := r.on["app_updated"][""]; ok && last != "" {
		if err := r.server(ctx, "version:"+r.Version, "app_updated", "info", "app_updated", args{"version": r.Version}, "/"); err != nil {
			return err
		}
	}
	return r.setState(ctx, "version", r.Version)
}

// ---------- shared helpers of the personal events ----------

// clock is the time of day of the digests.
func (r *run) clock() (hour, minute int) {
	h, m, _ := strings.Cut(r.in.DigestTime, ":")
	hour, _ = strconv.Atoi(h)
	minute, _ = strconv.Atoi(m)
	return hour, minute
}

// latest is the newest digest time at or before now that is on a matching day.
func (r *run) latest(loc *time.Location, on func(time.Time) bool) time.Time {
	h, m := r.clock()
	now := r.now.In(loc)
	t := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, loc)
	for t.After(r.now) || !on(t) {
		t = t.AddDate(0, 0, -1)
	}
	return t
}

func everyDay(time.Time) bool     { return true }
func mondays(t time.Time) bool    { return t.Weekday() == time.Monday }
func firstDays(t time.Time) bool  { return t.Day() == 1 }
func newYearDay(t time.Time) bool { return t.Month() == time.January && t.Day() == 2 }

// scheduled calls fn for every account whose event is due since the last
// look, then remembers the look.
func (r *run) scheduled(ctx context.Context, event string, on func(time.Time) bool,
	fn func(u *db.User, m mark, at time.Time) error) error {
	for userID, m := range r.on[event] {
		u := r.user(userID)
		if u == nil {
			continue
		}
		at := r.latest(r.location(u), on)
		if !m.since.Before(at) {
			continue
		}
		if err := fn(u, m, at); err != nil {
			return err
		}
		if err := r.move(ctx, event, userID, r.now, m.cursor); err != nil {
			return err
		}
	}
	return nil
}
