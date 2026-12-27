// Package importer imports Spotify data exports:
//   - "privacy" (Account data): StreamingHistory*.json, matched by search
//   - "full-privacy" (Extended streaming history): Streaming_History_Audio*.json, with track URIs
//
// Every entry is stored with all fields in streaming_history (also < 30 s,
// podcasts, audiobooks). Into plays go only tracks of at least 30 s,
// played_at = end of the play, duration_ms = full track length.
package importer

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/metrics"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/tracker"
)

// Import types.
const (
	TypePrivacy     = "privacy"
	TypeFullPrivacy = "full-privacy"
)

// Errors returned to the API.
var (
	ErrAlreadyImporting = errors.New("ALREADY_IMPORTING")
	ErrInitFailed       = errors.New("IMPORT_INIT_FAILED")
	ErrNotFound         = errors.New("import not found")
	ErrNotRetryable     = errors.New("import is not in state failure")
)

// Service runs imports.
type Service struct {
	cfg     *config.Config
	pool    *pgxpool.Pool
	spotify *spotify.Client
	log     *slog.Logger

	mu      sync.Mutex
	running map[string]bool      // user id → import running
	waiting map[string]time.Time // import id → end of the pause it waits out
}

// New creates the import service.
func New(cfg *config.Config, pool *pgxpool.Pool, sp *spotify.Client, log *slog.Logger) *Service {
	return &Service{cfg: cfg, pool: pool, spotify: sp, log: log, running: map[string]bool{}, waiting: map[string]time.Time{}}
}

// FixRunningAtStart marks imports that were running at shutdown as failed.
func (s *Service) FixRunningAtStart(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `UPDATE import_states SET status = 'failure', updated_at = now() WHERE status = 'progress'`)
	return err
}

