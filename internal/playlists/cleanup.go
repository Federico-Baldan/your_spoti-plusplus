package playlists

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// ErrAlreadyUndone is returned when an action was undone before.
var ErrAlreadyUndone = errors.New("action already undone")

// Sources returns the liked songs and the playlists the user may change.
func (s *Service) Sources(ctx context.Context, u *db.User) ([]PlaylistRef, error) {
	if err := checkScopes(u, ReadScopes...); err != nil {
		return nil, err
	}
	_, total, err := s.sp.SavedTracks(ctx, u.ID, 0, 1, "")
	if err != nil {
		return nil, err
	}
	out := []PlaylistRef{likedRef(total)}
	lists, err := s.sp.MyPlaylists(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	var own []PlaylistRef
	for i := range lists {
		if writable(u, &lists[i]) {
			own = append(own, refFromSpotify(&lists[i]))
		}
	}
	sort.SliceStable(own, func(i, j int) bool { return lowerLess(own[i].Name, own[j].Name) })
	return append(out, own...), nil
}

func lowerLess(a, b string) bool {
	la, lb := []rune(a), []rune(b)
	for i := 0; i < len(la) && i < len(lb); i++ {
		x, y := toLower(la[i]), toLower(lb[i])
		if x != y {
			return x < y
		}
	}
	return len(la) < len(lb)
}

func toLower(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + 32
	}
	return r
}

// CleanupTrack is a track of a source with its listening statistics.
type CleanupTrack struct {
	Position        int        `json:"position"`
	AddedAt         *time.Time `json:"addedAt"`
	Track           TrackRef   `json:"track"`
	Plays           int        `json:"plays"`
	PlaysSinceAdded int        `json:"playsSinceAdded"`
	LastPlayedAt    *time.Time `json:"lastPlayedAt"`
	Skips           int        `json:"skips"`
	SkipEvents      int        `json:"skipEvents"`
	ContextSkips    int        `json:"contextSkips"`
	ContextEvents   int        `json:"contextEvents"`
	DuplicateOf     *int       `json:"duplicateOf"`
	// Plays (>= 30 s) with known source: started from this source, and from
	// anywhere else (other playlists, albums, search, ...).
	SourcePlays int `json:"sourcePlays"`
	OtherPlays  int `json:"otherPlays"`
	// Skip tracker playbacks outside this source.
	OtherEvents int `json:"otherEvents"`
	OtherSkips  int `json:"otherSkips"`
	// Spotify data export (streaming_history): entries and skips
	// (skipped = true or ended with the next button).
	HistoryEvents int `json:"historyEvents"`
	HistorySkips  int `json:"historySkips"`
	// LikedElsewhere: skipped here (at least 2 times, half of the
	// playbacks) but listened to elsewhere at least 2 times: better move it
	// to another playlist than delete it.
	LikedElsewhere bool `json:"likedElsewhere"`
	// Playable false: Spotify says the song is not playable in the country
	// of the user's account, not even as another version.
	Playable bool `json:"playable"`
}

// CleanupList is the answer of GET /api/cleanup/{id}/tracks.
type CleanupList struct {
	Source           PlaylistRef    `json:"source"`
	Tracks           []CleanupTrack `json:"tracks"`
	SkipTrackerSince *time.Time     `json:"skipTrackerSince"`
	// ContextSince: first play with a stored source (playlist/album/...).
	ContextSince *time.Time `json:"contextSince"`
	// Country of the user's Spotify account (ISO 3166-1 alpha-2, nil when
	// unknown): availability ("playable") depends on it.
	Country *string `json:"country"`
}

