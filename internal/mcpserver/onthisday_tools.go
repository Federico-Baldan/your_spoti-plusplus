package mcpserver

import (
	"context"
	"errors"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
)

func (t *tools) registerOnThisDay(s *mcp.Server) {
	addTool(s, t, &mcp.Tool{Name: "on_this_day", Annotations: readLocal("On this day"),
		Description: "What the user played on the same day of the year in earlier years (user's timezone): per year the plays, duration, top 3 tracks and artists, artists heard for the first time that day, and the day's track ids. since = first play on record. date: MM-DD, default today."},
		t.onThisDay)
}

type onThisDayIn struct {
	Date string `json:"date,omitempty" jsonschema:"Day as MM-DD, default today"`
}

func (t *tools) onThisDay(ctx context.Context, c *caller, in onThisDayIn) (any, error) {
	res, err := t.d.Stats.OnThisDay(ctx, c.user, in.Date, time.Now())
	if errors.Is(err, stats.ErrBadDate) {
		return nil, userErrorf("%v", err)
	}
	return res, err
}
