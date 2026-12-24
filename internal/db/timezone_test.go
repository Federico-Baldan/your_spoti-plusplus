package db_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
)

// zoneLinks replaces the zone data of the host with the given links for one
// test, and returns the file.
func zoneLinks(t *testing.T, links string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "tzdata.zi")
	if err := os.WriteFile(file, []byte(links), 0o600); err != nil {
		t.Fatal(err)
	}
	old := db.ZoneLinksFile
	t.Cleanup(func() { db.ZoneLinksFile = old })
	db.ZoneLinksFile = file
	return file
}

func TestResolveTimezone(t *testing.T) {
	pool := dbtest.New(t)
	// Made-up links, so the result does not depend on the zone data around.
	// Go knows "Local" and PostgreSQL does not, like an old name.
	file := zoneLinks(t, "# comment\nR x 1 2\n"+
		"L Europe/Rome Test/Alias\nL Test/Alias Test/Chain\nL Europe/Rome Local\n"+
		"L Test/B Test/A\nL Test/A Test/B\n")

	for _, c := range []struct{ links, name, want string }{
		{file, "Europe/Paris", "Europe/Paris"}, // known: kept as picked
		{file, "Test/Alias", "Europe/Rome"},
		{file, "Test/Chain", "Europe/Rome"},
		{file, "Local", "Europe/Rome"},
		{file, "Test/A", ""}, // a loop ends
		{file, "Nowhere/City", ""},
		{file, "", ""},
		{file + ".missing", "Europe/Paris", "Europe/Paris"},
		{file + ".missing", "Test/Alias", ""},
	} {
		db.ZoneLinksFile = c.links
		got, err := db.ResolveTimezone(context.Background(), pool, c.name)
		if c.want == "" && !errors.Is(err, db.ErrUnknownTimezone) || c.want != "" && (err != nil || got != c.want) {
			t.Errorf("%q: %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}

// Accounts can hold a name PostgreSQL does not know, stored by an earlier build:
// their statistics fail until it is replaced.
func TestRepairTimezones(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	zoneLinks(t, "L Europe/Rome Local\n")
	zones := []string{"Local", "Europe/Paris", "Nowhere/City", ""}
	ids := make([]string, len(zones))
	for i, zone := range zones {
		u := &db.User{ID: db.NewID(), SpotifyID: db.NewID(), Username: "u", Settings: db.DefaultSettings()}
		u.Settings.NbElements = 7
		if zone != "" {
			u.Settings.Timezone = &zone
		}
		if err := db.InsertUser(ctx, pool, u); err != nil {
			t.Fatal(err)
		}
		ids[i] = u.ID
	}

	unknown, err := db.RepairTimezones(ctx, pool)
	if err != nil || !slices.Equal(unknown, []string{"Nowhere/City"}) {
		t.Fatalf("unknown %v, %v", unknown, err)
	}
	for i, want := range []string{"Europe/Rome", "Europe/Paris", "Nowhere/City", ""} {
		u, err := db.GetUser(ctx, pool, ids[i])
		if err != nil {
			t.Fatal(err)
		}
		if got := u.Timezone(""); got != want || u.Settings.NbElements != 7 || (want == "") != (u.Settings.Timezone == nil) {
			t.Errorf("%q: %q, %+v; want %q", zones[i], got, u.Settings, want)
		}
	}
}
