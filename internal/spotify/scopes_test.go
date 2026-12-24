package spotify

import (
	"slices"
	"strings"
	"testing"
)

// Spotify gives Development Mode apps no profile data, and may leave the two
// profile scopes out of the granted list: that must not ask for a reconnect.
func TestProfileScopesAreNotMissing(t *testing.T) {
	granted := slices.DeleteFunc(slices.Clone(Scopes), func(s string) bool {
		return s == "user-read-email" || s == "user-read-private"
	})
	if got := MissingScopes(strings.Join(granted, " ")); len(got) != 0 {
		t.Fatalf("missing %v", got)
	}
	if got := MissingScopes(strings.Join(granted[1:], " ")); !slices.Equal(got, granted[:1]) {
		t.Fatalf("other scopes still count: %v", got)
	}
}
