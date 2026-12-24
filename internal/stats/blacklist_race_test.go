package stats_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

// Artists blocked at the same moment must all stay blocked.
func TestConcurrentBlacklistingKeepsAll(t *testing.T) {
	s, pool, u := setup(t)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			if err := s.SetArtistBlacklisted(ctx, u, fmt.Sprintf("artist%d", i), true); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	got, err := db.GetUser(ctx, pool, u.ID)
	if err != nil || len(got.Settings.BlacklistedArtists) != 20 {
		t.Fatalf("%v %v", err, got.Settings.BlacklistedArtists)
	}
}
