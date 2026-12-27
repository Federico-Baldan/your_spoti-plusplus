package auth

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// Spotify refusing an old refresh token must not remove the tokens a login
// stored while that request was on its way.
func TestRefusedRefreshKeepsANewerLogin(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()
	exp := time.Now().Add(-time.Minute)
	u := &db.User{ID: db.NewID(), SpotifyID: "s1", Username: "u", Settings: db.DefaultSettings(),
		AccessToken: "old-access", RefreshToken: "old-refresh", TokenExpiresAt: &exp,
		Scopes: strings.Join(spotify.Scopes, " ")}
	if err := db.InsertUser(ctx, s.pool, u); err != nil {
		t.Fatal(err)
	}
	store := &TokenStore{Pool: s.pool, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	// A token endpoint that answers after a login has stored new tokens.
	login := true
	accounts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if login {
			if err := db.UpdateSpotifyTokens(ctx, s.pool, u.ID, "new-access", "new-refresh", time.Now().Add(time.Hour), ""); err != nil {
				t.Error(err)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"error":"invalid_grant"}`)
	}))
	t.Cleanup(accounts.Close)
	sp := spotify.New("cid", "secret", store, nil)
	sp.SetBaseURLs(accounts.URL+"/v1", accounts.URL)

	if _, err := sp.Me(ctx, u.ID); err == nil {
		t.Fatal("the refused refresh is an error")
	}
	access, refresh, _, err := store.LoadToken(ctx, u.ID)
	if err != nil || access != "new-access" || refresh != "new-refresh" {
		t.Fatalf("after the login: %q %q %v", access, refresh, err)
	}
	// A refused token that is still the stored one is removed as before.
	login = false
	if err := db.UpdateSpotifyTokens(ctx, s.pool, u.ID, "stale", "dead-refresh", exp, ""); err != nil {
		t.Fatal(err)
	}
	_, _ = sp.Me(ctx, u.ID)
	if access, refresh, _, err = store.LoadToken(ctx, u.ID); err != nil || access != "" || refresh != "" {
		t.Fatalf("revoked tokens stay: %q %q %v", access, refresh, err)
	}
}
