package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func (t *tools) registerGenres(s *mcp.Server) {
	addTool(s, t, &mcp.Tool{Name: "top_genres", Annotations: readLocal("Top genres"),
		Description: "The most listened genres of a period. A play counts in every genre of its main artist, so shares add up to more than 100 %. Genres come from Spotify, else (if the server has the lookup on) from MusicBrainz; plays_with_genre_percent says how much of the listening has one. limit 1-50 (default 10). Default period last30."},
		t.topGenres)
}

type genreIn struct {
	periodIn
	Limit int `json:"limit,omitempty" jsonschema:"Number of genres, 1-50, default 10"`
}

type genreOut struct {
	Genre   string   `json:"genre"`
	Plays   int64    `json:"plays"`
	Minutes float64  `json:"minutes"`
	Share   float64  `json:"share_percent"`
	Artists []string `json:"top_artists"`
}

func (t *tools) topGenres(ctx context.Context, c *caller, in genreIn) (any, error) {
	p, err := c.period(in.periodIn, "last30")
	if err != nil {
		return nil, err
	}
	res, err := t.d.Stats.TopGenres(ctx, c.user, p.Start, p.End, clamp(in.Limit, 10, 50), 0)
	if err != nil {
		return nil, err
	}
	out := []genreOut{}
	for _, g := range res.Genres {
		names := []string{}
		for _, a := range g.Artists {
			names = append(names, a.Name)
		}
		out = append(out, genreOut{g.Genre, g.Count, minutes(g.DurationMs), pct(float64(g.Count), float64(res.Total.Count)), names})
	}
	return struct {
		Period    periodOut  `json:"period"`
		Covered   float64    `json:"plays_with_genre_percent"`
		Count     int        `json:"genre_count"`
		Genres    []genreOut `json:"genres"`
		Attribute string     `json:"attribution,omitempty"`
	}{c.out(p), pct(float64(res.Covered.Count), float64(res.Total.Count)), res.GenreCount, out, genreAttribution(res.MusicBrainz)}, nil
}

func genreAttribution(musicBrainz bool) string {
	if musicBrainz {
		return "Genre data partly from MusicBrainz (CC BY-NC-SA 3.0)"
	}
	return ""
}
