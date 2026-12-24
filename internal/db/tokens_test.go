package db_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
)

// stored returns the two token columns as they are in the database.
func stored(t *testing.T, q db.Querier, id string) (string, string) {
	t.Helper()
	var a, r string
	if err := q.QueryRow(context.Background(), `SELECT coalesce(access_token, ''), coalesce(refresh_token, '')
		FROM users WHERE id = $1`, id).Scan(&a, &r); err != nil {
		t.Fatal(err)
	}
	return a, r
}

func loaded(t *testing.T, q db.Querier, id string) (string, string) {
	t.Helper()
	u, err := db.GetUser(context.Background(), q, id)
	if err != nil {
		t.Fatal(err)
	}
	return u.AccessToken, u.RefreshToken
}

// A dump of the database does not give access to anybody's Spotify account.
func TestSpotifyTokensAreEncryptedAtRest(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	u := &db.User{ID: db.NewID(), SpotifyID: "s1", Username: "A", Settings: db.DefaultSettings(),
		AccessToken: "plain-one", RefreshToken: "plain-two"}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	check := func(step, wantA, wantR string) {
		t.Helper()
		a, r := stored(t, pool, u.ID)
		if !strings.HasPrefix(a, "enc:v1:") || !strings.HasPrefix(r, "enc:v1:") || strings.Contains(a+r, "plain") {
			t.Errorf("%s: stored as %q %q", step, a, r)
		}
		if a, r := loaded(t, pool, u.ID); a != wantA || r != wantR {
			t.Errorf("%s: loaded %q %q", step, a, r)
		}
	}
	check("insert", "plain-one", "plain-two")

	// Spotify does not always send a new refresh token: the old one stays.
	if err := db.UpdateSpotifyTokens(ctx, pool, u.ID, "plain-three", "", time.Now(), ""); err != nil {
		t.Fatal(err)
	}
	check("update", "plain-three", "plain-two")

	// a value copied to another account is not readable there
	other := &db.User{ID: db.NewID(), SpotifyID: "s2", Username: "B", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, pool, other); err != nil {
		t.Fatal(err)
	}
	if a, r := stored(t, pool, other.ID); a != "" || r != "" {
		t.Errorf("no tokens stored as %q %q", a, r)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET refresh_token =
		(SELECT refresh_token FROM users WHERE id = $1) WHERE id = $2`, u.ID, other.ID); err != nil {
		t.Fatal(err)
	}
	if _, r := loaded(t, pool, other.ID); r != "" {
		t.Errorf("copied value read as %q", r)
	}
}

// Only sealed values count: what is in the column otherwise is no login. With
// another SESSION_KEY the values are unreadable but kept, so that the old key
// brings them back.
func TestUnreadableStoredTokens(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	t.Cleanup(func() { db.SetTokenKey(dbtest.TokenKey) })
	u := &db.User{ID: db.NewID(), SpotifyID: "s", Username: "A", Settings: db.DefaultSettings()}
	u.AccessToken, u.RefreshToken = "first", "second"
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	id := u.ID
	if n, err := db.UnreadableTokens(ctx, pool); err != nil || n != 0 {
		t.Fatalf("%d unreadable, %v", n, err)
	}
	bare := &db.User{ID: db.NewID(), SpotifyID: "s2", Username: "B", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, pool, bare); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET access_token = 'bare', refresh_token = 'bare' WHERE id = $1`, bare.ID); err != nil {
		t.Fatal(err)
	}
	if a, r := loaded(t, pool, bare.ID); a != "" || r != "" {
		t.Errorf("a value that is not sealed reads as %q %q", a, r)
	}
	if n, err := db.UnreadableTokens(ctx, pool); err != nil || n != 1 {
		t.Fatalf("%d unreadable, %v", n, err)
	}
	a, r := stored(t, pool, id)

	db.SetTokenKey(strings.Repeat("o", 32))
	if a, r := loaded(t, pool, id); a != "" || r != "" {
		t.Errorf("other key reads %q %q", a, r)
	}
	if n, err := db.UnreadableTokens(ctx, pool); err != nil || n != 2 {
		t.Errorf("other key: %d unreadable, %v", n, err)
	}
	if a2, r2 := stored(t, pool, id); a2 != a || r2 != r {
		t.Error("unreadable values were changed")
	}
}