// Tracks loads the source live (and backs it up), then adds plays and skips.
func (s *Service) Tracks(ctx context.Context, u *db.User, sourceID string) (*CleanupList, error) {
	if err := checkScopes(u, ReadScopes...); err != nil {
		return nil, err
	}
	l, err := s.fetchSource(ctx, u, sourceID)
	if err != nil {
		return nil, err
	}
	s.ResolveQuick(ctx, u) // liked songs may be played as a generated playlist
	srcURIs, err := s.sourceURIs(ctx, u, sourceID)
	if err != nil {
		return nil, err
	}
	if _, err := s.save(ctx, u, l); err != nil {
		return nil, err
	}
	// Track.ID of an entry is the playable id (Spotify relinks tracks that
	// are not available in the user's country); plays use that id.
	n := len(l.items)
	ids := make([]string, n)
	added := make([]*time.Time, n)
	for i, it := range l.items {
		ids[i], added[i] = it.playID(), it.AddedAt
	}
	list := &CleanupList{Source: l.ref, Tracks: make([]CleanupTrack, n)}
	list.Source.TrackCount = n
	firstPos := map[string]int{}
	for i, it := range l.items {
		t := l.tracks[it.ID]
		_, _, name, _, _, dur := trackRow(t)
		id := it.playID()
		uri := spotify.TrackURI(id)
		artists := make([]ArtistRef, 0, len(t.Artists))
		for _, a := range t.Artists {
			artists = append(artists, ArtistRef{ID: a.ID, Name: a.Name})
		}
		ct := CleanupTrack{Position: i, AddedAt: it.AddedAt, Track: TrackRef{ID: id, URI: uri, Name: name, Artists: artists,
			Album: AlbumRef{ID: t.Album.ID, Name: t.Album.Name, Image: biggestImage(t.Album.Images)}, DurationMs: dur},
			Playable: !it.unplayable}
		if p, ok := firstPos[it.ID]; ok {
			ct.DuplicateOf = &p
		} else {
			firstPos[it.ID] = i
		}
		list.Tracks[i] = ct
	}
	if me, err := s.sp.Me(ctx, u.ID); err == nil && me.Country != "" {
		list.Country = &me.Country
	}
	if n == 0 {
		return list, nil
	}

	// Pairs (playable id, counted id): the playable id itself and, for a
	// relinked track, the id stored in the list (older plays may use it).
	var vSrc, vID []string
	seenPair := map[[2]string]bool{}
	for _, it := range l.items {
		for _, id := range []string{it.playID(), it.ID} {
			k := [2]string{it.playID(), id}
			if !seenPair[k] {
				seenPair[k] = true
				vSrc, vID = append(vSrc, k[0]), append(vID, k[1])
			}
		}
	}

	// plays per entry (plays since added depends on the entry)
	rows, err := s.pool.Query(ctx, `SELECT x.ord - 1, count(p.id),
			count(p.id) FILTER (WHERE x.added_at IS NULL OR p.played_at >= x.added_at), max(p.played_at)
		FROM unnest($2::text[], $3::timestamptz[]) WITH ORDINALITY AS x(id, added_at, ord)
		JOIN unnest($4::text[], $5::text[]) AS v(src, id) ON v.src = x.id
		LEFT JOIN plays p ON p.user_id = $1 AND p.track_id = v.id
		GROUP BY x.ord`, u.ID, ids, added, vSrc, vID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var pos, plays, since int
		var last *time.Time
		if err := rows.Scan(&pos, &plays, &since, &last); err != nil {
			rows.Close()
			return nil, err
		}
		list.Tracks[pos].Plays, list.Tracks[pos].PlaysSinceAdded, list.Tracks[pos].LastPlayedAt = plays, since, last
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// measured skips per track
	type sk struct{ skips, events, cSkips, cEvents int }
	skips := map[string]sk{}
	rows, err = s.pool.Query(ctx, `SELECT v.src, count(*) FILTER (WHERE e.skipped), count(*),
			count(*) FILTER (WHERE e.skipped AND e.context_uri = ANY($4)), count(*) FILTER (WHERE e.context_uri = ANY($4))
		FROM unnest($2::text[], $3::text[]) AS v(src, id)
		JOIN playback_events e ON e.user_id = $1 AND e.track_id = v.id GROUP BY v.src`,
		u.ID, vSrc, vID, srcURIs)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var v sk
		if err := rows.Scan(&id, &v.skips, &v.events, &v.cSkips, &v.cEvents); err != nil {
			rows.Close()
			return nil, err
		}
		skips[id] = v
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.pool.QueryRow(ctx, `SELECT min(started_at) FROM playback_events WHERE user_id = $1`, u.ID).
		Scan(&list.SkipTrackerSince); err != nil {
		return nil, err
	}
	if err := s.pool.QueryRow(ctx, `SELECT min(played_at) FROM plays WHERE user_id = $1 AND context_type IS NOT NULL`, u.ID).
		Scan(&list.ContextSince); err != nil {
		return nil, err
	}

	// plays by source, history skips
	type src struct{ here, other, hist, histSkips int }
	bySrc := map[string]src{}
	rows, err = s.pool.Query(ctx, `WITH v AS (SELECT * FROM unnest($2::text[], $3::text[]) AS v(src, id)),
		p AS (SELECT v.src, count(*) FILTER (WHERE p.context_uri = ANY($4)) AS here,
				count(*) FILTER (WHERE p.context_uri IS NULL OR NOT p.context_uri = ANY($4)) AS other
			FROM v JOIN plays p ON p.user_id = $1 AND p.track_id = v.id AND p.context_type IS NOT NULL
			GROUP BY v.src),
		h AS (SELECT v.src, count(*) AS n, count(*) FILTER (WHERE h.skipped IS TRUE OR h.reason_end = 'fwdbtn') AS sk
			FROM v JOIN streaming_history h ON h.user_id = $1 AND h.track_id = v.id GROUP BY v.src)
		SELECT ids.src, coalesce(p.here, 0), coalesce(p.other, 0), coalesce(h.n, 0), coalesce(h.sk, 0)
		FROM (SELECT DISTINCT src FROM v) ids LEFT JOIN p ON p.src = ids.src LEFT JOIN h ON h.src = ids.src`,
		u.ID, vSrc, vID, srcURIs)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var v src
		if err := rows.Scan(&id, &v.here, &v.other, &v.hist, &v.histSkips); err != nil {
			rows.Close()
			return nil, err
		}
		bySrc[id] = v
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range list.Tracks {
		t := &list.Tracks[i]
		v := skips[t.Track.ID]
		t.Skips, t.SkipEvents = v.skips, v.events
		t.ContextSkips, t.ContextEvents = v.cSkips, v.cEvents
		t.OtherEvents, t.OtherSkips = v.events-v.cEvents, v.skips-v.cSkips
		p := bySrc[t.Track.ID]
		t.SourcePlays, t.OtherPlays, t.HistoryEvents, t.HistorySkips = p.here, p.other, p.hist, p.histSkips
		t.LikedElsewhere = likedElsewhere(*t)
	}
	return list, nil
}

// likedElsewhere: skipped in this source but listened to elsewhere.
func likedElsewhere(t CleanupTrack) bool {
	if t.ContextSkips < 2 || t.ContextSkips*2 < t.ContextEvents {
		return false
	}
	return max(t.OtherEvents-t.OtherSkips, t.OtherPlays) >= 2
}

// Archive selects the archive playlist of a cleanup.
type Archive struct {
	PlaylistID string `json:"playlistId,omitempty"`
	CreateName string `json:"createName,omitempty"`
}

// ApplyResult is the answer of POST /api/cleanup/{id}/apply.
type ApplyResult struct {
	ActionID int64        `json:"actionId"`
	Archived int          `json:"archived"`
	Removed  int          `json:"removed"`
	Archive  *PlaylistRef `json:"archive"`
}

// ErrChanged: the selection does not fit the source as it is now, or does not
// say which copy of a song is meant. Nothing was changed.
var ErrChanged = errors.New("the source changed or the selection is ambiguous, reload and select again")

// Entry is one selected row of a source: the track id the list shows, the
// Position of the row (CleanupTrack.Position) and how many rows of the list
// had that id.
type Entry struct {
	ID       string `json:"id"`
	Position int    `json:"position"`
	Copies   int    `json:"copies"`
}

// Apply is ApplyEntries for a request that names track ids only. It refuses
// an id that stands for more than one entry of the source: Spotify would
// remove all of them, and nothing says that all of them are meant.
func (s *Service) Apply(ctx context.Context, u *db.User, sourceID string, trackIDs []string, archive *Archive) (*ApplyResult, error) {
	if len(trackIDs) == 0 {
		return nil, fmt.Errorf("%w: no tracks", errBadRequest)
	}
	return s.apply(ctx, u, sourceID, archive, func(src *live) ([]int, error) { return pickByID(src, trackIDs) })
}

// ApplyEntries moves the selected entries from the source to the archive
// (archive nil: only remove), and nothing else: Spotify removes by URI, so the
// copies of a song that were not selected are added again where they were
// (with a new "date added").
func (s *Service) ApplyEntries(ctx context.Context, u *db.User, sourceID string, sel []Entry, archive *Archive) (*ApplyResult, error) {
	if len(sel) == 0 {
		return nil, fmt.Errorf("%w: no tracks", errBadRequest)
	}
	return s.apply(ctx, u, sourceID, archive, func(src *live) ([]int, error) { return pickEntries(src, sel) })
}

// pickByID returns the indices of the items the ids stand for.
func pickByID(src *live, trackIDs []string) ([]int, error) {
	byID := map[string][]int{}
	for i, it := range src.items {
		byID[it.ID] = append(byID[it.ID], i)
		if p := it.playID(); p != it.ID {
			byID[p] = append(byID[p], i)
		}
	}
	var out []int
	for _, id := range trackIDs {
		m := byID[spotify.IDFromURI(id)]
		if len(m) > 1 {
			return nil, ErrChanged
		}
		out = append(out, m...)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// pickEntries returns the indices of the selected items. Entries that are no
// longer in the source are left out; when the source differs in a way that
// could change which copy goes, or how many, it returns ErrChanged.
func pickEntries(src *live, sel []Entry) ([]int, error) {
	byPlay, byStored := map[string][]int{}, map[string][]int{}
	for i, it := range src.items {
		byPlay[it.playID()] = append(byPlay[it.playID()], i)
		byStored[it.ID] = append(byStored[it.ID], i)
	}
	rows, copies := map[string][]int{}, map[string]int{}
	for _, e := range sel {
		id := spotify.IDFromURI(e.ID)
		rows[id] = append(rows[id], e.Position)
		copies[id] = max(copies[id], e.Copies)
	}
	var out []int
	for id, at := range rows {
		slices.Sort(at)
		at = slices.Compact(at)
		m := byPlay[id]
		if m == nil {
			m = byStored[id]
		}
		if len(m) == 0 {
			continue
		}
		if len(at) >= copies[id] && len(m) <= len(at) {
			out = append(out, m...) // every copy is selected
			continue
		}
		if len(m) != copies[id] {
			return nil, ErrChanged
		}
		for _, i := range at {
			if !slices.Contains(m, i) {
				return nil, ErrChanged
			}
		}
		out = append(out, at...)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// apply removes the picked items. They are added to the archive first, then
// removed from the source, so a failure never loses a track.
func (s *Service) apply(ctx context.Context, u *db.User, sourceID string, archive *Archive, pick func(*live) ([]int, error)) (*ApplyResult, error) {
	if err := checkScopes(u, append(ReadScopes, WriteScopes...)...); err != nil {
		return nil, err
	}
	if archive != nil && archive.PlaylistID == sourceID {
		return nil, fmt.Errorf("%w: archive and source are the same playlist", errBadRequest)
	}
	src, err := s.fetchSource(ctx, u, sourceID)
	if err != nil {
		return nil, err
	}
	if _, err := s.save(ctx, u, src); err != nil { // backup before changing
		return nil, err
	}
	picked, err := pick(src)
	if err != nil {
		return nil, err
	}
	if len(picked) == 0 {
		return nil, fmt.Errorf("%w: none of the tracks is in the source", errBadRequest)
	}
	var order []string // unique ids in source order
	selected, total := map[string]int{}, map[string]int{}
	isPicked := map[int]bool{} // by position in the playlist
	for _, i := range picked {
		it := src.items[i]
		if selected[it.ID] == 0 {
			order = append(order, it.ID)
		}
		selected[it.ID]++
		isPicked[it.pos] = true
	}
	for _, it := range src.items {
		total[it.ID]++
	}
	// partial: tracks of which a copy stays. They are handled one by one.
	var full, partial []string
	for _, id := range order {
		switch {
		case selected[id] == total[id]:
			full = append(full, id)
		case sourceID == LikedID:
			return nil, ErrChanged // liked songs hold a track once
		default:
			partial = append(partial, id)
		}
	}
	// The record: the selected entries and, until a partial track is done,
	// its other copies too, because they are removed for a moment.
	var items []actionItem
	for _, it := range src.items {
		if selected[it.ID] > 0 {
			items = append(items, actionItem{ID: it.ID, Position: it.pos, AddedAt: it.AddedAt})
		}
	}

	// From here on Spotify is changed.
	ctx, cancel := writeContext(ctx)
	defer cancel()
	res := &ApplyResult{}
	archivedIDs := map[string]bool{}
	if archive != nil {
		var arch *spotify.SimplePlaylist
		if archive.CreateName != "" {
			arch, err = s.sp.CreatePlaylist(ctx, u.ID, archive.CreateName,
				archiveDescription(ctx, sourceName(ctx, src.ref)), false)
			if err != nil {
				return nil, err
			}
		} else {
			arch, err = s.sp.GetPlaylist(ctx, u.ID, archive.PlaylistID)
			if spotify.IsStatus(err, 404) {
				return nil, ErrNotWritable
			}
			if err != nil {
				return nil, err
			}
			if !writable(u, arch) {
				return nil, ErrNotWritable
			}
		}
		have := map[string]bool{}
		if archive.CreateName == "" {
			cur, err := s.fetchPlaylist(ctx, u, arch)
			if err != nil {
				return nil, err
			}
			for _, it := range cur.items {
				have[it.ID] = true
			}
		}
		var toAdd []string
		for _, id := range order {
			if !have[id] {
				toAdd = append(toAdd, id)
				archivedIDs[id] = true
			}
		}
		if len(toAdd) > 0 {
			if _, err := s.sp.AddToPlaylist(ctx, u.ID, arch.ID, src.uris(toAdd), -1); err != nil {
				return nil, err
			}
		}
		ref := refFromSpotify(arch)
		if ref.Owner.ID == "" {
			ref.Owner = &Owner{ID: u.SpotifyID, Name: u.Username}
		}
		ref.TrackCount += len(toAdd)
		res.Archive, res.Archived = &ref, len(order)
	}
	for i := range items {
		items[i].Archived = archivedIDs[items[i].ID]
		items[i].Verify = true
	}

	// The record comes before the removal, so a failure can be undone.
	res.ActionID, err = s.createAction(ctx, u.ID, sourceID, src.ref.Name, res.Archive, items)
	if err != nil {
		return nil, err
	}
	defer s.releaseAction(ctx, res.ActionID)
	size := spotify.PlaylistChunk
	if sourceID == LikedID {
		size = spotify.LibraryChunk
	}
	// left: the playlist positions of src that are still there, in order.
	left := make([]int, len(src.raw))
	for i := range left {
		left[i] = i
	}
	for chunk := range slices.Chunk(full, size) {
		if sourceID == LikedID {
			err = s.sp.RemoveFromLibrary(ctx, u.ID, src.uris(chunk))
		} else {
			_, err = s.sp.RemoveFromPlaylist(ctx, u.ID, sourceID, src.uris(chunk))
		}
		if err != nil {
			s.recordRemoved(ctx, u, sourceID, res.ActionID, items)
			return nil, err
		}
		for i := range items {
			if slices.Contains(chunk, items[i].ID) {
				items[i].Verify = false
			}
		}
		if sourceID != LikedID {
			left = slices.DeleteFunc(left, func(p int) bool { return slices.Contains(chunk, src.raw[p]) })
		}
		if err := s.saveItems(ctx, res.ActionID, items); err != nil {
			return nil, err
		}
	}
	for _, id := range partial {
		left = slices.DeleteFunc(left, func(p int) bool { return isPicked[p] })
		var keep []int // where the other copies go in the list afterwards
		for i, p := range left {
			if src.raw[p] == id {
				keep = append(keep, i)
			}
		}
		changed, err := s.removeKeeping(ctx, u, sourceID, id, total[id], keep)
		if err != nil {
			if changed {
				s.log.Warn("cleanup interrupted", "id", res.ActionID, "track", id, "err", err)
			}
			s.recordRemoved(ctx, u, sourceID, res.ActionID, items)
			return nil, err
		}
		// Done: the record keeps the selected copies only.
		items = slices.DeleteFunc(items, func(it actionItem) bool { return it.ID == id && !isPicked[it.Position] })
		for i := range items {
			if items[i].ID == id {
				items[i].Verify, items[i].Kept = false, total[id]-selected[id]
			}
		}
		if err := s.saveItems(ctx, res.ActionID, items); err != nil {
			return nil, err
		}
	}
	res.Removed = len(picked)
	if _, err := s.pool.Exec(ctx, `UPDATE cleanup_actions SET incomplete = false WHERE id = $1`, res.ActionID); err != nil {
		return nil, err
	}
	var archID *string
	if res.Archive != nil {
		archID = &res.Archive.ID
	}
	s.refreshLater(u, &sourceID, archID)
	return res, nil
}

// removeKeeping removes every copy of the track (Spotify removes by URI) and
// adds the copies to keep back at the positions keep (ascending, counted in the
// list as it is afterwards). total is the number of copies before. changed
// false means the list is as it was.
func (s *Service) removeKeeping(ctx context.Context, u *db.User, sourceID, id string, total int, keep []int) (changed bool, err error) {
	uri := []string{spotify.TrackURI(id)}
	if _, err := s.sp.RemoveFromPlaylist(ctx, u.ID, sourceID, uri); err != nil {
		there, rerr := s.occurrences(ctx, u, sourceID, []string{id})
		switch {
		case rerr != nil:
			return true, err // unknown: keep the record
		case there[id] >= total:
			return false, err
		case there[id] > 0:
			return true, err
		}
		// Spotify removed them although it answered with an error: go on.
	}
	for n, pos := range keep {
		if _, err := s.sp.AddToPlaylist(ctx, u.ID, sourceID, uri, pos); err != nil {
			// Add again once, but only when the copy is really missing: Spotify
			// may have applied the add although it answered with an error.
			there, rerr := s.occurrences(ctx, u, sourceID, []string{id})
			if rerr != nil {
				return true, err
			}
			if there[id] <= n {
				if _, err := s.sp.AddToPlaylist(ctx, u.ID, sourceID, uri, pos); err != nil {
					return true, err
				}
			}
		}
	}
	return true, nil
}

// refreshLater backs up the changed playlists in the background.
func (s *Service) refreshLater(u *db.User, ids ...*string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		for _, id := range ids {
			if id != nil {
				s.backupOne(ctx, u, *id)
			}
		}
	}()
}

// wantIDs maps the requested ids (playable or stored ids, or URIs) to the
// ids stored in the source, which all writes must use.
func wantIDs(src *live, trackIDs []string) map[string]bool {
	req := map[string]bool{}
	for _, id := range trackIDs {
		req[spotify.IDFromURI(id)] = true
	}
	want := map[string]bool{}
	for _, it := range src.items {
		if req[it.ID] || req[it.playID()] {
			want[it.ID] = true
		}
	}
	return want
}

var errBadRequest = errors.New("bad request")

// IsBadRequest reports errors caused by invalid input.
func IsBadRequest(err error) bool { return errors.Is(err, errBadRequest) }

// Dedupe keeps each of the given tracks only once in a playlist, at the
// position of its first occurrence. Returns the number of fixed tracks.
func (s *Service) Dedupe(ctx context.Context, u *db.User, sourceID string, trackIDs []string) (int, error) {
	if sourceID == LikedID {
		return 0, fmt.Errorf("%w: liked songs have no duplicates", errBadRequest)
	}
	if err := checkScopes(u, append(ReadScopes, WriteScopes...)...); err != nil {
		return 0, err
	}
	src, err := s.fetchSource(ctx, u, sourceID)
	if err != nil {
		return 0, err
	}
	if _, err := s.save(ctx, u, src); err != nil {
		return 0, err
	}
	want := wantIDs(src, trackIDs)
	// raw mirrors the playlist while it changes: positions count every entry.
	raw := slices.Clone(src.raw)
	first, count := map[string]int{}, map[string]int{}
	for i, id := range raw {
		if _, ok := first[id]; !ok {
			first[id] = i
		}
		count[id]++
	}
	var dups []string
	for id := range want {
		if count[id] > 1 {
			dups = append(dups, id)
		}
	}
	// Descending first position: removing and re-inserting one track only
	// moves entries behind its first position, which are already done.
	sort.Slice(dups, func(i, j int) bool { return first[dups[i]] > first[dups[j]] })
	ctx, cancel := writeContext(ctx)
	defer cancel()
	for _, id := range dups {
		if err := s.dedupeOne(ctx, u, src, raw, id); err != nil {
			return 0, err
		}
		pos := slices.Index(raw, id)
		raw = slices.DeleteFunc(raw, func(x string) bool { return x == id })
		raw = slices.Insert(raw, pos, id)
	}
	if len(dups) > 0 {
		s.refreshLater(u, &sourceID)
	}
	return len(dups), nil
}

// dedupeOne keeps the first copy of the track (see removeKeeping). The copies
// are recorded first; the record stays only when something went wrong, so Undo
// can put them back.
func (s *Service) dedupeOne(ctx context.Context, u *db.User, src *live, raw []string, id string) error {
	sourceID := src.ref.ID
	var items []actionItem
	for i, x := range raw {
		if x == id {
			items = append(items, actionItem{ID: id, Position: i, Verify: true})
		}
	}
	n := 0
	for _, it := range src.items {
		if it.ID == id && n < len(items) {
			items[n].AddedAt = it.AddedAt
			n++
		}
	}
	actionID, err := s.createAction(ctx, u.ID, sourceID, src.ref.Name, nil, items)
	if err != nil {
		return err
	}
	defer s.releaseAction(ctx, actionID)
	changed, err := s.removeKeeping(ctx, u, sourceID, id, len(items), []int{items[0].Position})
	if err != nil {
		if !changed {
			return errors.Join(err, s.deleteAction(ctx, actionID))
		}
		return err
	}
	return s.deleteAction(ctx, actionID)
}

// Action is an entry of GET /api/cleanup/actions.
type Action struct {
	ID        int64        `json:"id"`
	CreatedAt time.Time    `json:"createdAt"`
	Source    PlaylistRef  `json:"source"`
	Archive   *PlaylistRef `json:"archive"`
	Tracks    []TrackRef   `json:"tracks"`
	UndoneAt  *time.Time   `json:"undoneAt"`
	// Incomplete: the operation stopped part way; Undo restores what is missing.
	Incomplete bool `json:"incomplete"`
	items      []actionItem
}

func actionRef(id, name string) PlaylistRef {
	if id == LikedID {
		return likedRef(0)
	}
	return PlaylistRef{ID: id, Name: name, URL: playlistURL(id)}
}

func scanAction(row pgx.Row) (Action, error) {
	var a Action
	var srcID, srcName string
	var archID, archName *string
	var items []byte
	if err := row.Scan(&a.ID, &a.CreatedAt, &srcID, &srcName, &archID, &archName, &items, &a.UndoneAt, &a.Incomplete); err != nil {
		return a, err
	}
	a.Source = actionRef(srcID, srcName)
	if archID != nil {
		r := actionRef(*archID, deref(archName))
		a.Archive = &r
	}
	return a, json.Unmarshal(items, &a.items)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

const actionCols = `id, created_at, source_id, source_name, archive_id, archive_name, items, undone_at,
	incomplete AND (locked_at IS NULL OR locked_at < now() - interval '` + staleLock + `')`

// Actions returns the last 50 cleanup actions of the user.
func (s *Service) Actions(ctx context.Context, u *db.User) ([]Action, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+actionCols+` FROM cleanup_actions WHERE user_id = $1
		ORDER BY created_at DESC, id DESC LIMIT 50`, u.ID)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Action, error) { return scanAction(r) })
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, a := range list {
		for _, it := range a.items {
			ids = append(ids, it.ID)
		}
	}
	refs, err := s.trackRefs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range list {
		seen := map[string]bool{}
		list[i].Tracks = []TrackRef{}
		for _, it := range list[i].items {
			if !seen[it.ID] {
				seen[it.ID] = true
				list[i].Tracks = append(list[i].Tracks, refOf(refs, it.ID))
			}
		}
	}
	if list == nil {
		list = []Action{}
	}
	return list, nil
}

// Undo puts the tracks of an action back at their old positions and
// removes the ones this action added from the archive. Every restored entry is
// recorded, so a repeat after a failure does not add anything twice.
func (s *Service) Undo(ctx context.Context, u *db.User, actionID int64) (int, error) {
	if err := checkScopes(u, append(ReadScopes, WriteScopes...)...); err != nil {
		return 0, err
	}
	a, err := s.claimAction(ctx, u.ID, actionID)
	if err != nil {
		return 0, err
	}
	defer s.releaseAction(ctx, a.ID)
	ctx, cancel := writeContext(ctx)
	defer cancel()
	items := a.items
	sort.SliceStable(items, func(i, j int) bool { return items[i].Position < items[j].Position })

	var present int // entries that turned out to be in the source still
	if a.Source.ID == LikedID {
		present, err = s.restoreLiked(ctx, u, a.ID, items)
	} else {
		present, err = s.restorePlaylist(ctx, u, a.ID, a.Source.ID, items)
	}
	if err != nil {
		return 0, err
	}
	if a.Archive != nil {
		var ids []string
		seen := map[string]bool{}
		for _, it := range items {
			if it.Archived && !seen[it.ID] {
				seen[it.ID] = true
				ids = append(ids, it.ID)
			}
		}
		if len(ids) > 0 {
			_, err := s.sp.RemoveFromPlaylist(ctx, u.ID, a.Archive.ID, (&live{}).uris(ids))
			if err != nil && !spotify.IsStatus(err, 404) && !spotify.IsStatus(err, 403) {
				return 0, err
			}
		}
	}
	if _, err := s.pool.Exec(ctx, `UPDATE cleanup_actions SET undone_at = now(), incomplete = false WHERE id = $1`, a.ID); err != nil {
		return 0, err
	}
	var archID *string
	if a.Archive != nil {
		archID = &a.Archive.ID
	}
	s.refreshLater(u, &a.Source.ID, archID)
	return len(items) - present, nil
}

// claimAction locks an action that is not undone yet for one Undo.
func (s *Service) claimAction(ctx context.Context, userID string, id int64) (Action, error) {
	a, err := scanAction(s.pool.QueryRow(ctx, `UPDATE cleanup_actions SET locked_at = now()
		WHERE id = $1 AND user_id = $2 AND undone_at IS NULL
			AND (locked_at IS NULL OR locked_at < now() - interval '`+staleLock+`')
		RETURNING `+actionCols, id, userID))
	if !errors.Is(err, pgx.ErrNoRows) {
		return a, err
	}
	var undone bool
	err = s.pool.QueryRow(ctx, `SELECT undone_at IS NOT NULL FROM cleanup_actions WHERE id = $1 AND user_id = $2`, id, userID).Scan(&undone)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return a, ErrNotFound
	case err != nil:
		return a, err
	case undone:
		return a, ErrAlreadyUndone
	}
	return a, ErrBusy
}

// restoreLiked saves the removed songs again, oldest first, so the newest
// liked song ends up on top. Saving a song twice changes nothing.
func (s *Service) restoreLiked(ctx context.Context, u *db.User, actionID int64, items []actionItem) (int, error) {
	var pending []string
	for _, it := range items {
		if it.Verify {
			pending = append(pending, it.ID)
		}
	}
	there, err := s.occurrences(ctx, u, LikedID, pending)
	if err != nil {
		return 0, err
	}
	var ids []string
	present := 0
	seen := map[string]bool{}
	for i := len(items) - 1; i >= 0; i-- {
		it := items[i]
		if it.Verify && there[it.ID] > 0 {
			present++
			continue
		}
		if !it.Restored && !seen[it.ID] {
			seen[it.ID] = true
			ids = append(ids, it.ID)
		}
	}
	for chunk := range slices.Chunk(ids, spotify.LibraryChunk) {
		if err := s.sp.SaveToLibrary(ctx, u.ID, (&live{}).uris(chunk)); err != nil {
			return 0, err
		}
		for i := range items {
			if slices.Contains(chunk, items[i].ID) {
				items[i].Restored = true
			}
		}
		if err := s.saveItems(ctx, actionID, items); err != nil {
			return 0, err
		}
	}
	return present, nil
}

// restorePlaylist inserts the entries one by one in ascending order: each
// insert restores the old index.
func (s *Service) restorePlaylist(ctx context.Context, u *db.User, actionID int64, sourceID string, items []actionItem) (int, error) {
	meta, err := s.sp.GetPlaylist(ctx, u.ID, sourceID)
	if spotify.IsStatus(err, 404) {
		return 0, ErrNotWritable
	}
	if err != nil {
		return 0, err
	}
	if !writable(u, meta) {
		return 0, ErrNotWritable
	}
	length := meta.TotalItems()
	present := 0
	if slices.ContainsFunc(items, func(it actionItem) bool { return !it.Restored && (it.Verify || it.Tried) }) {
		// Something is uncertain: compare with the playlist as it is now.
		l, err := s.fetchPlaylist(ctx, u, meta)
		if err != nil {
			return 0, err
		}
		length = len(l.raw)
		there := map[string]int{}
		for _, id := range l.raw {
			there[id]++
		}
		// Copies that were never removed, or are back already, prove nothing
		// about the others.
		counted := map[string]bool{}
		for _, it := range items {
			if !counted[it.ID] {
				counted[it.ID] = true
				there[it.ID] -= it.Kept
			}
			if it.Restored {
				there[it.ID]--
			}
		}
		for i := range items {
			it := &items[i]
			switch {
			case it.Restored:
			case it.Verify && there[it.ID] > 0:
				there[it.ID]--
				it.Verify, it.Restored = false, true
				present++
			case it.Verify:
				it.Verify = false
			case it.Tried && there[it.ID] > 0:
				there[it.ID]--
				it.Restored = true
			}
		}
		if err := s.saveItems(ctx, actionID, items); err != nil {
			return 0, err
		}
	}
	for i := range items {
		it := &items[i]
		if it.Restored {
			continue
		}
		it.Tried = true
		if err := s.saveItems(ctx, actionID, items); err != nil {
			return 0, err
		}
		if _, err := s.sp.AddToPlaylist(ctx, u.ID, sourceID, []string{spotify.TrackURI(it.ID)}, min(it.Position, length)); err != nil {
			if rejected(err) {
				it.Tried = false
				err = errors.Join(err, s.saveItems(ctx, actionID, items))
			}
			return 0, err
		}
		it.Restored = true
		if err := s.saveItems(ctx, actionID, items); err != nil {
			return 0, err
		}
		length++
	}
	return present, nil
}
