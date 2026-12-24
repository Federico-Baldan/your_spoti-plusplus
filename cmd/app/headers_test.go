package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// No page of the app may be framed, also not under the prefixes of other
// routes that fall through to the web UI, and its scripts come from itself.
func TestAppPagesCannotBeFramed(t *testing.T) {
	dist := fstest.MapFS{"index.html": {Data: []byte("<title>app</title>")}}
	h := securityHeaders("https://reports.example.net", spaHandler(dist))
	for _, path := range []string{"/", "/settings/account", "/mcp", "/mcpx", "/mcp-anything", "/.well-known/x", "/report-view/"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Errorf("%s: X-Frame-Options %q", path, got)
		}
		csp := rec.Header().Get("Content-Security-Policy")
		for _, want := range []string{"default-src 'self';", "script-src 'self';", "frame-ancestors 'none'", "object-src 'none'",
			"base-uri 'none'", "frame-src 'self' https://reports.example.net;"} {
			if !strings.Contains(csp, want) {
				t.Errorf("%s: CSP misses %q: %s", path, want, csp)
			}
		}
	}
}

func TestPolicyWithoutReportsHost(t *testing.T) {
	rec := httptest.NewRecorder()
	securityHeaders("", http.NotFoundHandler()).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-src 'self';") {
		t.Errorf("CSP: %s", csp)
	}
}
