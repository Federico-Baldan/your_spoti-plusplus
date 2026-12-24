package notify

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
)

const (
	tick        = time.Minute
	keep        = 72 * time.Hour // a message not delivered until then is dropped
	maxAttempts = 5
	perTick     = 5
	maxBody     = 2000 // characters
)

// Service finds events in the database, queues their messages and delivers
// them. It only reads what the app stored: it never calls Spotify. One
// goroutine uses it (Run); Test may be called from others.
type Service struct {
	pool   *pgxpool.Pool
	client *Client
	log    *slog.Logger

	DefaultTZ   string         // timezone of accounts without their own
	ServerTZ    *time.Location // of quiet hours, the daily maximum and server messages
	BaseURL     string         // address of the app, linked in messages
	Version     string         // newest version of the release notes
	SkipTracker bool           // the skip tracker runs on this server
	NoReleases  bool           // new releases are off on this server
	// QuotaUntil is the end of a pause for a used up Spotify quota, else zero.
	QuotaUntil func() time.Time
	Now        func() time.Time

	started time.Time
}

// New creates the service for the Apprise target.
func New(pool *pgxpool.Pool, t Target, log *slog.Logger) *Service {
	return &Service{pool: pool, client: NewClient(t), log: log, DefaultTZ: "UTC", ServerTZ: time.UTC,
		SkipTracker: true, Now: time.Now, QuotaUntil: func() time.Time { return time.Time{} }}
}

func (s *Service) stats() *stats.Service { return stats.New(s.pool, s.DefaultTZ) }

// Mode is how Apprise is addressed: "key", "urls" or "" (not set up).
func (s *Service) Mode() string { return s.client.target.Mode() }

// Run detects and delivers every minute until ctx ends.
func (s *Service) Run(ctx context.Context) {
	if err := s.Recover(ctx); err != nil {
		s.log.Warn("notifications", "err", err)
	}
	s.started = s.Now()
	t := time.NewTimer(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		step, cancel := context.WithTimeout(ctx, 3*time.Minute)
		if err := s.Step(step); err != nil && ctx.Err() == nil {
			s.log.Warn("notifications", "err", err)
		}
		cancel()
		t.Reset(tick)
	}
}

// Step looks for events once and delivers what is due.
func (s *Service) Step(ctx context.Context) error {
	if s.started.IsZero() {
		s.started = s.Now()
	}
	return errors.Join(s.detect(ctx), s.deliver(ctx))
}

// Recover gives up on messages that were being sent when the server stopped:
// they may have arrived.
func (s *Service) Recover(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `UPDATE notify_outbox SET status = 'failed', error = 'interrupted', title = '', body = '',
		done_at = $1 WHERE status = 'sending'`, s.Now())
	return err
}

// ---------- delivery ----------

// quiet reports whether now is in the quiet hours of the server's timezone.
func (s *Service) quiet(d Delivery) bool {
	if d.QuietStart == "" || d.QuietStart == d.QuietEnd {
		return false
	}
	now := s.Now().In(s.ServerTZ).Format("15:04")
	if d.QuietStart < d.QuietEnd {
		return now >= d.QuietStart && now < d.QuietEnd
	}
	return now >= d.QuietStart || now < d.QuietEnd // over midnight
}

type queued struct {
	id              int64
	category, title string
	body, typ       string
	attempts        int
}

// line is the message as an entry of a grouped one.
func (q queued) line() string { return "• " + q.title + "\n" + q.body }