// State is an import state as the API sends it.
type State struct {
	ID        string    `json:"_id"`
	User      string    `json:"user"`
	Type      string    `json:"type"`
	Status    string    `json:"status"`
	Total     int       `json:"total"`
	Current   int       `json:"current"`
	Error     *string   `json:"error,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	// WaitingUntil: nothing is looked up before this, because of Spotify's
	// request limit or the app's budget.
	WaitingUntil *time.Time `json:"waitingUntil,omitempty"`
	files        []string
}

// List returns the import states of the user, newest first.
func (s *Service) List(ctx context.Context, userID string) ([]State, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, user_id, type, status, total, current, error, created_at, updated_at, files
		FROM import_states WHERE user_id = $1 ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []State{}
	for rows.Next() {
		var st State
		var files []byte
		if err := rows.Scan(&st.ID, &st.User, &st.Type, &st.Status, &st.Total, &st.Current, &st.Error,
			&st.CreatedAt, &st.UpdatedAt, &files); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(files, &st.files)
		st.WaitingUntil = s.waitingUntil(st.ID)
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Service) get(ctx context.Context, id string) (*State, error) {
	var st State
	var files []byte
	err := s.pool.QueryRow(ctx, `SELECT id, user_id, type, status, total, current, error, created_at, updated_at, files
		FROM import_states WHERE id = $1`, id).Scan(&st.ID, &st.User, &st.Type, &st.Status, &st.Total, &st.Current,
		&st.Error, &st.CreatedAt, &st.UpdatedAt, &files)
	if err != nil {
		return nil, ErrNotFound
	}
	_ = json.Unmarshal(files, &st.files)
	return &st, nil
}

func (s *Service) setWaiting(stateID string, until time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if until.IsZero() {
		delete(s.waiting, stateID)
		return
	}
	s.waiting[stateID] = until
}

func (s *Service) waitingUntil(stateID string) *time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if until, ok := s.waiting[stateID]; ok {
		return &until
	}
	return nil
}

// Dir returns the directory for the files of a new import.
func (s *Service) Dir(stateID string) string {
	return filepath.Join(s.cfg.ImportDir, stateID)
}

// CanImport reports whether the user can start an import now.
func (s *Service) CanImport(userID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.running[userID]
}

func (s *Service) lock(userID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running[userID] {
		return false
	}
	s.running[userID] = true
	return true
}

func (s *Service) unlock(userID string) {
	s.mu.Lock()
	delete(s.running, userID)
	s.mu.Unlock()
}

// Reserve takes the account's one import slot, before an upload is read: a
// second upload is refused before it reaches the disk. StartReserved or
// Release free it.
func (s *Service) Reserve(userID string) bool { return s.lock(userID) }

// Release frees a slot of Reserve that did not lead to StartReserved.
func (s *Service) Release(userID string) { s.unlock(userID) }

// Start checks the uploaded files (already stored in Dir(stateID)) and starts
// the import in the background. Returns ErrInitFailed when the files are not
// a valid export of the given type.
func (s *Service) Start(ctx context.Context, user *db.User, typ, stateID string, files []string) error {
	if !s.lock(user.ID) {
		removeFiles(files)
		return ErrAlreadyImporting
	}
	return s.StartReserved(ctx, user, typ, stateID, files)
}

// StartReserved is Start with the slot of Reserve, which it frees when the
// import ends.
func (s *Service) StartReserved(ctx context.Context, user *db.User, typ, stateID string, files []string) error {
	started := false
	defer func() {
		if !started {
			s.unlock(user.ID)
		}
	}()
	if user.RefreshToken == "" && user.AccessToken == "" {
		removeFiles(files)
		return ErrInitFailed
	}
	total, err := scanFiles(typ, files, skipEntry)
	if err != nil {
		s.log.Warn("import: invalid files", "user", user.Username, "type", typ, "err", err)
		removeFiles(files)
		metrics.Imports.WithLabelValues(typ, "failure").Inc()
		return ErrInitFailed
	}
	fj, _ := json.Marshal(files)
	if _, err := s.pool.Exec(ctx, `INSERT INTO import_states (id, user_id, type, status, total, current, files)
		VALUES ($1, $2, $3, 'progress', $4, 0, $5)`, stateID, user.ID, typ, total, fj); err != nil {
		removeFiles(files)
		return err
	}
	started = true
	// Only now: a refused upload takes nothing from the earlier imports.
	if err := s.trimFailed(ctx, user.ID); err != nil {
		s.log.Warn("remove files of failed imports", "user", user.Username, "err", err)
	}
	go s.run(user.ID, stateID, typ, 0, files)
	return nil
}

// trimFailed removes the files of the account's older failed imports once the
// newer ones hold keptFailedBytes. Without it, failing uploads could be
// repeated until the disk is full.
func (s *Service) trimFailed(ctx context.Context, userID string) error {
	list, err := s.List(ctx, userID) // newest first
	if err != nil {
		return err
	}
	var kept int64
	for _, st := range list {
		if st.Status != "failure" {
			continue
		}
		for _, f := range st.files {
			if info, err := os.Stat(f); err == nil {
				kept += info.Size()
			}
		}
		if kept <= keptFailedBytes {
			continue
		}
		tag, err := s.pool.Exec(ctx, `UPDATE import_states SET status = 'failure-removed', files = '[]', updated_at = now()
			WHERE id = $1 AND status = 'failure'`, st.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			removeFiles(st.files)
		}
	}
	return nil
}

// Retry restarts a failed import from where it stopped.
func (s *Service) Retry(ctx context.Context, user *db.User, stateID string) error {
	st, err := s.get(ctx, stateID)
	if err != nil || st.User != user.ID {
		return ErrNotFound
	}
	if st.Status != "failure" {
		return ErrNotRetryable
	}
	if !s.lock(user.ID) {
		return ErrAlreadyImporting
	}
	if _, err := scanFiles(st.Type, st.files, skipEntry); err != nil {
		s.unlock(user.ID)
		_ = s.Clean(ctx, user, stateID)
		return ErrInitFailed
	}
	if _, err := s.pool.Exec(ctx, `UPDATE import_states SET status = 'progress', error = NULL, updated_at = now() WHERE id = $1`, stateID); err != nil {
		s.unlock(user.ID)
		return err
	}
	go s.run(user.ID, stateID, st.Type, st.Current, st.files)
	return nil
}

// Clean deletes the files of a failed import (status failure-removed).
func (s *Service) Clean(ctx context.Context, user *db.User, stateID string) error {
	st, err := s.get(ctx, stateID)
	if err != nil || st.User != user.ID {
		return ErrNotFound
	}
	if st.Status != "failure" {
		return nil
	}
	removeFiles(st.files)
	_, err = s.pool.Exec(ctx, `UPDATE import_states SET status = 'failure-removed', files = '[]', updated_at = now() WHERE id = $1`, stateID)
	return err
}

// failedKept is how long the files of a failed import stay for a retry;
// orphanKept how long an import directory without a state may stay (an upload
// is stored before its state).
const (
	failedKept = 7 * 24 * time.Hour
	orphanKept = 24 * time.Hour
)

// keptFailedBytes limits the files that the failed imports of one account keep
// for a retry (a variable for the tests): the size of one full upload.
var keptFailedBytes int64 = 500 << 20

var (
	stateDir  = regexp.MustCompile(`^[0-9a-f]{24}$`)
	stateFile = regexp.MustCompile(`^[0-9]{3}\.json$`)
)

// Cleanup removes old import files now and every few hours until ctx ends.
func (s *Service) Cleanup(ctx context.Context) {
	for {
		if err := s.Expire(ctx); err != nil && ctx.Err() == nil {
			s.log.Warn("remove old import files", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(6 * time.Hour):
		}
	}
}

// Expire removes the files of imports that failed long ago and import
// directories that belong to no import (accounts deleted before). The export
// files contain addresses and the places the account played from.
func (s *Service) Expire(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `WITH old AS (SELECT id, files FROM import_states
			WHERE status = 'failure' AND updated_at < $1 FOR UPDATE)
		UPDATE import_states s SET status = 'failure-removed', files = '[]', updated_at = now() FROM old
		WHERE s.id = old.id RETURNING old.files`, time.Now().Add(-failedKept))
	if err != nil {
		return err
	}
	expired, err := pgx.CollectRows(rows, pgx.RowTo[[]byte])
	if err != nil {
		return err
	}
	for _, raw := range expired {
		var files []string
		if json.Unmarshal(raw, &files) == nil {
			removeFiles(files)
		}
	}

	entries, err := os.ReadDir(s.cfg.ImportDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !e.IsDir() || !stateDir.MatchString(e.Name()) || time.Since(info.ModTime()) < orphanKept {
			continue
		}
		var used bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM import_states WHERE id = $1 AND files <> '[]')`,
			e.Name()).Scan(&used); err != nil {
			return err
		}
		if used {
			continue
		}
		// only a directory with nothing but uploaded files in it
		dir := s.Dir(e.Name())
		inside, err := os.ReadDir(dir)
		if err != nil || slices.ContainsFunc(inside, func(f os.DirEntry) bool { return f.IsDir() || !stateFile.MatchString(f.Name()) }) {
			continue
		}
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
	}
	return nil
}

