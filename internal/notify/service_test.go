package notify_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/notify"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

var ctx = context.Background()

// sent is a message the fake Apprise received.
type sent struct{ Title, Body, Type, Tag string }

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	s    *notify.Service
	url  string

	mu     sync.Mutex
	got    []sent
	status int
	seen   int

	now   time.Time
	quota time.Time

	admin, user *db.User
}

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

// newEnv: a Wednesday, noon UTC; an admin and a second account, both
// connected and synced, both English. Quiet hours and the daily limit are off.
func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, pool: dbtest.New(t), status: 200, now: at("2027-03-10T12:00:00Z")}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m struct{ Title, Body, Type, Tag string }
		_ = json.NewDecoder(r.Body).Decode(&m)
		e.mu.Lock()
		defer e.mu.Unlock()
		e.got = append(e.got, sent(m))
		w.WriteHeader(e.status)
	}))
	t.Cleanup(srv.Close)
	e.url = srv.URL
	e.admin = e.addUser("Ada", true)
	e.user = e.addUser("Bob", false)
	e.s = e.service()
	e.delivery(notify.Delivery{DigestTime: "09:00"})
	return e
}

func (e *env) addUser(name string, admin bool) *db.User {
	e.t.Helper()
	exp := e.now.Add(time.Hour)
	lang := "en"
	settings := db.DefaultSettings()
	settings.Language = &lang
	u := &db.User{ID: db.NewID(), SpotifyID: "sp-" + name, Username: name, Admin: admin, Settings: settings,
		AccessToken: "a", RefreshToken: "r", TokenExpiresAt: &exp}
	if err := db.InsertUser(ctx, e.pool, u); err != nil {
		e.t.Fatal(err)
	}
	e.exec(`UPDATE users SET created_at = $2, authorized_at = $3, last_timestamp = $4 WHERE id = $1`,
		u.ID, e.now.Add(-200*24*time.Hour), e.now.Add(-24*time.Hour), e.now)
	return u
}

