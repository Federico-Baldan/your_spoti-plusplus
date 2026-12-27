package importer

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

// counting points the service to a Spotify that answers like fakeSpotify and
// notes every request.
func counting(t *testing.T, s *Service) func() []string {
	var mu sync.Mutex
	var calls []string
	answer := fakeSpotify(t, &[]string{})
	t.Cleanup(answer.Close)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls = append(calls, strings.TrimPrefix(r.URL.RequestURI(), "/v1"))
		mu.Unlock()
		resp, err := http.Get(answer.URL + r.URL.RequestURI())
		if err != nil {
			t.Error(err)
			return
		}
		defer resp.Body.Close()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		io.Copy(w, resp.Body) //nolint:errcheck
	}))
	t.Cleanup(srv.Close)
	s.spotify.SetBaseURLs(srv.URL+"/v1", srv.URL)
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		out := calls
		calls = nil
		return out
	}
}

func played(id, at string) string {
	return fmt.Sprintf(`{"ts":%q,"ms_played":120000,"spotify_track_uri":"spotify:track:%s","master_metadata_track_name":"N","master_metadata_album_artist_name":"A"}`, at, id)
}

// A song that is in the catalogue (listened to before, imported before, or by
// another account) costs no request: an import has 200 lookups a day.
func TestImportAsksSpotifyForUnknownSongsOnly(t *testing.T) {
	s, u, _ := setup(t)
	calls := counting(t, s)
	run := func(entries ...string) {
		t.Helper()
		id := db.NewID()
		f := write(t, s.Dir(id), "000.json", "["+strings.Join(entries, ",")+"]")
		if _, err := s.process(context.Background(), u.ID, id, TypeFullPrivacy, []string{f}, 0); err != nil {
			t.Fatal(err)
		}
	}
	run(played("t1", "2020-01-01T10:00:00Z"))
	if got := calls(); len(got) != 3 { // the song, its album, its artist
		t.Fatalf("first import sent %v", got)
	}
	run(played("t1", "2020-01-02T10:00:00Z"))
	if got := calls(); len(got) != 0 {
		t.Errorf("a known song was asked again: %v", got)
	}
	var n int
	if err := s.pool.QueryRow(context.Background(), `SELECT count(*) FROM plays WHERE track_id = 't1'
		AND album_id = 'al1' AND primary_artist_id = 'ar1' AND duration_ms = 200000`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("%d plays stored, %v", n, err)
	}

	// With a placeholder album the song is read again, so that the placeholder
	// keeps its name.
	if _, err := s.pool.Exec(context.Background(), `INSERT INTO catalog_pending (kind, id) VALUES ('albums', 'al1')`); err != nil {
		t.Fatal(err)
	}
	run(played("t1", "2020-01-03T10:00:00Z"))
	if got := calls(); len(got) == 0 || got[0] != "/tracks/t1" {
		t.Errorf("sent %v", got)
	}
}

// A name without brackets is searched once: the second search would be the
// first one again.
func TestImportSearchesANameOnce(t *testing.T) {
	s, u, _ := setup(t)
	calls := counting(t, s)
	id := db.NewID()
	f := write(t, s.Dir(id), "000.json", `[{"endTime":"2019-05-01 10:30","artistName":"X","trackName":"Unknown","msPlayed":200000}]`)
	if _, err := s.process(context.Background(), u.ID, id, TypePrivacy, []string{f}, 0); err != nil {
		t.Fatal(err)
	}
	if got := calls(); len(got) != 1 {
		t.Errorf("sent %v", got)
	}
}
