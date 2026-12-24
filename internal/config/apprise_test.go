package config

import (
	"strings"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/notify"
)

func TestApprise(t *testing.T) {
	set := func(url, key, urls, tag string) {
		t.Setenv("APPRISE_API_URL", url)
		t.Setenv("APPRISE_CONFIG_KEY", key)
		t.Setenv("APPRISE_URLS", urls)
		t.Setenv("APPRISE_TAG", tag)
	}
	for _, c := range []struct{ url, key, urls, tag, mode string }{
		{"", "", "", "", ""},
		{"http://apprise:8000", "my-key_1", "", "phone", "key"},
		{"https://me:pass@host/apprise/", "", "json://a tgram://b/c", "", "urls"},
	} {
		set(c.url, c.key, c.urls, c.tag)
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if want := (notify.Target{URL: c.url, Key: c.key, URLs: c.urls, Tag: c.tag}); cfg.Apprise != want || cfg.Apprise.Mode() != c.mode {
			t.Errorf("%q: %+v", c.url, cfg.Apprise)
		}
	}
	for name, c := range map[string][3]string{
		"no key and no urls":  {"http://apprise:8000", "", ""},
		"both":                {"http://apprise:8000", "k", "json://a"},
		"key without server":  {"", "secret-value", ""},
		"urls without server": {"", "", "json://secret-value"},
		"other scheme":        {"file:///secret-value", "k", ""},
		"no host":             {"http:///secret-value", "k", ""},
		"not an address":      {"secret-value:8000", "k", ""},
		"query":               {"http://h/?secret-value=1", "k", ""},
		"key with a path":     {"http://h", "a/../secret-value", ""},
	} {
		set(c[0], c[1], c[2], "")
		_, err := Load()
		if err == nil || !strings.Contains(err.Error(), "APPRISE_") {
			t.Errorf("%s: %v", name, err)
		} else if strings.Contains(err.Error(), "secret-value") {
			t.Errorf("%s: the message contains the value: %v", name, err)
		}
	}
}