func (s *Service) deliver(ctx context.Context) error {
	now := s.Now()
	if _, err := s.pool.Exec(ctx, `UPDATE notify_outbox SET status = 'skipped', error = 'expired', title = '', body = '', done_at = $1
		WHERE status = 'pending' AND expires_at <= $1`, now); err != nil {
		return err
	}
	in, err := s.Instance(ctx)
	if err != nil || s.quiet(in.Delivery) {
		return err
	}
	local := now.In(s.ServerTZ)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, s.ServerTZ)
	for range perTick {
		var sent int
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM notify_outbox WHERE counted AND done_at >= $1`, today).Scan(&sent); err != nil {
			return err
		}
		if in.MaxPerDay > 0 && sent >= in.MaxPerDay {
			return nil
		}
		rows, err := s.pool.Query(ctx, `SELECT id, category, title, body, type, attempts FROM notify_outbox
			WHERE status = 'pending' AND not_before <= $1 ORDER BY id LIMIT 100`, now)
		if err != nil {
			return err
		}
		due, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (queued, error) {
			var q queued
			return q, r.Scan(&q.id, &q.category, &q.title, &q.body, &q.typ, &q.attempts)
		})
		if err != nil || len(due) == 0 {
			return err
		}
		batch := due[:1]
		// The last message of the day takes the others of the same tag along, as
		// far as they fit into one text; the rest stays queued.
		if in.MaxPerDay > 0 && in.MaxPerDay-sent == 1 && len(due) > 1 {
			size := utf8.RuneCountInString(due[0].line())
			for _, q := range due[1:] {
				if in.Tags[q.category] != in.Tags[due[0].category] {
					continue
				}
				if size += 2 + utf8.RuneCountInString(q.line()); size > maxBody {
					break
				}
				batch = append(batch, q)
			}
		}
		if next, err := s.send(ctx, in, batch); err != nil || !next {
			return err
		}
	}
	return nil
}

// send delivers one message made of the batch. next is false when Apprise
// cannot be reached or refuses, so that nothing else is tried now.
func (s *Service) send(ctx context.Context, in Instance, batch []queued) (next bool, err error) {
	m := Message{Title: batch[0].title, Body: batch[0].body, Type: batch[0].typ, Tag: in.Tags[batch[0].category]}
	ids := []int64{}
	for _, q := range batch {
		ids = append(ids, q.id)
	}
	if len(batch) > 1 {
		var lines []string
		for _, q := range batch {
			lines = append(lines, q.line())
			if q.typ == "failure" || (q.typ == "warning" && m.Type != "failure") {
				m.Type = q.typ
			}
		}
		m.Title = text(s.serverLanguage(ctx), "group.title", args{"n": len(batch)})
		m.Body = strings.Join(lines, "\n\n")
	}
	if _, err := s.pool.Exec(ctx, `UPDATE notify_outbox SET status = 'sending' WHERE id = ANY($1)`, ids); err != nil {
		return false, err
	}
	sendErr := s.client.Send(ctx, m)
	// Recording must not be lost when the server is stopping.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	now := s.Now()
	var e *SendError
	switch {
	case sendErr == nil:
		_, err = s.pool.Exec(ctx, `UPDATE notify_outbox SET status = 'sent', error = '', attempts = attempts + 1,
			counted = (id = $2), title = '', body = '', done_at = $3 WHERE id = ANY($1)`, ids, ids[0], now)
		return true, err
	case errors.As(sendErr, &e) && e.Retry:
		wait := max(time.Minute<<min(batch[0].attempts, 6), e.After)
		s.log.Warn("notification not delivered, will retry", "err", sendErr, "attempt", batch[0].attempts+1)
		_, err = s.pool.Exec(ctx, `UPDATE notify_outbox SET attempts = attempts + 1, error = $2, not_before = $3,
			status = CASE WHEN attempts + 1 >= $4 THEN 'failed' ELSE 'pending' END,
			title = CASE WHEN attempts + 1 >= $4 THEN '' ELSE title END,
			body = CASE WHEN attempts + 1 >= $4 THEN '' ELSE body END,
			done_at = CASE WHEN attempts + 1 >= $4 THEN $5::timestamptz END
			WHERE id = ANY($1)`, ids, e.Code, now.Add(wait), maxAttempts, now)
		return false, err
	}
	s.log.Warn("notification not delivered", "err", sendErr)
	_, err = s.pool.Exec(ctx, `UPDATE notify_outbox SET status = 'failed', error = $2, attempts = attempts + 1,
		title = '', body = '', done_at = $3 WHERE id = ANY($1)`, ids, Code(sendErr), now)
	return Code(sendErr) == "partial", err
}

// Failure is the last delivery, when it failed.
type Failure struct {
	Code string    `json:"code"`
	At   time.Time `json:"at"`
}

// LastError returns nil when the last delivery worked (or there was none).
func (s *Service) LastError(ctx context.Context) (*Failure, error) {
	var status string
	f := &Failure{}
	err := s.pool.QueryRow(ctx, `SELECT status, error, done_at FROM notify_outbox
		WHERE status IN ('sent', 'failed') AND done_at IS NOT NULL ORDER BY done_at DESC, id DESC LIMIT 1`).
		Scan(&status, &f.Code, &f.At)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && status != "failed") {
		return nil, nil
	}
	return f, err
}

// Test sends a test message at once, with the tag of the category (or the
// default tag). Quiet hours and the daily maximum do not apply.
func (s *Service) Test(ctx context.Context, category, lang string) error {
	in, err := s.Instance(ctx)
	if err != nil {
		return err
	}
	return s.client.Send(ctx, Message{Title: text(lang, "test.title", nil), Body: text(lang, "test.body", nil),
		Type: "info", Tag: in.Tags[category]})
}

// cut shortens a text to n characters.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}
