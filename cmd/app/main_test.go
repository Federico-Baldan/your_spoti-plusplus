package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// The log times are in the zone of TZ, also when it is not set and the machine
// (a container without it) runs on UTC.
func TestLogTimesFollowTZ(t *testing.T) {
	previous := time.Local
	t.Cleanup(func() { time.Local = previous })
	for value, want := range map[string]string{"": "Europe/Rome", "Asia/Kolkata": "Asia/Kolkata"} {
		time.Local = time.UTC
		t.Setenv("TZ", value)
		if _, err := loadConfig(); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		slog.New(slog.NewTextHandler(&out, nil)).Info("x")
		zone, _ := time.LoadLocation(want)
		offset := time.Now().In(zone).Format("Z07:00")
		if first, _, _ := strings.Cut(out.String(), " "); time.Local.String() != want || !strings.HasSuffix(first, offset) {
			t.Errorf("TZ=%q: zone %s, log %q, want offset %s", value, time.Local, first, offset)
		}
	}
}
