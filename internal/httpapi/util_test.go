package httpapi

import (
	"net/http"
	"regexp"
	"testing"
)

func TestLang(t *testing.T) {
	cases := map[string]string{
		"":                               "en", // no header: English
		"de":                             "de",
		"de-DE,de;q=0.9,en;q=0.8":        "de",
		"de-AT":                          "de",
		"en-US,en;q=0.9,de;q=0.8":        "en",
		"en":                             "en",
		"fr-FR,fr;q=0.9":                 "en",
		"de;q=0.5,en;q=0.9":              "en",
		"fr;q=0.9,de;q=0.8,en-GB;q=0.95": "en",
		"*":                              "en",
		"it":                             "it",
		"it-IT,it;q=0.9,en;q=0.8":        "it",
		"it-CH,de;q=0.9":                 "it",
		"en-US,en;q=0.9,it;q=0.8":        "en",
	}
	for header, want := range cases {
		r, _ := http.NewRequest(http.MethodGet, "/", nil)
		if header != "" {
			r.Header.Set("Accept-Language", header)
		}
		if got := Lang(r); got != want {
			t.Errorf("Accept-Language %q: %s, want %s", header, got, want)
		}
	}
}

// Public tokens are lower case UUIDs v4.
func TestNewUUIDFormat(t *testing.T) {
	v4 := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	a, b := newUUID(), newUUID()
	if !v4.MatchString(a) || !v4.MatchString(b) || a == b {
		t.Fatalf("%q %q", a, b)
	}
}
