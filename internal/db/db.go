// Package db opens the PostgreSQL pool, runs the goose migrations and holds
// the queries shared by several packages (users, catalog, plays).
package db

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrations embed.FS

// ErrNotFound is returned when a single row was expected but none exists.
var ErrNotFound = errors.New("not found")

// Querier is implemented by *pgxpool.Pool, *pgxpool.Conn and pgx.Tx.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Open connects to PostgreSQL and checks the connection.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	if cfg.MaxConns < 10 {
		cfg.MaxConns = 10
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	return pool, nil
}

// Migrate runs all pending migrations.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, mustSub(migrations, "migrations"))
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}

// ErrUnknownTimezone says that PostgreSQL does not know a time zone.
var ErrUnknownTimezone = errors.New("time zone unknown to PostgreSQL")

// CheckTimezone returns ErrUnknownTimezone when PostgreSQL cannot use the zone.
// The app and the database have their own time zone data: the official image
// has no old names such as Asia/Calcutta or US/Eastern, which the app knows,
// and the statistics need a zone both know.
func CheckTimezone(ctx context.Context, q Querier, name string) error {
	_, err := q.Exec(ctx, `SELECT now() AT TIME ZONE $1::text`, name)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "22023" { // invalid_parameter_value
		return ErrUnknownTimezone
	}
	return err
}

// ZoneLinksFile is the tz database in its compact form: a line "L zone name"
// says that name is another name of zone. It comes with the tzdata package of
// the image and is updated with it.
var ZoneLinksFile = "/usr/share/zoneinfo/tzdata.zi"

// ResolveTimezone returns the zone to store for a name somebody picked: the
// name itself when the app and PostgreSQL both know it, else the zone it
// stands for. Browsers still offer old names such as Asia/Calcutta, which the
// official database image lacks. ErrUnknownTimezone: neither works.
func ResolveTimezone(ctx context.Context, q Querier, name string) (string, error) {
	var links map[string]string
	// a link may name another link; the limit also ends a loop
	for hop := 0; name != "" && hop < 4; hop++ {
		if _, err := time.LoadLocation(name); err == nil {
			err = CheckTimezone(ctx, q, name)
			if err == nil {
				return name, nil
			}
			if !errors.Is(err, ErrUnknownTimezone) {
				return "", err
			}
		}
		if links == nil {
			links = zoneLinks()
		}
		name = links[name]
	}
	return "", ErrUnknownTimezone
}

// RepairTimezones replaces account zones PostgreSQL does not know, which an
// earlier build could store, by the zones they stand for. It returns those
// nobody knows; they stay as they are.
func RepairTimezones(ctx context.Context, q Querier) (unknown []string, err error) {
	rows, err := q.Query(ctx, `SELECT DISTINCT settings->>'timezone' FROM users WHERE settings->>'timezone' <> ''`)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		zone, err := ResolveTimezone(ctx, q, name)
		if errors.Is(err, ErrUnknownTimezone) {
			unknown = append(unknown, name)
			continue
		}
		if err != nil {
			return nil, err
		}
		if zone == name {
			continue
		}
		if _, err := q.Exec(ctx, `UPDATE users SET settings = jsonb_set(settings, '{timezone}', to_jsonb($2::text))
			WHERE settings->>'timezone' = $1`, name, zone); err != nil {
			return nil, err
		}
	}
	return unknown, nil
}

// zoneLinks reads ZoneLinksFile. Without the file (some systems have none) no
// old name is translated, so those are refused.
func zoneLinks() map[string]string {
	links := map[string]string{}
	data, err := os.ReadFile(ZoneLinksFile)
	if err != nil {
		return links
	}
	for line := range strings.Lines(string(data)) {
		if f := strings.Fields(line); len(f) == 3 && f[0] == "L" {
			links[f[2]] = f[1]
		}
	}
	return links
}

// NewID returns 24 random hex characters, the format of imported ids too.
func NewID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// InTx runs fn in a transaction and commits when fn returns nil.
func InTx(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func mustSub(f embed.FS, dir string) fs.FS {
	sub, err := fs.Sub(f, dir)
	if err != nil {
		panic(err)
	}
	return sub
}
