package stats_test

import (
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
)

// Plays of albums without a release date must not pull the average year down.
func TestAverageReleaseYearIgnoresUndatedAlbums(t *testing.T) {
	s, pool, u := setup(t)
	if err := db.UpsertAlbums(ctx, pool, []db.Album{{ID: "al3", Name: "Undated", ArtistIDs: []string{"ar1"}}}); err != nil {
		t.Fatal(err)
	}
	undated := func(at string) {
		t.Helper()
		if _, err := db.InsertPlays(ctx, pool, []db.Play{{UserID: u.ID, TrackID: "t9", AlbumID: "al3", PrimaryArtistID: "ar1",
			ArtistIDs: []string{"ar1"}, PlayedAt: utc(at), DurationMs: 1, Source: "live"}}); err != nil {
			t.Fatal(err)
		}
	}
	start, end := utc("2026-01-01T00:00:00Z"), utc("2026-03-01T00:00:00Z")
	row := func() map[string]any {
		t.Helper()
		return decode(t)(s.AlbumDateRatio(ctx, u, start, end, stats.SplitAll)).([]any)[0].(map[string]any)
	}
	undated("2026-01-05T12:00:00Z")
	if got := row(); got["totalYear"] != nil || got["count"] != 1.0 {
		t.Fatalf("no dated play: %v", got)
	}
	play(t, pool, u, "t1", utc("2026-01-06T12:00:00Z"))
	if got := row(); got["totalYear"] != 2015.0 || got["count"] != 2.0 {
		t.Fatalf("one dated, one undated: %v", got)
	}
}
