package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func (t *tools) registerReleases(s *mcp.Server) {
	addTool(s, t, &mcp.Tool{Name: "new_releases", Annotations: readLocal("New releases"),
		Description: "New releases (albums and singles/EPs) of the last year by the artists the user follows on Spotify, newest first, from the server's cache (read every day, artist by artist: checked of followed artists so far). isNew: recent and found since the user last opened the page. missingScope: the user has to reconnect Spotify first. type: album, single or both (default). limit 1-50 (default 20)."},
		t.newReleases)
}

type releasesIn struct {
	Type  string `json:"type,omitempty" jsonschema:"album or single; default both"`
	Limit int    `json:"limit,omitempty" jsonschema:"1-50, default 20"`
}

func (t *tools) newReleases(ctx context.Context, c *caller, in releasesIn) (any, error) {
	switch in.Type {
	case "", "album", "single":
	default:
		return nil, userErrorf("type: album or single expected, got %q", in.Type)
	}
	return t.d.Releases.List(ctx, c.user, in.Type, clamp(in.Limit, 20, 50), 0, nil)
}
