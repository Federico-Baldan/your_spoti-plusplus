package mongoimport

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
)

// The old database can hold names PostgreSQL does not know: statistics of such
// an account would fail.
func TestImportZone(t *testing.T) {
	pool := dbtest.New(t)
	// "Local" stands for an old name: Go knows it, PostgreSQL does not.
	links := filepath.Join(t.TempDir(), "tzdata.zi")
	if err := os.WriteFile(links, []byte("L Europe/Rome Local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := db.ZoneLinksFile
	t.Cleanup(func() { db.ZoneLinksFile = old })
	db.ZoneLinksFile = links

	for _, c := range []struct{ name, want string }{
		{"Europe/Paris", "Europe/Paris"},
		{"Local", "Europe/Rome"},
		{"Nowhere/City", ""}, // left unset: the server's default
		{"", ""},
	} {
		got, err := importZone(context.Background(), pool, slog.New(slog.DiscardHandler), "someone", &c.name)
		if err != nil {
			t.Fatal(err)
		}
		if c.want == "" && got != nil || c.want != "" && (got == nil || *got != c.want) {
			t.Errorf("%q: %v, want %q", c.name, got, c.want)
		}
	}
	if got, err := importZone(context.Background(), pool, slog.New(slog.DiscardHandler), "someone", nil); err != nil || got != nil {
		t.Errorf("nil: %v %v", got, err)
	}
}
