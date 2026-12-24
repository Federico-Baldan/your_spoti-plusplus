package db_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
)

// A database with data is upgraded from the schema before the new releases.
func TestUpgradeKeepsData(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 12); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	u := &db.User{ID: db.NewID(), SpotifyID: "old", Username: "Old", Settings: db.DefaultSettings(),
		RefreshToken: "r", Scopes: "user-read-recently-played"}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO plays (user_id, track_id, album_id, primary_artist_id, artist_ids, played_at, duration_ms, source)
		VALUES ($1, 't', 'al', 'ar', '{ar}', now(), 1000, 'live')`, u.ID)

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetUser(ctx, pool, u.ID)
	if err != nil || got.Username != "Old" || got.Scopes != u.Scopes || got.RefreshToken != "r" {
		t.Fatalf("user after upgrade: %v %+v", err, got)
	}
	var plays int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM plays WHERE user_id = $1`, u.ID).Scan(&plays); err != nil || plays != 1 {
		t.Fatalf("plays: %v %d", err, plays)
	}
	exec(`INSERT INTO release_state (user_id) VALUES ($1)`, u.ID)
	exec(`INSERT INTO followed_artists (user_id, artist_id) VALUES ($1, 'ar')`, u.ID)
}

// A database in use is upgraded from the schema before genres and
// notifications: nothing changes, and the new tables take rows of the old data.
func TestUpgradeFromNewReleasesKeepsData(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 13); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	id := db.NewID()
	exec(`INSERT INTO users (id, spotify_id, username, admin, settings, refresh_token, scopes)
		VALUES ($1, 'old', 'Old', true, '{"skipTracking": false, "metricUsed": "duration"}', 'r', 'user-follow-read')`, id)
	exec(`INSERT INTO artists (id, name) VALUES ('ar', 'Artist')`)
	exec(`INSERT INTO plays (user_id, track_id, album_id, primary_artist_id, artist_ids, played_at, duration_ms, source)
		VALUES ($1, 't', 'al', 'ar', '{ar}', now(), 1000, 'live')`, id)
	exec(`INSERT INTO catalog_pending (kind, id) VALUES ('artists', 'ar')`)
	exec(`INSERT INTO release_state (user_id, synced_at) VALUES ($1, now())`, id)
	exec(`INSERT INTO followed_artists (user_id, artist_id) VALUES ($1, 'ar')`, id)

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetUser(ctx, pool, id)
	if err != nil || got.Username != "Old" || !got.Admin || got.Settings.MetricUsed != "duration" ||
		got.Settings.SkipTracking == nil || *got.Settings.SkipTracking {
		t.Fatalf("user after upgrade: %v %+v", err, got)
	}
	// Choices that did not exist yet are unset, so the defaults apply.
	if got.Settings.ReleasesTracking != nil || got.Settings.Language != nil {
		t.Errorf("new settings: %+v", got.Settings)
	}
	for table, want := range map[string]int{"plays": 1, "release_state": 1, "followed_artists": 1,
		"catalog_pending WHERE failures = 0 AND retry_at <= now()": 1,
		"artist_genres": 0, "notify_outbox": 0, "notify_user_settings": 0, "job_failures": 0} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil || n != want {
			t.Errorf("%s: %v %d", table, err, n)
		}
	}
	exec(`INSERT INTO artist_genre_lookups (artist_id, status, checked_at) VALUES ('ar', 'miss', now())`)
	exec(`INSERT INTO job_failures (job, user_id, failed_at) VALUES ('backup', $1, now())`, id)
}

// Names of played playlists move from one shared table to one per account:
// only the generated liked songs names are kept, for whoever played them.
func TestUpgradeSplitsContextNames(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 16); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	liked, private := "spotify:playlist:37i9dQZF1x", "spotify:playlist:secret"
	for _, id := range []string{"a", "b"} {
		exec(`INSERT INTO users (id, spotify_id, username, settings) VALUES ($1, $1, $1, '{}')`, id)
	}
	for _, uri := range []string{liked, private} {
		exec(`INSERT INTO plays (user_id, track_id, album_id, primary_artist_id, artist_ids, played_at, duration_ms, source, context_uri)
			VALUES ('a', 't', 'al', 'ar', '{ar}', now() - length($1) * interval '1 second', 1000, 'live', $1)`, uri)
	}
	exec(`INSERT INTO context_names (uri, name, status) VALUES ($1, 'Liked Songs', 200), ($2, 'Secret', 200)`, liked, private)
	exec(`INSERT INTO playlist_backups (user_id, playlist_id, name) VALUES ('a', 'p', 'Kept')`)

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := pool.QueryRow(ctx, `SELECT coalesce(string_agg(user_id || ' ' || uri || ' ' || name, ', '), '') FROM context_names`).
		Scan(&got); err != nil || got != "a "+liked+" Liked Songs" {
		t.Fatalf("names after upgrade: %v %q", err, got)
	}
	var public bool
	if err := pool.QueryRow(ctx, `SELECT public FROM playlist_backups WHERE name = 'Kept'`).Scan(&public); err != nil || public {
		t.Fatalf("backup after upgrade: %v %v", err, public)
	}
}

// The authorization server changed its library: registered MCP clients stay,
// their connections have to be approved again.
func TestUpgradeToOAuthLibraryKeepsClients(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 17); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	id := db.NewID()
	exec(`INSERT INTO users (id, spotify_id, username, settings) VALUES ($1, 'old', 'Old', '{}')`, id)
	exec(`INSERT INTO oauth_clients (id, redirect_uris) VALUES ('c', '{https://a.example/cb}')`)
	exec(`INSERT INTO oauth_codes (code_hash, client_id, user_id, redirect_uri, code_challenge, expires_at)
		VALUES ('h', 'c', $1, 'x', 'x', now())`, id)
	exec(`INSERT INTO oauth_grants (id, client_id, user_id) VALUES ('g', 'c', $1)`, id)
	exec(`INSERT INTO oauth_tokens (token_hash, grant_id, kind, expires_at) VALUES ('t', 'g', 'refresh', now())`)

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var clients, rest int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM oauth_clients),
		(SELECT count(*) FROM oauth_codes) + (SELECT count(*) FROM oauth_grants) + (SELECT count(*) FROM oauth_tokens)`).
		Scan(&clients, &rest); err != nil || clients != 1 || rest != 0 {
		t.Fatalf("after upgrade: %d clients, %d other rows, %v", clients, rest, err)
	}
}
