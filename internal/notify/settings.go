package notify

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

// ErrInvalid wraps the reason settings are refused.
var ErrInvalid = errors.New("invalid notification settings")

// Delivery are the options of how messages are sent.
type Delivery struct {
	Tags       map[string]string `json:"tags"`       // category -> Apprise tag
	QuietStart string            `json:"quietStart"` // HH:MM in the server's timezone, "" = none
	QuietEnd   string            `json:"quietEnd"`
	DigestTime string            `json:"digestTime"` // HH:MM in the account's timezone
	MaxPerDay  int               `json:"maxPerDay"`  // 0 = no limit
}

// Instance are the settings of the server.
type Instance struct {
	Events map[string]bool `json:"events"`
	Delivery
}

const (
	maxTag    = 100
	maxPerDay = 1000
)

// Instance returns the settings of the server with the defaults filled in.
func (s *Service) Instance(ctx context.Context) (Instance, error) {
	in := Instance{Events: map[string]bool{}, Delivery: Delivery{Tags: map[string]string{}, DigestTime: "09:00", MaxPerDay: 20}}
	var stored map[string]bool
	err := s.pool.QueryRow(ctx, `SELECT events, tags, quiet_start, quiet_end, digest_time, max_per_day
		FROM notify_settings WHERE id = 1`).Scan(&stored, &in.Tags, &in.QuietStart, &in.QuietEnd, &in.DigestTime, &in.MaxPerDay)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return in, err
	}
	for _, e := range Events {
		if e.Personal() {
			continue
		}
		on, ok := stored[e.Key]
		if !ok {
			on = defaultOn(e, true)
		}
		in.Events[e.Key] = on
	}
	return in, nil
}

func validClock(v string) bool {
	_, err := time.Parse("15:04", v)
	return err == nil && len(v) == 5
}

// SaveInstance stores the settings of the server. Events not named keep
// their state.
func (s *Service) SaveInstance(ctx context.Context, in Instance) error {
	for key := range in.Events {
		if e, ok := eventOf(key); !ok || e.Personal() {
			return fmt.Errorf("%w: unknown event %q", ErrInvalid, key)
		}
	}
	tags := map[string]string{}
	for category, tag := range in.Tags {
		if !slices.Contains(Categories, category) || utf8.RuneCountInString(tag) > maxTag {
			return fmt.Errorf("%w: tags: a known category and at most %d characters", ErrInvalid, maxTag)
		}
		if tag != "" {
			tags[category] = tag
		}
	}
	switch {
	case !validClock(in.DigestTime):
		return fmt.Errorf("%w: digestTime: HH:MM", ErrInvalid)
	case (in.QuietStart == "") != (in.QuietEnd == ""),
		in.QuietStart != "" && (!validClock(in.QuietStart) || !validClock(in.QuietEnd)):
		return fmt.Errorf("%w: quiet hours: both as HH:MM or both empty", ErrInvalid)
	case in.MaxPerDay < 0 || in.MaxPerDay > maxPerDay:
		return fmt.Errorf("%w: maxPerDay: 0 to %d", ErrInvalid, maxPerDay)
	}
	events := in.Events
	if events == nil {
		events = map[string]bool{}
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO notify_settings (id, events, tags, quiet_start, quiet_end, digest_time, max_per_day)
		VALUES (1, $1, $2, $3, $4, $5, $6)
		ON CONFLICT (id) DO UPDATE SET events = notify_settings.events || excluded.events, tags = excluded.tags,
			quiet_start = excluded.quiet_start, quiet_end = excluded.quiet_end, digest_time = excluded.digest_time,
			max_per_day = excluded.max_per_day`,
		events, tags, in.QuietStart, in.QuietEnd, in.DigestTime, in.MaxPerDay)
	return err
}

// Personal returns the account's own events.
func (s *Service) Personal(ctx context.Context, u *db.User) (map[string]bool, error) {
	var stored map[string]bool
	err := s.pool.QueryRow(ctx, `SELECT events FROM notify_user_settings WHERE user_id = $1`, u.ID).Scan(&stored)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	out := map[string]bool{}
	for _, e := range Events {
		if !e.Personal() {
			continue
		}
		on, ok := stored[e.Key]
		if !ok {
			on = defaultOn(e, u.Admin)
		}
		out[e.Key] = on
	}
	return out, nil
}

// SavePersonal switches events of the account; the others keep their state.
func (s *Service) SavePersonal(ctx context.Context, userID string, events map[string]bool) error {
	for key := range events {
		if e, ok := eventOf(key); !ok || !e.Personal() {
			return fmt.Errorf("%w: unknown event %q", ErrInvalid, key)
		}
	}
	if len(events) == 0 {
		return nil
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO notify_user_settings (user_id, events) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET events = notify_user_settings.events || excluded.events`, userID, events)
	return err
}
