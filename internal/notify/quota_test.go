package notify_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/notify"
)

// A quota that stays used up shows as a row of short pauses: one problem, one
// message pair, and the daily limit stays free for other messages.
func TestOngoingQuotaIsOneProblem(t *testing.T) {
	e := newEnv(t)
	e.delivery(notify.Delivery{DigestTime: "09:00", MaxPerDay: 20})
	e.quiet("healthy")
	var got []sent
	for m := range 3 * 60 {
		if m%7 == 0 { // 5 minutes blocked, 2 minutes until the next refusal
			e.quota = e.now.Add(5 * time.Minute)
		}
		e.later(time.Minute)
		got = append(got, e.run()...)
	}
	if len(got) != 1 {
		t.Fatalf("%d messages during one exhaustion: %+v", len(got), got)
	}
	e.later(20 * time.Minute)
	e.one("over", "accepted again")
}

// After a long pause the tracker needs a moment: no "not being synced" alert.
func TestNoStaleAlertRightAfterAQuotaPause(t *testing.T) {
	e := newEnv(t)
	e.quiet("healthy")
	e.quota = e.now.Add(8 * time.Hour)
	e.one("quota", "Spotify")
	e.now = e.now.Add(8*time.Hour + time.Minute) // nothing synced meanwhile
	e.quiet("the pause just ended")
	e.now = e.now.Add(20 * time.Minute)
	e.one("quota over, sync not stale", "accepted again")
	// still nothing synced long after: now it is stale
	e.now = e.now.Add(6 * time.Hour)
	if got := e.run(); len(got) != 2 {
		t.Fatalf("both accounts stale: %+v", got)
	}
}

// The grouped last message of the day marks only what is in its text.
func TestGroupedMessageKeepsWhatDoesNotFit(t *testing.T) {
	e := newEnv(t)
	e.delivery(notify.Delivery{DigestTime: "09:00", MaxPerDay: 1})
	e.quiet("healthy")
	for i := range 40 {
		e.exec(`INSERT INTO notify_outbox (dedupe_key, event, category, title, body, type, created_at, not_before, expires_at)
			VALUES ($1, 'api_key', 'security', $2, 'Somebody created an API key for this account. Check the settings.', 'warning', $3, $3, $4)`,
			fmt.Sprintf("k%d", i), fmt.Sprintf("Entry %02d", i), e.now, e.now.Add(72*time.Hour))
	}
	m := e.run()
	if len(m) != 1 {
		t.Fatalf("%+v", m)
	}
	inText := strings.Count(m[0].Body, "• Entry ")
	var marked, pending int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status = 'sent'), count(*) FILTER (WHERE status = 'pending')
		FROM notify_outbox`).Scan(&marked, &pending); err != nil {
		t.Fatal(err)
	}
	if marked != inText || pending != 40-inText || inText < 2 || len([]rune(m[0].Body)) > 2000 || strings.HasSuffix(m[0].Body, "…") {
		t.Fatalf("in the text %d, marked sent %d, pending %d", inText, marked, pending)
	}
	e.later(25 * time.Hour)
	if next := e.run(); len(next) != 1 || !strings.Contains(next[0].Body, fmt.Sprintf("Entry %02d", inText)) {
		t.Fatalf("the rest goes out the next day: %+v", next)
	}
}
