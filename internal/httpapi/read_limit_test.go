package httpapi

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/stats"
)

// counts is how many of n parallel requests ended with each status.
func flood(t *testing.T, n int, url string, cookie bool) map[int]int {
	t.Helper()
	var mu sync.Mutex
	var wg sync.WaitGroup
	out := map[int]int{}
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, _ := get(t, url, cookie)
			mu.Lock()
			out[resp.StatusCode]++
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out
}

// slowRoute holds a database connection for d and records how many ran at once.
func slowRoute(e *meEnv, name string, d time.Duration) *atomic.Int32 {
	peak, now := &atomic.Int32{}, &atomic.Int32{}
	e.api.Router.Handle("GET /api/test/"+name, LoggedOrGuest, func(w http.ResponseWriter, r *http.Request) error {
		n := now.Add(1)
		defer now.Add(-1)
		for p := peak.Load(); n > p && !peak.CompareAndSwap(p, n); p = peak.Load() {
		}
		if _, err := e.api.Pool.Exec(r.Context(), `SELECT pg_sleep($1)`, d.Seconds()); err != nil {
			return err
		}
		return NoContent(w)
	})
	return peak
}

// The page of one account fires many requests at once: all of them are answered.
func TestOwnParallelReadsAreQueuedNotRefused(t *testing.T) {
	e, _, _ := accessEnv(t)
	peak := slowRoute(e, "quick", 20*time.Millisecond)
	if got := flood(t, 40, e.srv.URL+"/api/test/quick", true); got[204] != 40 {
		t.Fatalf("statuses %v", got)
	}
	if p := int(peak.Load()); p > readsPerAccount {
		t.Fatalf("%d at once", p)
	}
}

// neverRead sends n requests for url over connections of their own that take
// nothing of the answer.
func neverRead(t *testing.T, e *meEnv, path string, n int) {
	t.Helper()
	for range n {
		c, err := net.Dial("tcp", e.srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		if err := c.(*net.TCPConn).SetReadBuffer(1024); err != nil {
			t.Fatal(err)
		}
		if _, err := fmt.Fprintf(c, "GET %s HTTP/1.1\r\nHost: x\r\nCookie: %s=tok\r\n\r\n", path, auth.SessionCookie); err != nil {
			t.Fatal(err)
		}
	}
}

// A client that never takes its answer does not keep its slot: the answer has
// a deadline too.
func TestNeverReadingClientsFreeTheirSlots(t *testing.T) {
	e, _, _ := accessEnv(t)
	e.api.Router.WriteTimeout = time.Second
	e.api.Router.ReadWait = 5 * time.Second
	var writing atomic.Int32
	// more than the socket buffers of both ends hold
	big := make([]byte, 32<<20)
	e.api.Router.Handle("GET /api/test/big", LoggedOrGuest, func(w http.ResponseWriter, _ *http.Request) error {
		writing.Add(1)
		_, err := w.Write(big)
		return err
	})
	slowRoute(e, "quick", time.Millisecond)
	neverRead(t, e, "/api/test/big", readsPerAccount)
	// as many as one account has slots (a pool of 10 connections)
	for start := time.Now(); writing.Load() < 4; time.Sleep(10 * time.Millisecond) {
		if time.Since(start) > 5*time.Second {
			t.Fatalf("%d answers started", writing.Load())
		}
	}
	if resp, body := get(t, e.srv.URL+"/api/test/quick", true); resp.StatusCode != 204 {
		t.Fatalf("behind clients that do not read: %d %s", resp.StatusCode, body)
	}
}

// The deadline of an answer ends with it: the next request on the same
// connection is not cut off.
func TestWriteDeadlineDoesNotOutliveTheAnswer(t *testing.T) {
	e, _, _ := accessEnv(t)
	e.api.Router.WriteTimeout = 200 * time.Millisecond
	slowRoute(e, "quick", time.Millisecond)
	client := &http.Client{Transport: &http.Transport{MaxConnsPerHost: 1}}
	defer client.CloseIdleConnections()
	for i, path := range []string{"/api/test/quick", "/api/test/quick", "/api/me"} {
		reused := false
		ctx := httptrace.WithClientTrace(context.Background(), &httptrace.ClientTrace{
			GotConn: func(c httptrace.GotConnInfo) { reused = c.Reused },
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, e.srv.URL+path, nil)
		req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "tok"})
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if _, err := io.Copy(io.Discard, resp.Body); err != nil || resp.StatusCode >= 300 || reused != (i > 0) {
			t.Fatalf("%s: %d, reused %v, %v", path, resp.StatusCode, reused, err)
		}
		resp.Body.Close()
		time.Sleep(400 * time.Millisecond)
	}
}

