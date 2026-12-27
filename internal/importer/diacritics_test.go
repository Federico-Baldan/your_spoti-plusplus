package importer

import (
	"strings"
	"sync"
	"testing"
)

// Each account imports in its own goroutine: the names they look up must not
// share any buffer.
func TestRemoveDiacriticsFromSeveralImportsAtOnce(t *testing.T) {
	var wg sync.WaitGroup
	for _, name := range []string{"Beyoncé", "Sigur Rós", "Mötley Crüe", "Zoë Keating", "Françoise Hardy", "Antônio Carlos Jobim"} {
		in := strings.Repeat(name+" ", 8)
		want := removeDiacritics(in)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 2000 {
				if got := removeDiacritics(in); got != want {
					t.Errorf("removeDiacritics(%q) = %q, want %q", in, got, want)
					return
				}
			}
		}()
	}
	wg.Wait()
}
