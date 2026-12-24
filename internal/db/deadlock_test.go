package db_test

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
)

// Two syncs that store the same albums and artists in opposite order must not
// deadlock.
func TestCatalogUpsertsInOppositeOrder(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	var tracks []db.Track
	var albums []db.Album
	var artists []db.Artist
	for i := range 300 {
		id := fmt.Sprintf("id%04d", i)
		tracks = append(tracks, db.Track{ID: id, Name: "n", ArtistIDs: []string{}})
		albums = append(albums, db.Album{ID: id, Name: "n", ArtistIDs: []string{}})
		artists = append(artists, db.Artist{ID: id, Name: "n"})
	}
	var wg sync.WaitGroup
	for w := range 2 {
		tr, al, ar := slices.Clone(tracks), slices.Clone(albums), slices.Clone(artists)
		if w == 1 {
			slices.Reverse(tr)
			slices.Reverse(al)
			slices.Reverse(ar)
		}
		wg.Go(func() {
			for range 20 {
				if err := db.UpsertTracks(ctx, pool, tr); err != nil {
					t.Error("tracks:", err)
					return
				}
				if err := db.UpsertAlbums(ctx, pool, al); err != nil {
					t.Error("albums:", err)
					return
				}
				if err := db.UpsertArtists(ctx, pool, ar); err != nil {
					t.Error("artists:", err)
					return
				}
			}
		})
	}
	wg.Wait()
}
