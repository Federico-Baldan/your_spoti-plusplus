package tracker

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// An id Spotify cannot answer for must not keep the other placeholders from
// being filled; a rate limit or a lost connection still ends the pass.
func TestEnrichSkipsOnlyWhatFailsForOneID(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		body   string
		bad    int // how many ids fail, sorted before the good ones
	}{
		"bad request":                     {400, `{}`, 1},
		"server error":                    {500, `{}`, 1},
		"undecodable":                     {200, `<html>`, 1},
		"more bad ids than one batch has": {400, `{}`, 30},
	} {
		t.Run(name, func(t *testing.T) {
			pool := dbtest.New(t)
			ctx := context.Background()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
				w.Header().Set("Content-Type", "application/json")
				if strings.HasPrefix(id, "a") {
					w.WriteHeader(c.status)
					io.WriteString(w, c.body)
					return
				}
				io.WriteString(w, `{"id":"`+id+`","name":"Full","release_date":"2020"}`)
			}))
			defer srv.Close()
			log := slog.New(slog.NewTextHandler(io.Discard, nil))
			sp := spotify.New("id", "secret", &auth.TokenStore{Pool: pool, Log: log}, nil)
			sp.SetBaseURLs(srv.URL+"/v1", srv.URL)
			exp := time.Now().Add(time.Hour)
			u := &db.User{ID: db.NewID(), SpotifyID: "sp", Username: "n", Settings: db.DefaultSettings(), AccessToken: "a",
				RefreshToken: "r", TokenExpiresAt: &exp}
			if err := db.InsertUser(ctx, pool, u); err != nil {
				t.Fatal(err)
			}
			var bad []string
			var albums []db.Album
			for i := range c.bad {
				bad = append(bad, "aa"+string(rune('A'+i)))
				albums = append(albums, db.Album{ID: bad[i]})
			}
			if err := db.UpsertAlbums(ctx, pool, append(albums, db.Album{ID: "bbb"})); err != nil {
				t.Fatal(err)
			}
			if err := db.UpsertArtists(ctx, pool, []db.Artist{{ID: "ccc"}}); err != nil {
				t.Fatal(err)
			}
			if err := markPending(ctx, pool, "albums", append(bad, "bbb"), nil); err != nil {
				t.Fatal(err)
			}
			if err := markPending(ctx, pool, "artists", []string{"ccc"}, nil); err != nil {
				t.Fatal(err)
			}
			var good int
			for range 5 {
				_ = enrichPending(ctx, pool, sp, u.ID)
				if err := pool.QueryRow(ctx, `SELECT count(*) FROM catalog_pending WHERE id IN ('bbb', 'ccc')`).Scan(&good); err != nil {
					t.Fatal(err)
				}
				if good == 0 {
					return
				}
			}
			t.Fatalf("%d good placeholders never fetched", good)
		})
	}
}

// The accounts are synced at once: the placeholders, shared by all, are asked
// for once and not once per account.
func TestEnrichOfSeveralAccountsAsksOnce(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(200 * time.Millisecond)
		io.WriteString(w, `{"id":"bbb","name":"Full","release_date":"2020"}`)
	}))
	defer srv.Close()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sp := spotify.New("id", "secret", &auth.TokenStore{Pool: pool, Log: log}, nil)
	sp.SetBaseURLs(srv.URL+"/v1", srv.URL)
	exp := time.Now().Add(time.Hour)
	var ids []string
	for i := range 3 {
		u := &db.User{ID: db.NewID(), SpotifyID: fmt.Sprint("sp", i), Username: "n", Settings: db.DefaultSettings(),
			AccessToken: "a", RefreshToken: "r", TokenExpiresAt: &exp}
		if err := db.InsertUser(ctx, pool, u); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, u.ID)
	}
	if err := db.UpsertAlbums(ctx, pool, []db.Album{{ID: "bbb"}}); err != nil {
		t.Fatal(err)
	}
	if err := markPending(ctx, pool, "albums", []string{"bbb"}, nil); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Go(func() {
			if err := enrichPending(ctx, pool, sp, id); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Errorf("%d requests", n)
	}
}
