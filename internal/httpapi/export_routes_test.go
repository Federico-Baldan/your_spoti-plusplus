package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

var exportDatasets = []string{"plays", "streaming_history", "playback_events", "superlikes", "song_contexts", "spotify_top"}

// exportEnv has two accounts with data in every exported table. The logged-in
// user's names start with "MINE", the other account's with "THEIRS"; all
// stored credentials contain "SECRET".
func exportEnv(t *testing.T) (*meEnv, *db.User) {
	t.Helper()
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) })
	ctx := context.Background()
	other := &db.User{ID: db.NewID(), SpotifyID: "s2", Username: "THEIRS-user", Settings: db.DefaultSettings(),
		AccessToken: "SECRET-other-access", RefreshToken: "SECRET-other-refresh"}
	if err := db.InsertUser(ctx, e.api.Pool, other); err != nil {
		t.Fatal(err)
	}
	mustExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.api.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	mustExec(`UPDATE users SET access_token = 'SECRET-access', refresh_token = 'SECRET-refresh',
		public_token = 'SECRET-public' WHERE id = $1`, e.user.ID)
	mustExec(`INSERT INTO api_keys (user_id, name, prefix, token_hash) VALUES ($1, 'SECRET-keyname', 'SECRET-pre', 'SECRET-hash')`, e.user.ID)
	mustExec(`INSERT INTO oauth_clients (id, redirect_uris, secret_hash) VALUES ('c', '{}', 'SECRET-client')`)
	mustExec(`INSERT INTO oauth_grants (id, client_id, user_id) VALUES ('g', 'c', $1)`, e.user.ID)
	mustExec(`INSERT INTO oauth_tokens (token_hash, grant_id, kind, expires_at) VALUES ('SECRET-oauth', 'g', 'access', now())`)

	mustExec(`INSERT INTO artists (id, name) VALUES ('a1', 'MINE-artist'), ('a2', 'THEIRS-artist')`)
	mustExec(`INSERT INTO albums (id, name) VALUES ('al1', 'MINE-album'), ('al2', 'THEIRS-album')`)
	mustExec(`INSERT INTO tracks (id, name, album_id, artist_ids, duration_ms) VALUES
		('t1', 'MINE-track', 'al1', '{a1}', 200000), ('t2', 'THEIRS-track', 'al2', '{a2}', 100000)`)
	for _, u := range []struct{ id, who, track, album, artist, ip string }{
		{e.user.ID, "MINE", "t1", "al1", "a1", "192.0.2"},
		{other.ID, "THEIRS", "t2", "al2", "a2", "198.51.100"},
	} {
		mustExec(`INSERT INTO plays (user_id, track_id, album_id, primary_artist_id, artist_ids, played_at, duration_ms, blacklisted, source)
			VALUES ($1, $2, $3, $4, ARRAY[$4::text], '2025-03-01T10:00:00Z', 200000, false, 'spotify'),
			       ($1, 'unknown-track', $3, $4, ARRAY[$4::text], '2026-03-01T10:00:00Z', 1000, true, 'spotify')`,
			u.id, u.track, u.album, u.artist)
		mustExec(`INSERT INTO streaming_history (user_id, format, ts, ms_played, item_type, uri, episode_name, show_name, ip_addr, raw)
			VALUES ($1, 'full-privacy', '2025-04-01T10:00:00Z', 5000, 'episode', 'spotify:episode:e', $2 || '-episode', $2 || '-show', $3,
			jsonb_build_object('ip_addr', $3::text, 'ip_addr_decrypted', $4::text, 'user_agent_decrypted', $2 || '-agent', 'keep', $2 || '-kept'))`,
			u.id, u.who, u.ip+".1", u.ip+".2")
		mustExec(`INSERT INTO playback_events (user_id, track_id, started_at, ended_at, progress_ms, duration_ms, skipped, end_reason,
			device_name, item_type, state_start)
			VALUES ($1, 'e9', '2025-05-01T10:00:00Z', '2025-05-01T10:05:00Z', 1000, 2000, false, 'stopped', $2 || '-device', 'episode',
			jsonb_build_object('item', jsonb_build_object('name', $2 || '-live-episode', 'show', jsonb_build_object('name', $2 || '-live-show'))))`,
			u.id, u.who)
		mustExec(`INSERT INTO superlikes (user_id, track_id, created_at, source) VALUES ($1, $2, '2025-06-01T10:00:00Z', 'Web-UI')`, u.id, u.track)
		mustExec(`WITH c AS (INSERT INTO contexts (user_id, name) VALUES ($1, $2 || '-mood') RETURNING id)
			INSERT INTO track_contexts (user_id, track_id, context_id) SELECT $1, $3, id FROM c`, u.id, u.who, u.track)
		mustExec(`INSERT INTO contexts (user_id, name) VALUES ($1, $2 || '-empty-mood')`, u.id, u.who)
		mustExec(`INSERT INTO spotify_top_snapshots (user_id, kind, time_range, taken_at, ids, items) VALUES
			($1, 'tracks', 'short_term', '2025-07-01T10:00:00Z', '{x,y}',
			jsonb_build_array(jsonb_build_object('id', 'x', 'name', $2 || '-top1'), jsonb_build_object('id', 'y', 'name', $2 || '-top2')))`,
			u.id, u.who)
	}
	e.api.registerExport()
	return e, other
}

