package config

import (
	"strings"
	"testing"
	"time"
)

// REPORTS_URL is an origin: kept without the trailing slash, never with a path.
func TestReportsURL(t *testing.T) {
	for value, want := range map[string]string{"": "", "https://a.example/": "https://a.example", "HTTPS://b.example": "https://b.example"} {
		t.Setenv("REPORTS_URL", value)
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		_ = cfg.ValidateServe() // must not change the value
		if cfg.ReportsURL != want {
			t.Errorf("REPORTS_URL=%q: %q, want %q", value, cfg.ReportsURL, want)
		}
	}
	t.Setenv("REPORTS_URL", "https://a.example/path")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "REPORTS_URL") {
		t.Errorf("error must name REPORTS_URL: %v", err)
	}
}

func TestMCPRegistrationSwitch(t *testing.T) {
	for value, off := range map[string]bool{"": false, "true": false, "false": true} {
		t.Setenv("MCP_REGISTRATION", value)
		c, err := Load()
		if err != nil || c.RegistrationOff != off {
			t.Errorf("MCP_REGISTRATION=%q: off %v, %v", value, c.RegistrationOff, err)
		}
	}
	t.Setenv("MCP_REGISTRATION", "maybe")
	if _, err := Load(); err == nil {
		t.Error("an unknown value is accepted")
	}
}

// TZ is the one time zone setting: of statistics for accounts without their
// own, and of the log times.
func TestTimeZone(t *testing.T) {
	for value, want := range map[string]string{"": "Europe/Rome", "America/New_York": "America/New_York", "UTC": "UTC"} {
		t.Setenv("TZ", value)
		c, err := Load()
		if err != nil || c.DefaultTimezone != want || c.Location.String() != want {
			t.Errorf("TZ=%q: %q %v, %v", value, c.DefaultTimezone, c.Location, err)
		}
	}
	t.Setenv("TZ", "Mars/Olympus")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "TZ: ") {
		t.Errorf("an unknown zone must be refused by name: %v", err)
	}
}

// recently-played has a daily quota: every 2 minutes used it up.
func TestPollIntervalDefault(t *testing.T) {
	t.Setenv("POLL_INTERVAL", "")
	c, err := Load()
	if err != nil || c.PollInterval != 10*time.Minute {
		t.Errorf("POLL_INTERVAL default: %v, %v", c.PollInterval, err)
	}
}
