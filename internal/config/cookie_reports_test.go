package config

import (
	"strings"
	"testing"
)

// Cookies ignore ports: a reports address on the app's host could set them.
func TestReportsNeedAnotherHostName(t *testing.T) {
	for _, c := range []struct {
		base, reports string
		ok            bool
	}{
		{"http://127.0.0.1:8080", "http://127.0.0.1:9000", false},
		{"https://music.example.com", "https://MUSIC.example.com:8443", false},
		{"https://music.example.com", "https://music.example.com", false},
		{"https://music.example.com", "https://music-reports.example.com", true},
		{"http://127.0.0.1:8080", "http://localhost:8080", true},
	} {
		t.Setenv("BASE_URL", c.base)
		t.Setenv("REPORTS_URL", c.reports)
		_, err := Load()
		if (err == nil) != c.ok {
			t.Errorf("BASE_URL=%s REPORTS_URL=%s: %v", c.base, c.reports, err)
		}
		if err != nil && !strings.Contains(err.Error(), "REPORTS_URL") {
			t.Errorf("error must name REPORTS_URL: %v", err)
		}
	}
}

// Over plain HTTP nothing stops a sibling subdomain from setting the app's
// cookies, so a report there does not get its own origin (no scripts that can
// reach document.cookie). With HTTPS the __Host- prefix protects them.
func TestReportsOwnOrigin(t *testing.T) {
	for _, c := range []struct {
		base, reports string
		own           bool
	}{
		{"http://127.0.0.1:8080", "", false},
		{"https://music.example.com", "https://music-reports.example.com", true},
		{"http://music.example.com", "http://music-reports.example.com", false},
		{"http://music.home.lan:8080", "http://reports.music.home.lan:8080", false},
		{"http://music.example.com", "http://example.net", true},
		{"http://127.0.0.1:8080", "http://localhost:8080", true},
		{"http://192.168.0.2:8080", "http://192.168.0.3:8080", true},
		{"http://nas:8080", "http://reports:8080", true},
	} {
		t.Setenv("BASE_URL", c.base)
		t.Setenv("REPORTS_URL", c.reports)
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.ReportsOwnOrigin(); got != c.own {
			t.Errorf("BASE_URL=%s REPORTS_URL=%s: own origin %v, want %v", c.base, c.reports, got, c.own)
		}
	}
}

// The scheme of a URL is case-insensitive: HTTPS:// is HTTPS, with secure
// cookies, and is written in lower case where the address is passed on.
func TestUpperCaseSchemeIsHTTPS(t *testing.T) {
	t.Setenv("BASE_URL", "HTTPS://music.example.com/")
	t.Setenv("REPORTS_URL", "Https://music-reports.example.com")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !c.SecureCookies || c.CookieName("ys") != "__Host-ys" || c.PlainHTTPExposed() || !c.ReportsOwnOrigin() {
		t.Errorf("secure %v, cookie %q, exposed %v, own origin %v", c.SecureCookies, c.CookieName("ys"), c.PlainHTTPExposed(), c.ReportsOwnOrigin())
	}
	if c.BaseURL != "https://music.example.com" || c.ReportsURL != "https://music-reports.example.com" ||
		c.SpotifyRedirectURI() != "https://music.example.com/api/oauth/spotify/callback" {
		t.Errorf("%s %s", c.BaseURL, c.ReportsURL)
	}
}
