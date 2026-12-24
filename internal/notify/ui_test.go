package notify

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The server writes texts in every language the web app offers.
func TestServerSpeaksEveryLanguageOfTheWebApp(t *testing.T) {
	b, err := os.ReadFile("../../web/src/i18n/index.ts")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`export const LANGUAGES = \[([^\]]*)\]`).FindSubmatch(b)
	if m == nil {
		t.Fatal("LANGUAGES not found")
	}
	var web []string
	for _, l := range regexp.MustCompile(`"([a-z-]+)"`).FindAllSubmatch(m[1], -1) {
		web = append(web, string(l[1]))
	}
	server := slices.Clone(Languages)
	slices.Sort(web)
	slices.Sort(server)
	if !slices.Equal(web, server) || !slices.Contains(server, "it") {
		t.Errorf("web %v, server %v", web, server)
	}
}

// The settings page lists every event.
func TestSettingsPageListsEveryEvent(t *testing.T) {
	b, err := os.ReadFile("../../web/src/lib/notifications.ts")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range Events {
		if !strings.Contains(string(b), `"`+e.Key+`"`) {
			t.Errorf("%s is missing", e.Key)
		}
	}
}
