package spotify

import (
	"os"
	"strings"
	"testing"
)

// The account page names every permission in the user's language, not only
// by Spotify's id.
func TestAccountPageNamesEveryScope(t *testing.T) {
	b, err := os.ReadFile("../../web/src/pages/settings/AccountTab.tsx")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range Scopes {
		if !strings.Contains(string(b), `"`+s+`":`) {
			t.Errorf("%s has no label", s)
		}
	}
}