// unzip returns the files of a ZIP answer.
func unzip(t *testing.T, body string) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(strings.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("not a zip: %v\n%.200s", err, body)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name] = string(b)
	}
	return out
}

type manifest struct {
	FormatVersion       int            `json:"formatVersion"`
	ExportedAt          time.Time      `json:"exportedAt"`
	Timezone            string         `json:"timezone"`
	IncludesIPAddresses bool           `json:"includesIpAddresses"`
	Rows                map[string]int `json:"rows"`
}

func jsonRows(t *testing.T, s string) []map[string]any {
	t.Helper()
	var out []map[string]any
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		t.Fatalf("%v: %s", err, s)
	}
	return out
}

func TestExportHasTheUsersDataAndNothingElse(t *testing.T) {
	e, _ := exportEnv(t)
	resp, body := get(t, e.srv.URL+"/api/export?format=json", true)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/zip" ||
		!strings.HasPrefix(resp.Header.Get("Content-Disposition"), `attachment; filename="your_spoti-export-`) ||
		resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v %s", resp.StatusCode, resp.Header, body)
	}
	files := unzip(t, body)
	var m manifest
	if err := json.Unmarshal([]byte(files["manifest.json"]), &m); err != nil {
		t.Fatal(err)
	}
	if m.FormatVersion != 1 || m.Timezone != "Europe/Paris" || m.IncludesIPAddresses || time.Since(m.ExportedAt) > time.Minute {
		t.Errorf("manifest %+v", m)
	}
	want := map[string]int{"plays": 2, "streaming_history": 1, "playback_events": 1, "superlikes": 1, "song_contexts": 2, "spotify_top": 2}
	all := ""
	for _, name := range exportDatasets {
		rows := jsonRows(t, files[name+".json"])
		if len(rows) != want[name] || m.Rows[name] != want[name] {
			t.Errorf("%s: %d rows, manifest %d, want %d", name, len(rows), m.Rows[name], want[name])
		}
		all += files[name+".json"]
	}
	if len(files) != len(exportDatasets)+1 {
		t.Errorf("files: %v", len(files))
	}
	for _, forbidden := range []string{"THEIRS", "SECRET", "192.0.2.", "198.51.100.", "ip_addr", "MINE-agent"} {
		if strings.Contains(all+files["manifest.json"], forbidden) {
			t.Errorf("export contains %q", forbidden)
		}
	}
	for _, expected := range []string{"MINE-track", "MINE-artist", "MINE-album", "MINE-episode", "MINE-show", "MINE-kept",
		"MINE-live-episode", "MINE-live-show", "MINE-device", "MINE-mood", "MINE-empty-mood", "MINE-top1", "MINE-top2"} {
		if !strings.Contains(all, expected) {
			t.Errorf("export lacks %q", expected)
		}
	}
	// Blacklisted plays are part of the user's data, and unknown catalog
	// entries do not drop rows.
	plays := jsonRows(t, files["plays.json"])
	if plays[0]["blacklisted"] != false || plays[1]["blacklisted"] != true || plays[1]["track_id"] != "unknown-track" ||
		plays[0]["track_duration_ms"] != float64(200000) || plays[0]["played_at"] != "2025-03-01T10:00:00+00:00" {
		t.Errorf("plays %v", plays)
	}
	if _, ok := plays[0]["ms_played"]; ok {
		t.Error("plays must not claim a listened time")
	}
	top := jsonRows(t, files["spotify_top.json"])
	if top[0]["rank"] != float64(1) || top[1]["rank"] != float64(2) || top[1]["name"] != "MINE-top2" {
		t.Errorf("spotify top %v", top)
	}
}

