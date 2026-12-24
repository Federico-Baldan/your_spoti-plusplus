package mcpserver

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func (t *tools) registerPodcasts(s *mcp.Server) {
	addTool(s, t, &mcp.Tool{Name: "podcast_stats", Annotations: readLocal("Podcast and audiobook statistics"),
		Description: "Spoken audio of a period, kept apart from the music statistics: listened minutes, number of episodes (and audiobook chapters) and shows, music_minutes for comparison (sum of track lengths), top shows and top episodes by time listened. From the imported extended Spotify data export (imported_until), later episodes only as measured by the skip tracker; audiobooks only from the import. kind: episode, audiobook or both (default). limit 1-50 (default 10). Default period last30."},
		t.podcastStats)
}

type podcastIn struct {
	periodIn
	Kind  string `json:"kind,omitempty" jsonschema:"episode or audiobook; default both"`
	Limit int    `json:"limit,omitempty" jsonschema:"Number of shows and episodes, 1-50, default 10"`
}

func (t *tools) podcastStats(ctx context.Context, c *caller, in podcastIn) (any, error) {
	switch in.Kind {
	case "", "episode", "audiobook":
	default:
		return nil, userErrorf("kind: episode or audiobook expected, got %q", in.Kind)
	}
	p, err := c.period(in.periodIn, "last30")
	if err != nil {
		return nil, err
	}
	sum, err := t.d.Stats.SpokenSummary(ctx, c.user, p.Start, p.End, in.Kind)
	if err != nil {
		return nil, err
	}
	limit := clamp(in.Limit, 10, 50)
	shows, err := t.d.Stats.SpokenShows(ctx, c.user, p.Start, p.End, in.Kind, limit, 0)
	if err != nil {
		return nil, err
	}
	episodes, err := t.d.Stats.SpokenEpisodes(ctx, c.user, p.Start, p.End, in.Kind, nil, limit, 0)
	if err != nil {
		return nil, err
	}
	for i := range shows {
		shows[i].LastPlayedAt = shows[i].LastPlayedAt.In(c.loc)
	}
	for i := range episodes {
		episodes[i].LastPlayedAt = episodes[i].LastPlayedAt.In(c.loc)
	}
	var imported *string
	if sum.ImportedUntil != nil {
		s := c.ts(*sum.ImportedUntil)
		imported = &s
	}
	return struct {
		Period        periodOut `json:"period"`
		Minutes       float64   `json:"minutes"`
		Episodes      int       `json:"episodes"`
		Shows         int       `json:"shows"`
		MusicMinutes  float64   `json:"music_minutes"`
		ImportedUntil *string   `json:"imported_until"`
		TopShows      any       `json:"top_shows"`
		TopEpisodes   any       `json:"top_episodes"`
		AsOf          time.Time `json:"as_of"`
	}{c.out(p), minutes(sum.Ms), sum.Episodes, sum.Shows, minutes(sum.MusicMs), imported, shows, episodes,
		time.Now().In(c.loc)}, nil
}
