package httpapi

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

// Two admins who demote or delete each other at the same moment must not leave
// the server without one.
func TestOneAdminAlwaysRemains(t *testing.T) {
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) })
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := e.api.Pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	other := &db.User{ID: db.NewID(), SpotifyID: "s2", Username: "Other", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, e.api.Pool, other); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		auth.HashToken(testSessionKey, "tok2"), other.ID, time.Now().Add(time.Hour))

	call := func(token, method, path, body string) {
		req, _ := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: token})
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Error(err)
			return
		}
		resp.Body.Close()
	}
	type request struct{ token, method, path, body string }
	race := func(what string, i int, requests ...request) {
		t.Helper()
		var wg sync.WaitGroup
		start := make(chan struct{})
		for _, c := range requests {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				call(c.token, c.method, c.path, c.body)
			}()
		}
		close(start)
		wg.Wait()
		var admins int
		if err := e.api.Pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE admin`).Scan(&admins); err != nil {
			t.Fatal(err)
		}
		if admins == 0 {
			t.Fatalf("%s, round %d: no admin left", what, i)
		}
	}
	for i := range 40 {
		exec(`UPDATE users SET admin = true`)
		race("demote", i,
			request{"tok", http.MethodPut, "/api/admin/" + other.ID, `{"status":false}`},
			request{"tok2", http.MethodPut, "/api/admin/" + e.user.ID, `{"status":false}`})
	}
	for i := range 40 {
		exec(`DELETE FROM users WHERE id = $1`, other.ID)
		if err := db.InsertUser(ctx, e.api.Pool, other); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
			auth.HashToken(testSessionKey, "tok2"), other.ID, time.Now().Add(time.Hour))
		exec(`UPDATE users SET admin = true`)
		race("delete", i,
			request{"tok", http.MethodDelete, "/api/account/" + other.ID, ""},
			request{"tok2", http.MethodPut, "/api/admin/" + e.user.ID, `{"status":false}`})
	}
}
