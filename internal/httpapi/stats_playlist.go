package httpapi

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
)

// flexTime is a date sent as ISO string or as Unix milliseconds (the web UI
// sends interval.start/end as numbers).
type flexTime struct {
	time.Time
	set bool
}

func (f *flexTime) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		return nil
	}
	var n float64
	if err := json.Unmarshal(b, &n); err == nil {
		f.Time, f.set = time.UnixMilli(int64(n)), true
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	t, err := ParseTime(s)
	if err != nil {
		return err
	}
	f.Time, f.set = t, true
	return nil
}

type playlistInterval struct {
	Start flexTime `json:"start"`
	End   flexTime `json:"end"`
}

// createPlaylistBody holds the fields of all playlist types.
type createPlaylistBody struct {
	PlaylistID string            `json:"playlistId"`
	Name       string            `json:"name"`
	Type       string            `json:"type"`
	Interval   *playlistInterval `json:"interval"`
	Nb         *float64          `json:"nb"`
	UserIDs    []string          `json:"userIds"`
	Mode       string            `json:"mode"`
	SongIDs    []string          `json:"songIds"`
	ArtistID   string            `json:"artistId"`
}

const maxPlaylistTracks = 10000

func (b *createPlaylistBody) validate() error {
	needNb := func() error {
		if b.Nb == nil || *b.Nb != math.Trunc(*b.Nb) || *b.Nb < 1 || *b.Nb > maxPlaylistTracks {
			return BadRequest("nb: whole number between 1 and %d expected", maxPlaylistTracks)
		}
		return nil
	}
	needInterval := func() error {
		if b.Interval == nil || !b.Interval.Start.set {
			return BadRequest("interval.start is required")
		}
		if !b.Interval.End.set {
			b.Interval.End = flexTime{Time: time.Now(), set: true}
		}
		return nil
	}
	switch b.Type {
	case "top":
		if err := needInterval(); err != nil {
			return err
		}
		return needNb()
	case "affinity":
		if err := needInterval(); err != nil {
			return err
		}
		if b.UserIDs == nil {
			return BadRequest("userIds is required")
		}
		if b.Mode != stats.ModeAverage && b.Mode != stats.ModeMinima {
			return BadRequest("mode: average or minima expected")
		}
		return needNb()
	case "specific":
		if !slices.ContainsFunc(b.SongIDs, func(id string) bool { return strings.TrimSpace(id) != "" }) {
			return BadRequest("songIds is required")
		}
	case "top-artist":
		if b.ArtistID == "" {
			return BadRequest("artistId is required")
		}
		return needNb()
	default:
		return BadRequest("type: top, affinity, specific or top-artist expected")
	}
	return nil
}

// trackIDsOf reads the track ids of a stats answer ([{track: {id}}]).
func trackIDsOf(raw json.RawMessage) ([]string, error) {
	var items []struct {
		Track struct {
			ID string `json:"id"`
		} `json:"track"`
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.Track.ID)
	}
	return ids, nil
}

// statsTracks are the songs of a playlist that comes from the statistics
// (types top, affinity and top-artist).
func (a *API) statsTracks(ctx context.Context, u *db.User, body *createPlaylistBody) ([]string, error) {
	switch body.Type {
	case "top":
		raw, err := a.Stats.Best(ctx, stats.KindTrack, u, body.Interval.Start.Time, body.Interval.End.Time, int(*body.Nb), 0)
		if err != nil {
			return nil, err
		}
		return trackIDsOf(raw)
	case "affinity":
		if err := affinityAllowed(ctx, a.Pool); err != nil {
			return nil, err
		}
		if err := sharedWith(ctx, a.Pool, u.ID, body.UserIDs); err != nil {
			return nil, err
		}
		raw, err := a.Stats.Collaborative(ctx, stats.KindTrack, body.UserIDs, body.Interval.Start.Time, body.Interval.End.Time, body.Mode, int(*body.Nb))
		if err != nil {
			return nil, err
		}
		return trackIDsOf(raw)
	}
	ok, err := a.Stats.Exists(ctx, stats.KindArtist, body.ArtistID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, NotFound("artist not found")
	}
	return a.Stats.MostListenedSongsOfArtist(ctx, u, body.ArtistID, int(*body.Nb))
}

// createPlaylist is POST /api/spotify/playlist/create: creates a public
// playlist (name) or appends to an existing one (playlistId). 204.
func (a *API) createPlaylist(w http.ResponseWriter, r *http.Request) error {
	var body createPlaylistBody
	if err := DecodeJSON(r, &body); err != nil {
		return err
	}
	if err := body.validate(); err != nil {
		return err
	}
	if body.PlaylistID == "" && body.Name == "" {
		return BadRequest("playlistId or name is required")
	}
	ctx := r.Context()
	u := Me(r).User
	var ids []string
	if body.Type == "specific" {
		seen := map[string]bool{}
		for _, id := range body.SongIDs {
			if id != "" && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	} else {
		// Only the statistics query takes a slot and has a deadline, not the
		// calls to Spotify below: a large playlist must not end up half filled.
		err := a.Router.withReadSlot(w, r, Me(r), func(ctx context.Context) (err error) {
			ids, err = a.statsTracks(ctx, u, &body)
			return err
		})
		if err != nil {
			return err
		}
	}
	uris := make([]string, len(ids))
	for i, id := range ids {
		uris[i] = spotify.TrackURI(strings.TrimSpace(id))
	}
	playlistID := body.PlaylistID
	if playlistID == "" {
		p, err := a.Spotify.CreatePlaylist(ctx, u.ID, body.Name, "", true)
		if err != nil {
			return spotifyError(err)
		}
		playlistID = p.ID
	}
	if len(uris) > 0 {
		if _, err := a.Spotify.AddToPlaylist(ctx, u.ID, playlistID, uris, -1); err != nil {
			return spotifyError(err)
		}
	}
	return NoContent(w)
}