// timedGet is how long a request with that session takes to be answered.
func timedGet(t *testing.T, url, session string) (int, time.Duration) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	if session != "" {
		req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: session})
	}
	start := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode, time.Since(start)
}

// One account (with its own share link) cannot fill all slots, and one share
// link cannot fill those of all share links: others do not have to wait.
func TestOneAccountOrLinkLeavesSlotsForOthers(t *testing.T) {
	e, other, _ := accessEnv(t)
	ctx := context.Background()
	if _, err := e.api.Pool.Exec(ctx, `UPDATE users SET public_token = $2 WHERE id = $1`, other.ID, "share2"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.api.Pool.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		auth.HashToken(testSessionKey, "tok2"), other.ID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	slowRoute(e, "slow", 2*time.Second)
	slowRoute(e, "quick", time.Millisecond)

	for name, tc := range map[string]struct {
		flood           []string // session or share link of the flooder
		otherURL, other string
	}{
		"account with its link": {[]string{"tok", ""}, "/api/test/quick", "tok2"},
		"share link":            {[]string{""}, "/api/test/quick?to" + "ken=share2", ""},
	} {
		var wg sync.WaitGroup
		for _, session := range tc.flood {
			url := e.srv.URL + "/api/test/slow"
			if session == "" {
				url += "?" + guest
			}
			for range 8 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					timedGet(t, url, session)
				}()
			}
		}
		time.Sleep(300 * time.Millisecond)
		if code, took := timedGet(t, e.srv.URL+tc.otherURL, tc.other); code != 204 || took > time.Second {
			t.Errorf("%s: the other one got %d after %s", name, code, took)
		}
		wg.Wait()
	}
}

