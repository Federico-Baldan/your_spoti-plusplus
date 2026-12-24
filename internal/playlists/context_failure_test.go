package playlists

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

// Only an answer about the playlist itself is stored as "name unknown" (and
// not asked again for 7 days).
func TestContextNameIsNotGivenUpForOtherFailures(t *testing.T) {
	for name, c := range map[string]struct {
		status int // of the playlist request; 0 = the connection drops
		token  bool
		stored int
	}{
		"not found":              {status: 404, stored: 404},
		"forbidden":              {status: 403, stored: 403},
		"network error":          {status: 0},
		"server error":           {status: 500},
		"token endpoint refuses": {status: 200, token: true},
		"login revoked":          {status: 200, token: true},
	} {
		t.Run(name, func(t *testing.T) {
			s, f, u := setup(t)
			if _, err := db.InsertPlays(ctx, s.pool, []db.Play{{UserID: u.ID, TrackID: "t", AlbumID: "al", PrimaryArtistID: "ar",
				ArtistIDs: []string{"ar"}, PlayedAt: time.Now(), DurationMs: 1, Source: "live",
				ContextType: new("playlist"), ContextURI: new("spotify:playlist:other")}}); err != nil {
				t.Fatal(err)
			}
			if c.token {
				if _, err := s.pool.Exec(ctx, `UPDATE users SET token_expires_at = now() - interval '1 hour' WHERE id = $1`, u.ID); err != nil {
					t.Fatal(err)
				}
			}
			f.fail = func(w http.ResponseWriter, r *http.Request) bool {
				if r.URL.Path == "/api/token" {
					code := `invalid_client`
					if name == "login revoked" {
						code = `invalid_grant`
					}
					w.WriteHeader(400)
					io.WriteString(w, `{"error":"`+code+`"}`)
					return true
				}
				if c.status == 0 {
					if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
						conn.Close()
					}
					return true
				}
				w.WriteHeader(c.status)
				io.WriteString(w, `{}`)
				return true
			}
			err := s.ResolveContextNames(ctx, u, 10)
			var stored int
			if e := s.pool.QueryRow(ctx, `SELECT coalesce(max(status), 0) FROM context_names`).Scan(&stored); e != nil {
				t.Fatal(e)
			}
			if stored != c.stored || (c.stored == 0) != (err != nil) {
				t.Fatalf("stored %d (want %d), err %v", stored, c.stored, err)
			}
		})
	}
}
