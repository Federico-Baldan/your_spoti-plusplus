package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

// Deleting an account must not take the songs another account marked but never
// played out of the catalog.
func TestDeletingAnAccountKeepsOthersMarkedSongs(t *testing.T) {
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) })
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := e.api.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	other := &db.User{ID: db.NewID(), SpotifyID: "s2", Username: "Other", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, e.api.Pool, other); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE users SET admin = true WHERE id = $1`, e.user.ID)
	exec(`INSERT INTO artists (id, name) VALUES ('ar', 'Artist')`)
	exec(`INSERT INTO albums (id, name, artist_ids) VALUES ('al', 'Album', '{ar}')`)
	for _, id := range []string{"liked", "tagged", "unused"} {
		exec(`INSERT INTO tracks (id, name, album_id, artist_ids, uri) VALUES ($1, $1, 'al', '{ar}', 'spotify:track:' || $1)`, id)
	}
	if err := db.AddSuperlike(ctx, e.api.Pool, e.user.ID, "liked", "Web-UI"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddTrackContext(ctx, e.api.Pool, e.user.ID, "tagged", "mood"); err != nil {
		t.Fatal(err)
	}

	req, _ := http.NewRequest(http.MethodDelete, e.srv.URL+"/api/account/"+other.ID, strings.NewReader(""))
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "tok"})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatal(resp.StatusCode)
	}
	var left []string
	if err := e.api.Pool.QueryRow(ctx, `SELECT coalesce(array_agg(id ORDER BY id), '{}') FROM tracks`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(left, ","); got != "liked,tagged" {
		t.Fatalf("catalog after the deletion: %q", got)
	}
}
