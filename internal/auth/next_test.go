package auth

import "testing"

// Browsers drop tabs and newlines and read "\" as "/": "/<TAB>/host" would
// leave the site.
func TestSafeNext(t *testing.T) {
	for _, bad := range []string{
		"", "history", "https://evil.example/x", "//evil.example/x", "/\\evil.example", "/\t/evil.example/x",
		"/\n/evil.example", "/\r/evil.example", "/\x00/evil.example", "/a\\..\\b", "/\x7f/evil.example",
	} {
		if got := safeNext(bad); got != "/" {
			t.Errorf("safeNext(%q) = %q, want /", bad, got)
		}
	}
	for _, good := range []string{"/", "/history", "/reports/3?from=mail#top", "/library?q=a%20b&x=%2F%2Fy", "/search/beyoncé"} {
		if got := safeNext(good); got != good {
			t.Errorf("safeNext(%q) = %q", good, got)
		}
	}
}
