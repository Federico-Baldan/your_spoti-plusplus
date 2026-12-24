package auth

import (
	"context"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// Spotify's refresh tokens end 180 days after the login, refreshing does not
// extend them: the login date is stored, and only a login changes it.
func TestLoginStoresTheAuthorizationDate(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()
	authorized := func() *time.Time {
		t.Helper()
		var at *time.Time
		if err := s.pool.QueryRow(ctx, `SELECT authorized_at FROM users WHERE spotify_id = 'spotify-user-1'`).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	age := func() {
		t.Helper()
		if _, err := s.pool.Exec(ctx, `UPDATE users SET authorized_at = now() - interval '100 days'`); err != nil {
			t.Fatal(err)
		}
	}
	recent := func(at *time.Time) bool { return at != nil && time.Since(*at).Abs() < time.Minute }

	login(t, s, "/", "good-code", false)
	if at := authorized(); !recent(at) {
		t.Fatalf("first login: %v", at)
	}
	age()
	u, err := db.GetUserBySpotifyID(ctx, s.pool, "spotify-user-1")
	if err != nil {
		t.Fatal(err)
	}
	store := &TokenStore{Pool: s.pool, Log: s.log}
	fresh := spotify.Token{ExpiresAt: time.Now().Add(time.Hour)}
	fresh.AccessToken, fresh.RefreshToken = "a2", "r2"
	if err := store.SaveToken(ctx, u.ID, fresh); err != nil {
		t.Fatal(err)
	}
	if at := authorized(); recent(at) {
		t.Fatalf("a token refresh must not move the date: %v", at)
	}
	login(t, s, "/", "good-code", false)
	if at := authorized(); !recent(at) {
		t.Fatalf("second login: %v", at)
	}
}
