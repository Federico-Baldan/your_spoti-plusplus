package auth

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// With another SESSION_KEY the stored login cannot be read: the Spotify client
// asks for a new login and does not discard what is stored.
func TestLoadTokenWithAnotherKey(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	t.Cleanup(func() { db.SetTokenKey(dbtest.TokenKey) })
	u := &db.User{ID: db.NewID(), SpotifyID: "s", Username: "A", Settings: db.DefaultSettings(),
		AccessToken: "one", RefreshToken: "two"}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	store := &TokenStore{Pool: pool}
	if a, r, _, err := store.LoadToken(ctx, u.ID); err != nil || a != "one" || r != "two" {
		t.Fatalf("%q %q %v", a, r, err)
	}
	db.SetTokenKey(strings.Repeat("o", 32))
	if _, _, _, err := store.LoadToken(ctx, u.ID); !errors.Is(err, spotify.ErrNoToken) {
		t.Errorf("other key: %v", err)
	}
}
