package importer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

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

// While an import waits for Spotify's limit its state says until when: it
// would look hung for hours otherwise.
func TestWaitingImportSaysUntilWhen(t *testing.T) {
	s, u, _ := setup(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, `{"error":{"status":429,"message":"Too many requests","reason":"QUOTA_EXCEEDED"}}`)
	}))
	defer srv.Close()
	s.spotify.SetBaseURLs(srv.URL+"/v1", srv.URL)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	id := db.NewID()
	f := write(t, s.Dir(id), "000.json", "["+played("t1", "2020-01-01T10:00:00Z")+"]")
	if _, err := s.pool.Exec(ctx, `INSERT INTO import_states (id, user_id, type, status, total, current, files)
		VALUES ($1, $2, $3, 'progress', 1, 0, '[]')`, id, u.ID, TypeFullPrivacy); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.process(ctx, u.ID, id, TypeFullPrivacy, []string{f}, 0)
		done <- err
	}()
	var until *time.Time
	for deadline := time.Now().Add(5 * time.Second); until == nil && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		list, err := s.List(ctx, u.ID)
		if err != nil || len(list) != 1 {
			t.Fatal(list, err)
		}
		until = list[0].WaitingUntil
	}
	if until == nil || time.Until(*until) < 59*time.Minute {
		t.Fatalf("waiting until %v", until)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if list, err := s.List(context.Background(), u.ID); err != nil || list[0].WaitingUntil != nil {
		t.Errorf("still waiting: %+v %v", list, err)
	}
}

// The row of a known song goes back to the catalogue when it was removed in
// between (an account deleted during a long import): it must keep its name.
func TestKnownSongKeepsItsName(t *testing.T) {
	s, u, _ := setup(t)
	id := db.NewID()
	f := write(t, s.Dir(id), "000.json", "["+played("t1", "2020-01-01T10:00:00Z")+"]")
	if _, err := s.process(context.Background(), u.ID, id, TypeFullPrivacy, []string{f}, 0); err != nil {
		t.Fatal(err)
	}
	tr, err := s.knownTrack(context.Background(), "t1")
	if err != nil || tr == nil || tr.Name != "Track t1" || tr.URI != "spotify:track:t1" {
		t.Fatalf("%+v %v", tr, err)
	}
}

// An import that takes a song from the catalogue leaves its row as it is,
// also the columns the reused row does not carry.
func TestImportLeavesAKnownSongUntouched(t *testing.T) {
	s, u, _ := setup(t)
	ctx := context.Background()
	run := func(at string) {
		t.Helper()
		id := db.NewID()
		f := write(t, s.Dir(id), "000.json", "["+played("t1", at)+"]")
		if _, err := s.process(ctx, u.ID, id, TypeFullPrivacy, []string{f}, 0); err != nil {
			t.Fatal(err)
		}
	}
	row := func() (out string) {
		t.Helper()
		if err := s.pool.QueryRow(ctx, `SELECT t::text FROM tracks t WHERE id = 't1'`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	run("2020-01-01T10:00:00Z")
	if _, err := s.pool.Exec(ctx, `UPDATE tracks SET external_ids = '{"isrc":"X1"}',
		external_urls = '{"spotify":"https://open.spotify.com/track/t1"}', href = 'h' WHERE id = 't1'`); err != nil {
		t.Fatal(err)
	}
	before := row()
	run("2020-01-02T10:00:00Z")
	if after := row(); after != before {
		t.Errorf("row changed:\n%s\n%s", before, after)
	}
}