func TestExportIPAddressesOnlyOnRequest(t *testing.T) {
	e, _ := exportEnv(t)
	_, body := get(t, e.srv.URL+"/api/export?format=json&ip=true&datasets=streaming_history", true)
	files := unzip(t, body)
	if len(files) != 2 {
		t.Fatalf("files %d", len(files))
	}
	got := files["streaming_history.json"]
	for _, want := range []string{"192.0.2.1", "192.0.2.2", "MINE-agent"} {
		if !strings.Contains(got, want) {
			t.Errorf("lacks %q: %s", want, got)
		}
	}
	if strings.Contains(got, "198.51.100.") {
		t.Error("other account's address")
	}
	var m manifest
	if err := json.Unmarshal([]byte(files["manifest.json"]), &m); err != nil || !m.IncludesIPAddresses {
		t.Errorf("manifest %+v %v", m, err)
	}
}

func TestExportCSV(t *testing.T) {
	e, _ := exportEnv(t)
	if _, err := e.api.Pool.Exec(context.Background(), `UPDATE tracks SET name = '=HYPERLINK("x")' WHERE id = 't1'`); err != nil {
		t.Fatal(err)
	}
	// CSV is the default.
	_, body := get(t, e.srv.URL+"/api/export?datasets=plays,spotify_top", true)
	files := unzip(t, body)
	if len(files) != 3 {
		t.Fatalf("files %v", len(files))
	}
	rows, err := csv.NewReader(strings.NewReader(files["plays.csv"])).ReadAll()
	if err != nil || len(rows) != 3 {
		t.Fatalf("%v %q", err, files["plays.csv"])
	}
	col := func(name string) int {
		i := slices.Index(rows[0], name)
		if i < 0 {
			t.Fatalf("no column %s in %v", name, rows[0])
		}
		return i
	}
	if rows[1][col("track_name")] != `'=HYPERLINK("x")` || rows[1][col("artist_names")] != "MINE-artist" ||
		rows[1][col("track_duration_ms")] != "200000" || rows[1][col("blacklisted")] != "false" ||
		rows[2][col("track_name")] != "" {
		t.Errorf("rows %q", rows)
	}
	// An empty dataset still has its header.
	_, body = get(t, e.srv.URL+"/api/export?datasets=superlikes&start=2030-01-01", true)
	if got := unzip(t, body)["superlikes.csv"]; !strings.HasPrefix(got, "created_at,") || strings.Count(got, "\n") != 1 {
		t.Errorf("empty csv %q", got)
	}
}

func TestExportDateRange(t *testing.T) {
	e, _ := exportEnv(t)
	_, body := get(t, e.srv.URL+"/api/export?format=json&start=2026-01-01T00:00:00Z&end=2027-01-01", true)
	var m manifest
	if err := json.Unmarshal([]byte(unzip(t, body)["manifest.json"]), &m); err != nil {
		t.Fatal(err)
	}
	if m.Rows["plays"] != 1 || m.Rows["streaming_history"] != 0 || m.Rows["superlikes"] != 0 || m.Rows["spotify_top"] != 0 {
		t.Errorf("rows %v", m.Rows)
	}
}

func TestExportParameters(t *testing.T) {
	e, _ := exportEnv(t)
	for _, q := range []string{"format=xml", "datasets=users", "datasets=plays,sessions", "start=x", "ip=maybe"} {
		if resp, body := get(t, e.srv.URL+"/api/export?"+q, true); resp.StatusCode != 400 {
			t.Errorf("%s: %d %s", q, resp.StatusCode, body)
		}
	}
}