// Whoever floods a share link gets 429 and leaves connections and the owner alone.
func TestShareLinkFloodLeavesRoomForOthers(t *testing.T) {
	e, _, _ := accessEnv(t)
	e.api.Router.ReadWait = 200 * time.Millisecond
	peak := slowRoute(e, "slow", time.Second)
	done := make(chan map[int]int)
	go func() { done <- flood(t, 40, e.srv.URL+"/api/test/slow?"+guest, false) }()
	time.Sleep(100 * time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if _, err := e.api.Pool.Exec(ctx, `SELECT 1`); err != nil {
		t.Errorf("no connection left for health and sync: %v", err)
	}
	start := time.Now()
	slowRoute(e, "own", time.Millisecond)
	if resp, body := get(t, e.srv.URL+"/api/test/own", true); resp.StatusCode != 204 || time.Since(start) > 400*time.Millisecond {
		t.Errorf("owner behind the visitors: %d %s after %s", resp.StatusCode, body, time.Since(start))
	}
	got := <-done
	if got[429] == 0 || got[204] == 0 || got[204]+got[429] != 40 {
		t.Errorf("statuses %v", got)
	}
	if p := int(peak.Load()); p > readsPerShareLink {
		t.Errorf("%d visitor requests at once", p)
	}
}

func TestSlowReadIsCancelled(t *testing.T) {
	e, _, _ := accessEnv(t)
	e.api.Router.ReadTimeout = 200 * time.Millisecond
	slowRoute(e, "forever", 30*time.Second)
	start := time.Now()
	resp, body := get(t, e.srv.URL+"/api/test/forever", true)
	if resp.StatusCode != 503 || !strings.Contains(body, "QUERY_TIMEOUT") || time.Since(start) > 5*time.Second {
		t.Fatalf("%d %s after %s", resp.StatusCode, body, time.Since(start))
	}
}

// createTop asks for a playlist of the top songs.
func createTop(t *testing.T, url string) int {
	t.Helper()
	code, _ := send(t, http.MethodPost, url+"/api/spotify/playlist/create", "application/json",
		strings.NewReader(`{"name":"x","type":"top","nb":10,"interval":{"start":946684800000}}`))
	return code
}

// The statistics query of a new playlist is one like those of the pages.
func TestPlaylistCreationQueriesUseTheGate(t *testing.T) {
	e, _, _ := accessEnv(t)
	e.api.Router.ReadWait, e.api.Router.ReadTimeout = 200*time.Millisecond, 2*time.Second
	ctx := context.Background()
	tx, err := e.api.Pool.Begin(ctx) // the statistics queries wait for this lock
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `LOCK TABLE plays IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	codes := map[int]int{}
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code := createTop(t, e.srv.URL)
			mu.Lock()
			codes[code]++
			mu.Unlock()
		}()
	}
	time.Sleep(700 * time.Millisecond)
	var waiting int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
		t.Fatal(err)
	}
	if waiting < 1 || waiting > 4 {
		t.Errorf("%d queries of one account at once", waiting)
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
		if codes[429] == 0 || codes[503] == 0 || codes[429]+codes[503] != 20 {
			t.Errorf("statuses %v", codes)
		}
	case <-time.After(5 * time.Second):
		t.Error("the queries have no deadline")
		_ = tx.Rollback(ctx)
		<-done
	}
}

// The slot is free again before Spotify is asked: a slow Spotify does not hold
// up the statistics.
func TestPlaylistCreationFreesItsSlotBeforeSpotify(t *testing.T) {
	asked, answer := make(chan struct{}, 8), make(chan struct{})
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		asked <- struct{}{}
		<-answer
		io.WriteString(w, `{"id":"new","name":"x","owner":{"id":"s1"}}`)
	})
	e.api.Stats = stats.New(e.api.Pool, "Europe/Paris")
	e.api.registerStats()
	e.api.Router.ReadWait = 200 * time.Millisecond
	slowRoute(e, "quick", time.Millisecond)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if code := createTop(t, e.srv.URL); code != 204 {
				t.Errorf("create: %d", code)
			}
		}()
	}
	defer wg.Wait()
	defer close(answer)
	for range 4 {
		select {
		case <-asked:
		case <-time.After(5 * time.Second):
			t.Fatal("Spotify was not asked")
		}
	}
	if resp, body := get(t, e.srv.URL+"/api/test/quick", true); resp.StatusCode != 204 {
		t.Fatalf("while Spotify answers: %d %s", resp.StatusCode, body)
	}
}

// Each account named for affinity is looked up once.
func TestAffinityLooksUpEachAccountOnce(t *testing.T) {
	e, other, _ := accessEnv(t)
	yes := true
	other.Settings.AffinitySharing = &yes
	if err := db.MergeSettings(context.Background(), e.api.Pool, other.ID, other.Settings, "affinitySharing"); err != nil {
		t.Fatal(err)
	}
	q := &countingQuerier{Querier: e.api.Pool}
	ids := []string{e.user.ID}
	for range 100 {
		ids = append(ids, other.ID)
	}
	if err := sharedWith(context.Background(), q, e.user.ID, ids); err != nil || q.n != 1 {
		t.Fatalf("%d lookups of one account, %v", q.n, err)
	}
}

type countingQuerier struct {
	db.Querier
	n int
}

func (c *countingQuerier) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	c.n++
	return c.Querier.QueryRow(ctx, sql, args...)
}

// Answers with one entry per bucket grow with the history: past a size they are
// refused, instead of being held in memory.
func TestOversizedStatisticsAnswerIsRefused(t *testing.T) {
	e, _, _ := accessEnv(t)
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO artists (id, name) VALUES ('ar1', 'An artist')`,
		`INSERT INTO plays (user_id, track_id, album_id, primary_artist_id, artist_ids, played_at, duration_ms, source)
			SELECT '` + e.user.ID + `', 't1', 'al1', 'ar1', '{ar1}', timestamptz '2020-01-01 12:00:00Z' + i * interval '1 day',
			200000, 'live' FROM generate_series(0, 199) i`,
	} {
		if _, err := e.api.Pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	e.api.Stats.MaxAnswer = 4 << 10
	url := e.srv.URL + "/api/spotify/different_artists_per?start=2020-01-01T00:00:00Z&end=2021-01-01T00:00:00Z&timeSplit="
	resp, body := get(t, url+"day", true)
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(body, "ANSWER_TOO_LARGE") {
		t.Errorf("200 buckets: %d %.200s", resp.StatusCode, body)
	}
	resp, body = get(t, url+"year", true)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "An artist") {
		t.Errorf("one bucket: %d %.200s", resp.StatusCode, body)
	}
}
