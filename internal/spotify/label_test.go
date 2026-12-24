package spotify

import (
	"strings"
	"testing"
)

// The label of a request is its route, never an id: ids come from URLs that
// users type, and every new label stays in memory for good.
func TestEndpointLabelHasNoIDs(t *testing.T) {
	for path, want := range map[string]string{
		"/tracks/zz1":                            "GET /tracks/{id}",
		"/artists/a-b_c":                         "GET /artists/{id}",
		"/albums/" + strings.Repeat("x", 500):    "GET /albums/{id}",
		"/playlists/p1/items":                    "GET /playlists/{id}/items",
		"/artists/4tZwfgrHOc3mvqYlEYSvVi/albums": "GET /artists/{id}/albums",
		"/me/tracks":                             "GET /me/tracks",
		"/me/top/artists":                        "GET /me/top/artists",
		"/me/player/recently-played":             "GET /me/player/recently-played",
		"/me/player/currently-playing":           "GET /me/player/currently-playing",
		"/me/library/contains":                   "GET /me/library/contains",
		"/search":                                "GET /search",
		"/me":                                    "GET /me",
		"/playlists/37i9dQZF1DXcBWIGoYBM5M/followers/": "GET /playlists/{id}/followers/",
	} {
		if got := endpointLabel("GET", path); got != want {
			t.Errorf("%.60s: %.60q, want %q", path, got, want)
		}
	}
}