// service is a freshly started notification service (as after a restart).
func (e *env) service() *notify.Service {
	s := notify.New(e.pool, notify.Target{URL: e.url, Key: "k"}, slog.New(slog.DiscardHandler))
	s.DefaultTZ, s.ServerTZ, s.BaseURL = "UTC", time.UTC, "https://spoti.example"
	s.Now = func() time.Time { return e.now }
	s.QuotaUntil = func() time.Time { return e.quota }
	s.Version = "2.0.0"
	return s
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(ctx, sql, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) delivery(d notify.Delivery) {
	e.t.Helper()
	cur, err := e.s.Instance(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	cur.Delivery = d
	if err := e.s.SaveInstance(ctx, cur); err != nil {
		e.t.Fatal(err)
	}
}

// events switches events on or off: instance events, or those of a user.
func (e *env) events(u *db.User, m map[string]bool) {
	e.t.Helper()
	var err error
	if u != nil {
		err = e.s.SavePersonal(ctx, u.ID, m)
	} else {
		var cur notify.Instance
		if cur, err = e.s.Instance(ctx); err == nil {
			cur.Events = m
			err = e.s.SaveInstance(ctx, cur)
		}
	}
	if err != nil {
		e.t.Fatal(err)
	}
}

// run detects and delivers, and returns the messages that arrived.
func (e *env) run() []sent {
	e.t.Helper()
	if err := e.s.Step(ctx); err != nil {
		e.t.Fatal(err)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	out := e.got[e.seen:]
	e.seen = len(e.got)
	return out
}

// later moves the clock and keeps both accounts in sync.
func (e *env) later(d time.Duration) {
	e.t.Helper()
	e.now = e.now.Add(d)
	e.exec(`UPDATE users SET last_timestamp = $1`, e.now)
}

func (e *env) quiet(what string) {
	e.t.Helper()
	if got := e.run(); len(got) != 0 {
		e.t.Errorf("%s: unexpected %+v", what, got)
	}
}

// one expects exactly one message containing all the parts.
func (e *env) one(what string, parts ...string) sent {
	e.t.Helper()
	got := e.run()
	if len(got) != 1 {
		e.t.Fatalf("%s: %d messages %+v", what, len(got), got)
	}
	has(e.t, what, got[0], parts...)
	return got[0]
}

func has(t *testing.T, what string, m sent, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(m.Title+"\n"+m.Body, p) {
			t.Errorf("%s: %q missing in %q / %q", what, p, m.Title, m.Body)
		}
	}
}

func lacks(t *testing.T, what string, m sent, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(m.Title+"\n"+m.Body, p) {
			t.Errorf("%s: %q must not be in %q / %q", what, p, m.Title, m.Body)
		}
	}
}

// ---------- problems ----------

// login stores new Spotify tokens for the account, as logging in again does.
func (e *env) login() {
	e.t.Helper()
	if err := db.UpdateSpotifyTokens(ctx, e.pool, e.user.ID, "a", "r", e.now.Add(time.Hour), ""); err != nil {
		e.t.Fatal(err)
	}
}

func TestReconnectNotifiesOnceAndRecovers(t *testing.T) {
	e := newEnv(t)
	e.quiet("healthy")
	e.exec(`UPDATE users SET refresh_token = NULL, access_token = NULL WHERE id = $1`, e.user.ID)
	m := e.one("revoked", "Bob", "Spotify")
	if m.Type != "failure" {
		t.Errorf("type: %s", m.Type)
	}
	e.later(time.Hour)
	e.quiet("still revoked")
	e.s = e.service() // restart
	e.quiet("after a restart")
	e.login()
	if m := e.one("logged in again", "Bob"); m.Type != "success" {
		t.Errorf("recovery type: %s", m.Type)
	}
	e.quiet("recovered once")
}

func TestTokenExpiryWarnsAt14And3Days(t *testing.T) {
	e := newEnv(t)
	login := func(ago time.Duration) {
		e.exec(`UPDATE users SET authorized_at = $2 WHERE id = $1`, e.user.ID, e.now.Add(-ago))
		e.exec(`UPDATE users SET authorized_at = NULL WHERE id = $1`, e.admin.ID) // unknown: no warning
	}
	lifetime := spotify.RefreshTokenLifetime
	login(lifetime - 15*24*time.Hour)
	e.quiet("15 days left")
	e.later(2 * 24 * time.Hour)
	e.one("13 days", "Bob")
	e.later(24 * time.Hour)
	e.quiet("only once")
	e.later(10 * 24 * time.Hour)
	e.one("2 days", "Bob")
	e.quiet("only once")
}

func TestSyncStale(t *testing.T) {
	e := newEnv(t)
	e.quiet("synced")
	stale := func() {
		e.exec(`UPDATE users SET last_timestamp = $2 WHERE id = $1`, e.user.ID, e.now.Add(-7*time.Hour))
	}
	stale()
	e.quiet("just started: the server was not running")
	e.later(7 * time.Hour)
	stale()
	e.one("no sync for 6 hours", "Bob")
	e.s = e.service()
	e.quiet("restart must not report a recovery")
	// a lost connection explains it: no second message, no false recovery
	e.events(nil, map[string]bool{"reconnect": false})
	e.exec(`UPDATE users SET refresh_token = NULL WHERE id = $1`, e.user.ID)
	e.quiet("explained by the connection")
	e.login()
	e.exec(`UPDATE users SET last_timestamp = $2 WHERE id = $1`, e.user.ID, e.now)
	e.one("sync works again", "Bob")

	// a new login is not stale
	e.later(8 * time.Hour)
	stale()
	e.exec(`UPDATE users SET authorized_at = $2 WHERE id = $1`, e.user.ID, e.now.Add(-time.Hour))
	e.quiet("logged in an hour ago")
}

func TestQuotaSurvivesARestart(t *testing.T) {
	e := newEnv(t)
	e.quota = e.now.Add(2 * time.Hour)
	e.one("quota", "2027-03-10 14:00")
	e.later(time.Hour)
	e.quiet("once")
	e.quota = time.Time{}
	e.s = e.service()
	e.quiet("restarted during the pause")
	e.later(90 * time.Minute)
	e.one("requests are accepted again")
}

func TestFailedJobs(t *testing.T) {
	e := newEnv(t)
	e.quiet("fine")
	if err := db.SetJobFailed(ctx, e.pool, "backup", e.user.ID, e.now); err != nil {
		t.Fatal(err)
	}
	e.one("backup", "Bob")
	if err := db.ClearJobFailed(ctx, e.pool, "backup", e.user.ID); err != nil {
		t.Fatal(err)
	}
	e.one("backup works again", "Bob")

	if err := db.SetJobFailed(ctx, e.pool, "skips", e.user.ID, e.now); err != nil {
		t.Fatal(err)
	}
	e.quiet("skip tracker failing for a moment only")
	e.later(31 * time.Minute)
	e.one("skip tracker", "Bob")
	e.exec(`UPDATE users SET settings = settings || '{"skipTracking": false}' WHERE id = $1`, e.user.ID)
	e.one("turned off: cleared", "Bob")
}

func TestPartialCleanupAndFailedImport(t *testing.T) {
	e := newEnv(t)
	e.quiet("fine")
	e.exec(`INSERT INTO cleanup_actions (user_id, source_id, source_name, items, incomplete, locked_at, created_at)
		VALUES ($1, 'p1', 'Secret Mix', '[]', true, $2, $2)`, e.user.ID, e.now.Add(time.Second))
	e.quiet("still running")
	e.later(20 * time.Minute)
	m := e.one("interrupted", "Bob")
	lacks(t, "no listening data", m, "Secret Mix")
	e.quiet("once")

	e.exec(`INSERT INTO import_states (id, user_id, type, status, error, updated_at) VALUES ('i1', $1, 'privacy', 'failure', 'secret file line', $2)`,
		e.user.ID, e.now.Add(time.Second))
	e.later(time.Minute)
	m = e.one("import failed", "Bob")
	lacks(t, "no file contents", m, "secret file line")
	e.quiet("once")
}

// ---------- security and system ----------

func TestSecurityEvents(t *testing.T) {
	e := newEnv(t)
	e.exec(`UPDATE users SET public_token = 'old-link' WHERE id = $1`, e.admin.ID)
	e.exec(`INSERT INTO api_keys (user_id, name, prefix, token_hash, created_at) VALUES ($1, 'old', 'p', 'h0', $2)`,
		e.admin.ID, e.now.Add(-time.Hour))
	e.quiet("existing things are not announced")
	e.later(time.Minute)

	e.exec(`INSERT INTO api_keys (user_id, name, prefix, token_hash, created_at) VALUES ($1, 'downloader', 'p', 'h1', $2)`, e.user.ID, e.now)
	e.one("api key", "API key", "Bob", "downloader")

	e.exec(`INSERT INTO oauth_clients (id, name, redirect_uris) VALUES ('c', 'Claude', '{http://x}')`)
	e.exec(`INSERT INTO oauth_grants (id, client_id, user_id, created_at) VALUES ('g', 'c', $1, $2)`, e.user.ID, e.now)
	e.one("app connected", "connected", "Bob", "Claude")

	e.exec(`UPDATE users SET public_token = 'very-secret-link' WHERE id = $1`, e.user.ID)
	m := e.one("share link", "Bob")
	lacks(t, "the link itself stays out", m, "very-secret-link")
	e.quiet("once")

	e.exec(`INSERT INTO reports (id, user_id, title, share_token) VALUES ('w', $1, 'My report', 'other-secret')`, e.user.ID)
	lacks(t, "report link", e.one("shared report", "Bob"), "other-secret")

	carl := e.addUser("Carl", false)
	e.exec(`UPDATE users SET created_at = $2 WHERE id = $1`, carl.ID, e.now)
	e.one("new account", "Carl")
}

func TestSwitchedOffAndOnAgain(t *testing.T) {
	e := newEnv(t)
	e.events(nil, map[string]bool{"api_key": false})
	e.quiet("baseline")
	e.later(time.Minute)
	e.exec(`INSERT INTO api_keys (user_id, name, prefix, token_hash, created_at) VALUES ($1, 'k', 'p', 'h', $2)`, e.user.ID, e.now)
	e.quiet("off")
	e.later(time.Minute)
	e.events(nil, map[string]bool{"api_key": true})
	e.quiet("older items are not announced")
}

func TestSystemEvents(t *testing.T) {
	e := newEnv(t)
	e.quiet("first run stores the version silently")
	e.events(nil, map[string]bool{"import_finished": true, "app_updated": true})
	e.quiet("nothing yet")
	e.later(time.Minute)
	e.exec(`INSERT INTO import_states (id, user_id, type, status, updated_at) VALUES ('i1', $1, 'privacy', 'success', $2)`, e.user.ID, e.now)
	e.later(time.Minute)
	e.one("import finished", "finished", "Bob")
	e.s = e.service()
	e.s.Version = "2.1.0"
	e.one("updated", "2.1.0")
	e.quiet("once")
}

func TestNothingIsAnnouncedAgainMuchLater(t *testing.T) {
	e := newEnv(t)
	e.quiet("baseline")
	e.later(time.Minute)
	e.apiKey("k1")
	e.one("key", "k1")
	e.later(500 * 24 * time.Hour)
	e.quiet("a year later")
	e.later(time.Minute)
	e.quiet("and after that")
}

// A problem solved before its message left is not reported as solved either.
func TestProblemGoneBeforeDelivery(t *testing.T) {
	e := newEnv(t)
	e.quiet("baseline")
	e.status = 503
	e.exec(`UPDATE users SET refresh_token = NULL WHERE id = $1`, e.user.ID)
	e.run()
	e.status = 200
	e.login()
	e.later(time.Hour)
	e.quiet("neither the problem nor a recovery")
	var text string
	if err := e.pool.QueryRow(ctx, `SELECT string_agg(title || body, '') FROM notify_outbox`).Scan(&text); err != nil || text != "" {
		t.Errorf("finished messages keep no text: %q %v", text, err)
	}
}

// ---------- settings ----------

func TestDefaultsAndValidation(t *testing.T) {
	e := newEnv(t)
	inst, err := e.s.Instance(ctx)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := e.s.Personal(ctx, e.admin)
	if err != nil {
		t.Fatal(err)
	}
	other, err := e.s.Personal(ctx, e.user)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range notify.Events {
		switch ev.Category {
		case "problems", "security":
			if !inst.Events[ev.Key] {
				t.Errorf("%s should be on", ev.Key)
			}
		case "system":
			if inst.Events[ev.Key] {
				t.Errorf("%s should be off", ev.Key)
			}
		default:
			if other[ev.Key] {
				t.Errorf("%s: off for other accounts", ev.Key)
			}
			if admin[ev.Key] != (ev.Key == "new_releases") {
				t.Errorf("%s: admin default %v", ev.Key, admin[ev.Key])
			}
		}
		if _, ok := inst.Events[ev.Key]; ok == ev.Personal() {
			t.Errorf("%s in instance settings: %v", ev.Key, ok)
		}
	}
	for name, err := range map[string]error{
		"instance event as personal": e.s.SavePersonal(ctx, e.user.ID, map[string]bool{"reconnect": false}),
		"unknown event":              e.s.SavePersonal(ctx, e.user.ID, map[string]bool{"nope": true}),
		"personal event as instance": e.s.SaveInstance(ctx, notify.Instance{Events: map[string]bool{"weekly": true}}),
		"bad time":                   e.s.SaveInstance(ctx, notify.Instance{Delivery: notify.Delivery{DigestTime: "25:00"}}),
		"half quiet hours":           e.s.SaveInstance(ctx, notify.Instance{Delivery: notify.Delivery{DigestTime: "09:00", QuietStart: "22:00"}}),
		"negative maximum":           e.s.SaveInstance(ctx, notify.Instance{Delivery: notify.Delivery{DigestTime: "09:00", MaxPerDay: -1}}),
		"unknown tag category": e.s.SaveInstance(ctx, notify.Instance{Delivery: notify.Delivery{DigestTime: "09:00",
			Tags: map[string]string{"nope": "x"}}}),
		"long tag": e.s.SaveInstance(ctx, notify.Instance{Delivery: notify.Delivery{DigestTime: "09:00",
			Tags: map[string]string{"recaps": strings.Repeat("x", 101)}}}),
	} {
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// saving one event keeps the others
	e.events(e.user, map[string]bool{"weekly": true})
	e.events(e.user, map[string]bool{"monthly": true})
	other, err = e.s.Personal(ctx, e.user)
	if err != nil || !other["weekly"] || !other["monthly"] {
		t.Errorf("personal: %v %v", other, err)
	}
	admin, err = e.s.Personal(ctx, e.admin)
	if err != nil || admin["weekly"] {
		t.Errorf("another account: %v %v", admin, err)
	}
}

// ---------- delivery ----------

func (e *env) apiKey(n string) {
	e.t.Helper()
	e.exec(`INSERT INTO api_keys (user_id, name, prefix, token_hash, created_at) VALUES ($1, $2, 'p', $2, $3)`, e.user.ID, n, e.now)
}

func (e *env) outbox() string {
	e.t.Helper()
	var s string
	if err := e.pool.QueryRow(ctx, `SELECT coalesce(string_agg(status || ':' || error || ':' || attempts, ' ' ORDER BY id), '')
		FROM notify_outbox`).Scan(&s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

func TestTagsQuietHoursAndLanguage(t *testing.T) {
	e := newEnv(t)
	e.quiet("baseline")
	e.delivery(notify.Delivery{DigestTime: "09:00", QuietStart: "22:00", QuietEnd: "07:00",
		Tags: map[string]string{"security": "sec"}})
	e.exec(`UPDATE users SET settings = settings || '{"language": "de"}' WHERE id = $1`, e.admin.ID)
	e.now = at("2027-03-10T23:30:00Z")
	e.exec(`UPDATE users SET last_timestamp = $1`, e.now)
	e.apiKey("night")
	e.quiet("quiet hours")
	e.later(7*time.Hour + 31*time.Minute)
	m := e.one("morning", "night", "API-Schlüssel")
	if m.Tag != "sec" {
		t.Errorf("tag: %q", m.Tag)
	}
}

func TestDailyMaximumGroupsTheRest(t *testing.T) {
	e := newEnv(t)
	e.quiet("baseline")
	e.delivery(notify.Delivery{DigestTime: "09:00", MaxPerDay: 2})
	e.later(time.Minute)
	for _, n := range []string{"k1", "k2", "k3", "k4"} {
		e.apiKey(n)
	}
	got := e.run()
	if len(got) != 2 {
		t.Fatalf("%d messages: %+v", len(got), got)
	}
	has(t, "first", got[0], "k1")
	has(t, "the rest in one", got[1], "k2", "k3", "k4")
	e.later(time.Minute)
	e.apiKey("k5")
	e.quiet("maximum reached")
	e.later(12 * time.Hour) // next day
	e.one("next day", "k5")
}

func TestRetriesAreBounded(t *testing.T) {
	e := newEnv(t)
	e.quiet("baseline")
	e.later(time.Minute)
	e.status = 503
	e.apiKey("k1")
	e.apiKey("k2")
	if got := e.run(); len(got) != 1 {
		t.Fatalf("after a refusal nothing else is tried: %d", len(got))
	}
	e.status = 200
	got := e.run()
	if len(got) != 1 {
		t.Fatalf("the other one: %+v", got)
	}
	has(t, "k2", got[0], "k2")
	e.quiet("k1 waits")
	e.status = 503
	for range 20 {
		e.later(2 * time.Hour)
		e.run()
	}
	if got := e.outbox(); got != "failed:busy:5 sent::1" {
		t.Errorf("outbox: %q", got)
	}
	var body string
	if err := e.pool.QueryRow(ctx, `SELECT string_agg(body, '') FROM notify_outbox`).Scan(&body); err != nil || body != "" {
		t.Errorf("finished messages keep no text: %q %v", body, err)
	}
}

func TestPermanentErrorsAreNotRetried(t *testing.T) {
	e := newEnv(t)
	e.quiet("baseline")
	e.later(time.Minute)
	e.status = 424
	e.apiKey("k1")
	e.run()
	e.later(time.Hour)
	e.quiet("no second try")
	if got := e.outbox(); got != "failed:partial:1" {
		t.Errorf("outbox: %q", got)
	}
	last, err := e.s.LastError(ctx)
	if err != nil || last == nil || last.Code != "partial" {
		t.Errorf("last error: %+v %v", last, err)
	}
}

func TestOldAndInterruptedMessages(t *testing.T) {
	e := newEnv(t)
	e.quiet("baseline")
	e.exec(`INSERT INTO notify_outbox (dedupe_key, event, category, title, body, type, status, created_at, not_before, expires_at)
		VALUES ('a', 'api_key', 'security', 't', 'b', 'info', 'pending', $1, $1, $2),
		       ('b', 'api_key', 'security', 't', 'b', 'info', 'sending', $1, $1, $3)`,
		e.now.Add(-100*time.Hour), e.now.Add(-time.Hour), e.now.Add(time.Hour))
	if err := e.s.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	e.quiet("neither is sent")
	if got := e.outbox(); got != "skipped:expired:0 failed:interrupted:0" {
		t.Errorf("outbox: %q", got)
	}
}

func TestTestMessage(t *testing.T) {
	e := newEnv(t)
	e.delivery(notify.Delivery{DigestTime: "09:00", QuietStart: "00:00", QuietEnd: "23:59", MaxPerDay: 1,
		Tags: map[string]string{"recaps": "me"}})
	if err := e.s.Test(ctx, "recaps", "de"); err != nil {
		t.Fatal(err)
	}
	if len(e.got) != 1 || e.got[0].Tag != "me" || !strings.Contains(e.got[0].Body, "your_spoti++") {
		t.Fatalf("%+v", e.got)
	}
	e.status = 424
	if err := e.s.Test(ctx, "", "en"); notify.Code(err) != "partial" {
		t.Errorf("%v", err)
	}
}

func TestEveryEventHasTextsInEveryLanguage(t *testing.T) {
	missing := notify.MissingTexts()
	if len(missing) != 0 {
		t.Errorf("missing or inconsistent texts: %v", missing)
	}
}
