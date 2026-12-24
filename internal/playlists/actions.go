package playlists

// The record of a cleanup action (cleanup_actions): written before the first
// write to Spotify, updated while the operation runs, and used by Undo.

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// ErrBusy is returned while an apply, dedupe or undo works on the action.
var ErrBusy = errors.New("action in progress")

const (
	// writeTimeout limits the writes of one operation. They do not stop when
	// the HTTP request is cancelled: half a change is worse than a slow one.
	writeTimeout = 10 * time.Minute
	// staleLock must be longer than writeTimeout: an older lock was left by a
	// stopped server.
	staleLock = "15 minutes"
)

func writeContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
}

// actionItem is an entry of cleanup_actions.items.
type actionItem struct {
	ID string `json:"id"`
	// Position in the playlist, counting every entry (also local files,
	// episodes and removed tracks).
	Position int        `json:"position"`
	AddedAt  *time.Time `json:"added_at,omitempty"`
	Archived bool       `json:"archived"` // added to the archive by this action
	// Verify: not known to be gone from the source (the removal is not
	// confirmed, or a dedupe may have put one copy back).
	Verify bool `json:"verify,omitempty"`
	// Tried: undo sent the add; Spotify may have applied it.
	Tried    bool `json:"tried,omitempty"`
	Restored bool `json:"restored,omitempty"`
	// Kept: copies of the track the action left in the source.
	Kept int `json:"kept,omitempty"`
}

func (s *Service) createAction(ctx context.Context, userID, sourceID, sourceName string, archive *PlaylistRef, items []actionItem) (int64, error) {
	ij, err := json.Marshal(items)
	if err != nil {
		return 0, err
	}
	var archID, archName *string
	if archive != nil {
		archID, archName = &archive.ID, &archive.Name
	}
	var id int64
	err = s.pool.QueryRow(ctx, `INSERT INTO cleanup_actions (user_id, source_id, source_name, archive_id, archive_name, items, incomplete, locked_at)
		VALUES ($1, $2, $3, $4, $5, $6, true, now()) RETURNING id`, userID, sourceID, sourceName, archID, archName, ij).Scan(&id)
	return id, err
}

func (s *Service) saveItems(ctx context.Context, id int64, items []actionItem) error {
	ij, err := json.Marshal(items)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `UPDATE cleanup_actions SET items = $2, locked_at = now() WHERE id = $1`, id, ij)
	return err
}

// releaseAction ends the lock; a context of its own, because it also runs
// after the operation's context timed out.
func (s *Service) releaseAction(ctx context.Context, id int64) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if _, err := s.pool.Exec(ctx, `UPDATE cleanup_actions SET locked_at = NULL WHERE id = $1`, id); err != nil {
		s.log.Warn("release cleanup action", "id", id, "err", err)
	}
}

func (s *Service) deleteAction(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM cleanup_actions WHERE id = $1`, id)
	return err
}

// occurrences counts how often each id is in the source right now.
func (s *Service) occurrences(ctx context.Context, u *db.User, sourceID string, ids []string) (map[string]int, error) {
	out := map[string]int{}
	if sourceID == LikedID {
		has, err := s.sp.LibraryContains(ctx, u.ID, (&live{}).uris(ids))
		if err != nil {
			return nil, err
		}
		for i, ok := range has {
			if ok && i < len(ids) {
				out[ids[i]] = 1
			}
		}
		return out, nil
	}
	l, err := s.fetchSource(ctx, u, sourceID)
	if err != nil {
		return nil, err
	}
	for _, id := range l.raw {
		out[id]++
	}
	return out, nil
}

// recordRemoved corrects the record after a removal failed part way: tracks of
// which every recorded entry is still in the source leave the record; without
// any removed entry the action is deleted. When the source cannot be read, or
// only some copies of a track are there, the entries stay marked Verify and
// Undo checks them.
func (s *Service) recordRemoved(ctx context.Context, u *db.User, sourceID string, actionID int64, items []actionItem) {
	var pending []string
	recorded := map[string]int{}
	for _, it := range items {
		if it.Verify {
			if recorded[it.ID] == 0 {
				pending = append(pending, it.ID)
			}
			recorded[it.ID]++
		}
	}
	there, err := s.occurrences(ctx, u, sourceID, pending)
	if err != nil {
		s.log.Warn("check interrupted cleanup", "id", actionID, "err", err)
		return
	}
	items = slices.DeleteFunc(items, func(it actionItem) bool { return it.Verify && there[it.ID] >= recorded[it.ID] })
	for i := range items {
		if there[items[i].ID] == 0 {
			items[i].Verify = false
		}
	}
	if len(items) == 0 {
		err = s.deleteAction(ctx, actionID)
	} else {
		err = s.saveItems(ctx, actionID, items)
	}
	if err != nil {
		s.log.Warn("correct cleanup action", "id", actionID, "err", err)
	}
}

// rejected reports that Spotify refused the request, so it changed nothing.
func rejected(err error) bool {
	var se *spotify.Error
	if errors.As(err, &se) {
		return se.Status >= 400 && se.Status < 500
	}
	return errors.Is(err, spotify.ErrNoToken) || errors.Is(err, spotify.ErrRevoked)
}
