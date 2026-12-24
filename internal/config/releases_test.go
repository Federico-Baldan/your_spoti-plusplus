package config

import "testing"

func TestNewReleasesSwitch(t *testing.T) {
	for value, want := range map[string]bool{"": true, "true": true, "false": false} {
		t.Setenv("NEW_RELEASES", value)
		cfg, err := Load()
		if err != nil || cfg.NewReleases != want {
			t.Errorf("NEW_RELEASES=%q: %v %v", value, cfg.NewReleases, err)
		}
	}
}