func TestExportOnlyForTheLoggedInAccount(t *testing.T) {
	e, other := exportEnv(t)
	if _, err := e.api.Pool.Exec(context.Background(), `UPDATE users SET admin = (id = $1), public_token = CASE WHEN id = $1 THEN 'share' ELSE public_token END
		WHERE id IN ($1, $2)`, e.user.ID, other.ID); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		query  string
		cookie bool
	}{
		"no session":            {"", false},
		"public link":           {"?token=share", false},
		"public link, session":  {"?token=share", true},
		"admin view as another": {"?viewAs=" + other.ID, true},
	} {
		resp, body := get(t, e.srv.URL+"/api/export"+c.query, c.cookie)
		if resp.StatusCode != 401 {
			t.Errorf("%s: %d %.100s", name, resp.StatusCode, body)
		}
	}
}

// One export at a time per account, and only few on the whole server: each
// holds a database connection while the client reads.
func TestExportLimits(t *testing.T) {
	var l exportLimit
	release, ok := l.acquire("a")
	if !ok {
		t.Fatal("first")
	}
	if _, ok := l.acquire("a"); ok {
		t.Error("second export of the same account")
	}
	r2, ok := l.acquire("b")
	if !ok {
		t.Error("another account")
	}
	if _, ok := l.acquire("c"); ok {
		t.Error("more than the server wide limit")
	}
	r2()
	release()
	if _, ok := l.acquire("a"); !ok {
		t.Error("after release")
	}
}

type deadlineRecorder struct {
	bytes.Buffer
	deadlines []time.Time
}

func (d *deadlineRecorder) Header() http.Header { return http.Header{} }
func (d *deadlineRecorder) WriteHeader(int)     {}
func (d *deadlineRecorder) SetWriteDeadline(t time.Time) error {
	d.deadlines = append(d.deadlines, t)
	return nil
}

// A client that stops reading must not keep the database connection: every
// write gets a new deadline, also through the router's status writer.
func TestExportWritesHaveADeadline(t *testing.T) {
	rec := &deadlineRecorder{}
	w := newStallGuard(&statusWriter{ResponseWriter: rec})
	if _, err := w.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if len(rec.deadlines) != 1 || time.Until(rec.deadlines[0]) <= 0 || time.Until(rec.deadlines[0]) > 5*time.Minute {
		t.Fatalf("deadlines %v", rec.deadlines)
	}
	w.done()
	if len(rec.deadlines) != 2 || !rec.deadlines[1].IsZero() {
		t.Fatalf("not reset: %v", rec.deadlines)
	}
}

// A failure must never look like a complete download.
func TestExportFailure(t *testing.T) {
	e, _ := exportEnv(t)
	ctx := context.Background()
	if _, err := e.api.Pool.Exec(ctx, `DROP TABLE spotify_top_snapshots`); err != nil {
		t.Fatal(err)
	}
	// Nothing sent yet: a normal error answer.
	resp, body := get(t, e.srv.URL+"/api/export?datasets=spotify_top", true)
	if resp.StatusCode != 500 || resp.Header.Get("Content-Disposition") != "" || !strings.Contains(body, `"code"`) {
		t.Errorf("early: %d %v %.200s", resp.StatusCode, resp.Header, body)
	}
	// Part of the file already sent: the connection is aborted.
	if _, err := e.api.Pool.Exec(ctx, `INSERT INTO plays (user_id, track_id, album_id, primary_artist_id, played_at, duration_ms, source)
		SELECT $1, md5(i::text), md5((i*7)::text), md5((i*13)::text), '2020-01-01'::timestamptz + i * interval '1 minute', i, md5((i*3)::text)
		FROM generate_series(1, 5000) i`, e.user.ID); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodGet, e.srv.URL+"/api/export?datasets=plays,spotify_top", nil)
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "tok"})
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return // aborted before the headers arrived
	}
	defer res.Body.Close()
	data, readErr := io.ReadAll(res.Body)
	if res.StatusCode == 200 && readErr == nil {
		t.Fatalf("broken export arrived as complete (%d bytes)", len(data))
	}
}
