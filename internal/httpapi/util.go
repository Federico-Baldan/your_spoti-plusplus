package httpapi

import (
	"net/http"
	"regexp"
	"uuid"

	"golang.org/x/text/language"
)

// spotifyIDRe: Spotify ids are 22 base62 characters; shorter ones stay allowed
// (local test data), longer or other characters never are one.
var spotifyIDRe = regexp.MustCompile(`^[0-9A-Za-z]{1,22}$`)

func spotifyID(s string) bool { return spotifyIDRe.MatchString(s) }

// newUUID returns a random UUID v4, the format of public tokens.
func newUUID() string { return uuid.NewV4().String() }

// Lang is the language of server-rendered pages: "de" or "it" when the
// preferred language of the Accept-Language header is German or Italian, else
// "en" (also without a usable header).
func Lang(r *http.Request) string {
	tags, _, err := language.ParseAcceptLanguage(r.Header.Get("Accept-Language"))
	if err != nil || len(tags) == 0 {
		return "en"
	}
	switch base, _ := tags[0].Base(); base.String() {
	case "de", "it":
		return base.String()
	}
	return "en"
}
