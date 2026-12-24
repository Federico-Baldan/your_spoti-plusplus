package config

import (
	"strings"
	"testing"
)

// The MusicBrainz lookup sends artist ids to a third party: off unless asked.
func TestGenreLookupIsOptIn(t *testing.T) {
	for value, want := range map[string]bool{"": false, "off": false, "musicbrainz": true} {
		t.Setenv("GENRE_LOOKUP", value)
		cfg, err := Load()
		if err != nil || cfg.GenreLookup != want {
			t.Errorf("GENRE_LOOKUP=%q: %v %v", value, cfg.GenreLookup, err)
		}
	}
	t.Setenv("GENRE_LOOKUP", "yes")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "GENRE_LOOKUP") {
		t.Errorf("unknown value: %v", err)
	}
}
