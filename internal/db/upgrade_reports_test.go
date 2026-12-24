package db_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
)

// The tables of the listening reports are renamed: the stored reports, their
// files and their share links stay, and no object keeps the old name.
func TestUpgradeRenamesReportTables(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// every name of a table, index, column or constraint in this schema
	names := func() []string {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT relname::text FROM pg_class WHERE relnamespace = current_schema()::regnamespace
			UNION ALL SELECT 'column ' || c.relname || '.' || a.attname FROM pg_attribute a JOIN pg_class c ON c.oid = a.attrelid
				WHERE c.relnamespace = current_schema()::regnamespace AND a.attnum > 0 AND NOT a.attisdropped
			UNION ALL SELECT 'constraint ' || conname FROM pg_constraint WHERE connamespace = current_schema()::regnamespace
			ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		out, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if _, err := provider.DownTo(ctx, 18); err != nil {
		t.Fatal(err)
	}
	before := names()
	exec(`INSERT INTO users (id, spotify_id, username, settings) VALUES ('u', 'u', 'U', '{}')`)
	exec(`INSERT INTO wrapped (id, user_id, title, share_token) VALUES ('r', 'u', 'My year', 'share')`)
	exec(`INSERT INTO wrapped_files (wrapped_id, path, content_type, data) VALUES ('r', 'index.html', 'text/html', '<p>')`)

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var title, path string
	if err := pool.QueryRow(ctx, `SELECT r.title, f.path FROM reports r JOIN report_files f ON f.report_id = r.id
		WHERE r.share_token = 'share'`).Scan(&title, &path); err != nil || title != "My year" || path != "index.html" {
		t.Fatalf("report after upgrade: %v %q %q", err, title, path)
	}
	for _, n := range names() {
		if strings.Contains(n, "wrap") {
			t.Errorf("old name left: %q", n)
		}
	}
	// deleting still takes the files with it
	exec(`DELETE FROM reports WHERE id = 'r'`)
	var files int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM report_files`).Scan(&files); err != nil || files != 0 {
		t.Fatalf("files left: %d %v", files, err)
	}
	// back and forth: the old names exactly as they were
	if _, err := provider.DownTo(ctx, 18); err != nil {
		t.Fatal(err)
	}
	if got := names(); !slices.Equal(got, before) {
		t.Errorf("after going back:\n%v\nwant\n%v", got, before)
	}
}
