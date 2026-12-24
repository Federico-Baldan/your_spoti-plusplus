package notify

import (
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/web"
)

func TestLatestVersion(t *testing.T) {
	for in, want := range map[string]string{
		"# Release notes\n\n## v2.1.0 · 2027-01-01\n\ntext\n\n## v2.0.0": "2.1.0",
		"## 2.0.0\n":   "2.0.0",
		"nothing here": "",
	} {
		if got := LatestVersion(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	if LatestVersion(web.Changelog) == "" {
		t.Error("the bundled release notes have no version heading")
	}
}
