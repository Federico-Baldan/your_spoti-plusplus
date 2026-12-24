package main

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
)

// An old name in TZ (US/Pacific), which the account settings take, must not keep
// the app from starting: the zone it stands for is used. A name nobody knows
// still does.
func TestDefaultTimeZoneFromAnOldName(t *testing.T) {
	pool := dbtest.New(t)
	// "Local" loads in Go and PostgreSQL does not know it, like an old name.
	file := filepath.Join(t.TempDir(), "tzdata.zi")
	if err := os.WriteFile(file, []byte("L Europe/Rome Local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := db.ZoneLinksFile
	t.Cleanup(func() { db.ZoneLinksFile = old })
	db.ZoneLinksFile = file

	for _, c := range []struct{ tz, want string }{
		{"Europe/Paris", "Europe/Paris"},
		{"Local", "Europe/Rome"},
		{"Nowhere/City", ""},
	} {
		cfg := &config.Config{DefaultTimezone: c.tz}
		err := useDefaultTimezone(context.Background(), pool, cfg, slog.New(slog.DiscardHandler))
		if c.want == "" {
			if err == nil {
				t.Errorf("%q: accepted", c.tz)
			}
		} else if err != nil || cfg.DefaultTimezone != c.want {
			t.Errorf("%q: %q, %v; want %q", c.tz, cfg.DefaultTimezone, err, c.want)
		}
	}
}
