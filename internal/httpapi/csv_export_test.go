package httpapi

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/playlists"
)

// Spreadsheet programs run cells starting with = + - @ as formulas; track and
// artist names come from anyone who publishes music.
func TestCSVExportNeutralisesFormulas(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	cfg := &config.Config{SessionKey: testSessionKey, DefaultTimezone: "Europe/Berlin", BaseURL: srv.URL}
	u := &db.User{ID: db.NewID(), SpotifyID: "me", Username: "Me", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
			[]any{auth.HashToken(testSessionKey, "tok"), u.ID, time.Now().Add(time.Hour)}},
		{`INSERT INTO backup_tracks (id, uri, name, artists, album, duration_ms) VALUES
			('t1', 'spotify:track:t1', '=HYPERLINK("http://x","y")', '[{"id":"a1","name":"+Plus"}]', '{"id":"al1","name":"@home"}', 1),
			('t2', 'spotify:track:t2', '-12', '[{"id":"a2","name":"Plain = fine"}]', '{"id":"al2","name":"\t=1"}', 1)`, nil},
		{`INSERT INTO playlist_backups (user_id, playlist_id, name, track_count) VALUES ($1, 'liked', '', 2)`, []any{u.ID}},
		{`INSERT INTO playlist_versions (user_id, playlist_id, track_count, first, items) VALUES ($1, 'liked', 2, true, '[{"id":"t1"},{"id":"t2"}]')`,
			[]any{u.ID}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	var version int64
	if err := pool.QueryRow(ctx, `SELECT id FROM playlist_versions`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	authSvc := auth.New(cfg, pool, nil, log)
	a := &API{Router: &Router{Mux: mux, Auth: authSvc, Pool: pool, Log: log}, Cfg: cfg, Pool: pool, Auth: authSvc,
		Playlists: playlists.New(pool, nil, log, time.Hour), Log: log}
	a.registerLibrary()

	export := srv.URL + "/api/backups/liked/versions/" + jsonInt(version) + "/export?format="
	resp, body := get(t, export+"csv", true)
	rows, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil || resp.StatusCode != 200 || len(rows) != 3 {
		t.Fatalf("%d %v %q", resp.StatusCode, err, body)
	}
	got := [][]string{rows[1][2:5], rows[2][2:5]}
	want := [][]string{{`'=HYPERLINK("http://x","y")`, "'+Plus", "'@home"}, {"'-12", "Plain = fine", "'\t=1"}}
	for i := range want {
		for j := range want[i] {
			if got[i][j] != want[i][j] {
				t.Errorf("row %d: %q, want %q", i+1, got[i][j], want[i][j])
			}
		}
	}
	// JSON keeps the names as they are.
	var list []playlists.ExportRow
	_, body = get(t, export+"json", true)
	if err := json.Unmarshal([]byte(body), &list); err != nil || list[1].Track != "-12" {
		t.Fatalf("json: %v %s", err, body)
	}
}