// RemoveFiles deletes uploaded files and their directories once empty.
func RemoveFiles(files []string) { removeFiles(files) }

func removeFiles(files []string) {
	dirs := map[string]bool{}
	for _, f := range files {
		_ = os.Remove(f)
		dirs[filepath.Dir(f)] = true
	}
	for d := range dirs {
		_ = os.Remove(d) // only if empty
	}
}

// item is one parsed entry of an export.
type item struct {
	EndTime  time.Time
	MsPlayed int
	TrackURI string // full-privacy
	Track    string
	Artist   string
	Full     *fullPrivacyEntry // full-privacy: all fields
	Raw      json.RawMessage   // the entry exactly as in the file
}

type privacyEntry struct {
	EndTime    *string  `json:"endTime"`
	ArtistName *string  `json:"artistName"`
	TrackName  *string  `json:"trackName"`
	MsPlayed   *float64 `json:"msPlayed"`
}

// fullPrivacyEntry has all documented fields of the extended streaming
// history; unknown fields stay in the raw JSON.
type fullPrivacyEntry struct {
	TS               *string  `json:"ts"`
	MsPlayed         *float64 `json:"ms_played"`
	URI              *string  `json:"spotify_track_uri"`
	Track            *string  `json:"master_metadata_track_name"`
	Artist           *string  `json:"master_metadata_album_artist_name"`
	Album            *string  `json:"master_metadata_album_album_name"`
	EpisodeName      *string  `json:"episode_name"`
	ShowName         *string  `json:"episode_show_name"`
	EpisodeURI       *string  `json:"spotify_episode_uri"`
	AudiobookTitle   *string  `json:"audiobook_title"`
	AudiobookURI     *string  `json:"audiobook_uri"`
	AudiobookChapter *string  `json:"audiobook_chapter_title"`
	ChapterURI       *string  `json:"audiobook_chapter_uri"`
	Platform         *string  `json:"platform"`
	ConnCountry      *string  `json:"conn_country"`
	IPAddr           *string  `json:"ip_addr"`
	ReasonStart      *string  `json:"reason_start"`
	ReasonEnd        *string  `json:"reason_end"`
	Shuffle          *bool    `json:"shuffle"`
	Skipped          *bool    `json:"skipped"`
	Offline          *bool    `json:"offline"`
	OfflineTimestamp *float64 `json:"offline_timestamp"`
	Incognito        *bool    `json:"incognito_mode"`
}

// scanFiles reads the files entry by entry (never a whole file at once),
// validates each entry and hands it to fn with its index over all files. It
// returns the number of entries.
func scanFiles(typ string, files []string, fn func(i int, it item) error) (int, error) {
	if len(files) == 0 {
		return 0, errors.New("no files")
	}
	if typ != TypePrivacy && typ != TypeFullPrivacy {
		return 0, fmt.Errorf("unknown import type %q", typ)
	}
	n := 0
	for _, f := range files {
		err := eachEntry(f, func(i int, raw json.RawMessage) error {
			it, err := parseEntry(typ, raw)
			if err != nil {
				return fmt.Errorf("%s: entry %d: %w", filepath.Base(f), i, err)
			}
			n++
			return fn(n-1, it)
		})
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

func skipEntry(int, item) error { return nil }

// eachEntry decodes a file that is one JSON array (or null), entry by entry.
func eachEntry(f string, fn func(i int, raw json.RawMessage) error) error {
	file, err := os.Open(f)
	if err != nil {
		return err
	}
	defer file.Close()
	invalid := func(err error) error { return fmt.Errorf("%s: %w", filepath.Base(f), err) }
	dec := json.NewDecoder(bufio.NewReader(file))
	switch start, err := dec.Token(); {
	case err != nil:
		return invalid(err)
	case start == nil:
	case start == json.Delim('['):
		for i := 0; dec.More(); i++ {
			var raw json.RawMessage
			if err := dec.Decode(&raw); err != nil {
				return invalid(err)
			}
			if err := fn(i, raw); err != nil {
				return err
			}
		}
		if end, err := dec.Token(); err != nil || end != json.Delim(']') {
			return invalid(errors.New("the list is not closed"))
		}
	default:
		return invalid(errors.New("not a list"))
	}
	if _, err := dec.Token(); err != io.EOF {
		return invalid(errors.New("data after the list"))
	}
	return nil
}

// maxEntrySize limits one entry of an export. Real ones are about 1 KB; the
// limit keeps what an import holds in memory small whatever the files contain.
const maxEntrySize = 64 << 10

// millis is the duration of an entry: it is stored in 32 bits, where a larger
// one would wrap around.
func millis(v float64) (int, error) {
	if v > math.MaxInt32 || v < math.MinInt32 {
		return 0, fmt.Errorf("duration of %g ms", v)
	}
	return int(v), nil
}

// parseEntry validates one entry of an export of type typ.
func parseEntry(typ string, raw json.RawMessage) (item, error) {
	if len(raw) > maxEntrySize {
		return item{}, fmt.Errorf("larger than %d KB", maxEntrySize>>10)
	}
	if typ == TypePrivacy {
		var e privacyEntry
		if err := json.Unmarshal(raw, &e); err != nil {
			return item{}, err
		}
		if e.EndTime == nil || e.ArtistName == nil || e.TrackName == nil || e.MsPlayed == nil {
			return item{}, errors.New("endTime, artistName, trackName and msPlayed are required")
		}
		t, err := time.Parse("2006-01-02 15:04", *e.EndTime) // UTC, as new Date(endTime + "Z")
		if err != nil {
			return item{}, fmt.Errorf("endTime %q", *e.EndTime)
		}
		ms, err := millis(*e.MsPlayed)
		if err != nil {
			return item{}, err
		}
		return item{EndTime: t, MsPlayed: ms, Track: *e.TrackName, Artist: *e.ArtistName, Raw: raw}, nil
	}
	e := &fullPrivacyEntry{}
	if err := json.Unmarshal(raw, e); err != nil {
		return item{}, err
	}
	if e.TS == nil || e.MsPlayed == nil {
		return item{}, errors.New("ts and ms_played are required")
	}
	t, err := time.Parse(time.RFC3339, *e.TS)
	if err != nil {
		return item{}, fmt.Errorf("ts %q", *e.TS)
	}
	ms, err := millis(*e.MsPlayed)
	if err != nil {
		return item{}, err
	}
	it := item{EndTime: t, MsPlayed: ms, Full: e, Raw: raw}
	if e.URI != nil {
		it.TrackURI = *e.URI
	}
	if e.Track != nil {
		it.Track = *e.Track
	}
	if e.Artist != nil {
		it.Artist = *e.Artist
	}
	return it, nil
}

type pending struct {
	track    spotify.Track
	playedAt time.Time
	item     item
}

// run processes the entries from index start on (background goroutine). It
// reads the files once to store the history and once to add the plays.
func (s *Service) run(userID, stateID, typ string, start int, files []string) {
	defer s.unlock(userID)
	// an import takes at most half of the day's requests and waits for the rest
	ctx := spotify.Bulk(context.Background())
	total := 0
	err := s.storeHistory(ctx, userID, stateID, typ, files)
	if err == nil {
		total, err = s.process(ctx, userID, stateID, typ, files, start)
	}
	if err != nil {
		s.log.Error("import failed (files kept for retry)", "user", userID, "type", typ, "err", err)
		tag, dberr := s.pool.Exec(ctx, `UPDATE import_states SET status = 'failure', error = $2, updated_at = now() WHERE id = $1`,
			stateID, err.Error())
		if dberr == nil && tag.RowsAffected() == 0 { // the account was deleted
			removeFiles(files)
		}
		if err := s.trimFailed(ctx, userID); err != nil {
			s.log.Warn("old import files not removed", "user", userID, "err", err)
		}
		metrics.Imports.WithLabelValues(typ, "failure").Inc()
		return
	}
	removeFiles(files)
	_, _ = s.pool.Exec(ctx, `UPDATE import_states SET status = 'success', current = total, files = '[]', updated_at = now() WHERE id = $1`, stateID)
	metrics.Imports.WithLabelValues(typ, "success").Inc()
	s.log.Info("import finished", "user", userID, "type", typ, "items", total)
}

func (s *Service) process(ctx context.Context, userID, stateID, typ string, files []string, start int) (int, error) {
	// hash of the key → track (nil = not found): the same size for any name
	cache := map[[sha256.Size]byte]*spotify.Track{}
	var batch []pending
	flush := func(current int) error {
		if len(batch) > 0 {
			if err := s.store(ctx, userID, typ, batch); err != nil {
				return err
			}
			if typ == TypePrivacy {
				if err := s.linkHistory(ctx, userID, batch); err != nil {
					return err
				}
			}
			batch = batch[:0]
		}
		_, err := s.pool.Exec(ctx, `UPDATE import_states SET current = $2, updated_at = now() WHERE id = $1`, stateID, current)
		return err
	}
	paused := func(until time.Time) { s.setWaiting(stateID, until) }
	total, err := scanFiles(typ, files, func(i int, it item) error {
		if i < start || it.MsPlayed < 30_000 {
			return nil
		}
		var key string
		switch typ {
		case TypeFullPrivacy:
			if it.TrackURI == "" || it.Track == "" || it.Artist == "" {
				return nil // podcasts, unknown tracks
			}
			parts := strings.Split(it.TrackURI, ":")
			if len(parts) < 3 || parts[2] == "" {
				return nil
			}
			key = parts[2]
		default:
			key = it.Track + "-" + it.Artist
		}
		hash := sha256.Sum256([]byte(key))
		tr, ok := cache[hash]
		if !ok {
			var err error
			if typ == TypeFullPrivacy {
				tr, err = s.fetchTrack(ctx, userID, key, paused)
			} else {
				tr, err = s.searchTrack(ctx, userID, it.Track, it.Artist, paused)
			}
			if err != nil {
				return err
			}
			if len(cache) > 100_000 {
				clear(cache)
			}
			cache[hash] = tr
		}
		if tr == nil {
			return nil
		}
		batch = append(batch, pending{track: *tr, playedAt: it.EndTime, item: it})
		if len(batch) >= 20 {
			return flush(i + 1)
		}
		return nil
	})
	if err != nil {
		return total, err
	}
	return total, flush(total)
}

func (s *Service) fetchTrack(ctx context.Context, userID, id string, paused func(time.Time)) (*spotify.Track, error) {
	if tr, err := s.knownTrack(ctx, id); tr != nil || err != nil {
		return tr, err
	}
	tr, err := patient(ctx, paused, func() (*spotify.Track, error) { return s.spotify.GetTrack(ctx, userID, id) })
	if spotify.IsStatus(err, 404) || spotify.IsStatus(err, 400) {
		return nil, nil
	}
	return tr, err
}

// knownTrack is a track of the catalogue with what a play needs, without a
// request. nil when it, its album or an artist is missing or a placeholder.
func (s *Service) knownTrack(ctx context.Context, id string) (*spotify.Track, error) {
	var complete bool
	err := s.pool.QueryRow(ctx, `SELECT true FROM tracks t
		WHERE t.id = $1 AND t.duration_ms > 0 AND cardinality(t.artist_ids) > 0
			AND EXISTS (SELECT 1 FROM albums WHERE id = t.album_id)
			AND NOT EXISTS (SELECT 1 FROM unnest(t.artist_ids) AS x(id)
				WHERE NOT EXISTS (SELECT 1 FROM artists a WHERE a.id = x.id))
			AND NOT EXISTS (SELECT 1 FROM catalog_pending p WHERE (p.kind = 'albums' AND p.id = t.album_id)
				OR (p.kind = 'artists' AND p.id = ANY(t.artist_ids)))`, id).Scan(&complete)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// The whole row: it is stored again if it is removed before the batch is.
	rows, err := db.GetTracks(ctx, s.pool, []string{id})
	if err != nil || rows[id] == nil {
		return nil, err
	}
	t := rows[id]
	tr := &spotify.Track{ID: id, Name: t.Name, URI: t.URI, DurationMs: t.DurationMs, DiscNumber: t.DiscNumber,
		TrackNumber: t.TrackNumber, Explicit: t.Explicit, Popularity: t.Popularity, PreviewURL: t.PreviewURL,
		IsLocal: t.IsLocal, Album: spotify.SimpleAlbum{ID: t.AlbumID}}
	for _, a := range t.ArtistIDs {
		tr.Artists = append(tr.Artists, spotify.SimpleArtist{ID: a})
	}
	return tr, nil
}

// patient repeats a lookup after a pause, of Spotify or of the request budget:
// a long import waits instead of failing. A restart marks it as failed, to be
// taken up again from the same place. paused is told the end of a pause, and
// the zero time when it is over.
func patient[T any](ctx context.Context, paused func(time.Time), lookup func() (T, error)) (T, error) {
	for {
		v, err := lookup()
		var se *spotify.Error
		if !errors.As(err, &se) || se.Status != http.StatusTooManyRequests || se.RetryAfter <= 0 {
			return v, err
		}
		paused(time.Now().Add(se.RetryAfter))
		select {
		case <-ctx.Done():
			paused(time.Time{})
			return v, ctx.Err()
		case <-time.After(se.RetryAfter):
			paused(time.Time{})
		}
	}
}

// searchTrack matches "track - artist": first hit of
// track:<t> artist:<a>, then the same with the text before brackets.
func (s *Service) searchTrack(ctx context.Context, userID, track, artist string, paused func(time.Time)) (*spotify.Track, error) {
	try := func(t, a string) (*spotify.Track, error) {
		t, a = cut(removeDiacritics(t), 100), cut(removeDiacritics(a), 100)
		res, err := patient(ctx, paused, func() (*spotify.SearchResult, error) {
			return s.spotify.Search(ctx, userID, "track:"+t+" artist:"+a, []string{"track"}, 10, 0)
		})
		if spotify.IsStatus(err, 404) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if res.Tracks == nil || len(res.Tracks.Items) == 0 {
			return nil, nil
		}
		tr := res.Tracks.Items[0]
		return &tr, nil
	}
	tr, err := try(track, artist)
	if err != nil || tr != nil {
		return tr, err
	}
	t, a := beforeParenthesis(track), beforeParenthesis(artist)
	if t == track && a == artist {
		return nil, nil // the same search again
	}
	return try(t, a)
}

// store saves a batch: catalog, duplicate check (same track ±60 s in the DB,
// or any play of this batch within 60 s), first_listened_at.
func (s *Service) store(ctx context.Context, userID, typ string, batch []pending) error {
	u, err := db.GetUser(ctx, s.pool, userID)
	if err != nil {
		return err
	}
	tracks := make([]spotify.Track, 0, len(batch))
	for _, p := range batch {
		tracks = append(tracks, p.track)
	}
	// A failed album or artist lookup leaves placeholders that are filled later:
	// it must not fail the import.
	if err := tracker.EnsureCatalog(ctx, s.pool, s.spotify, userID, tracks); err != nil {
		if le := (*tracker.LookupError)(nil); !errors.As(err, &le) {
			return err
		}
		s.log.Warn("import: catalog incomplete, filled later", "err", err)
	}
	var plays []db.Play
	var first time.Time
	for _, p := range batch {
		if len(p.track.Artists) == 0 {
			continue
		}
		dup, err := db.HasPlayNear(ctx, s.pool, userID, p.track.ID, p.playedAt, 60*time.Second)
		if err != nil {
			return err
		}
		if dup {
			continue
		}
		inBatch := false
		for _, q := range plays {
			if q.TrackID == p.track.ID && q.PlayedAt.Sub(p.playedAt).Abs() <= 60*time.Second {
				inBatch = true
				break
			}
		}
		if inBatch {
			continue
		}
		ids := make([]string, 0, len(p.track.Artists))
		for _, a := range p.track.Artists {
			ids = append(ids, a.ID)
		}
		plays = append(plays, db.Play{UserID: userID, TrackID: p.track.ID, AlbumID: p.track.Album.ID,
			PrimaryArtistID: ids[0], ArtistIDs: ids, PlayedAt: p.playedAt, DurationMs: p.track.DurationMs,
			Blacklisted: u.IsBlacklisted(ids[0]), Source: typ})
		if first.IsZero() || p.playedAt.Before(first) {
			first = p.playedAt
		}
	}
	if _, err := db.InsertPlays(ctx, s.pool, plays); err != nil {
		return err
	}
	if !first.IsZero() {
		return db.UpdateFirstListenedAt(ctx, s.pool, userID, first)
	}
	return nil
}

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// removeDiacritics builds its transformer on every call: one keeps buffers
// between calls, and the accounts import side by side.
func removeDiacritics(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		return s
	}
	return out
}

// beforeParenthesis returns the text before the first ( ) [ ] with ' replaced by a space.
func beforeParenthesis(s string) string {
	if i := strings.IndexAny(s, "()[]"); i >= 0 {
		return strings.ReplaceAll(s[:i], "'", " ")
	}
	return s
}
