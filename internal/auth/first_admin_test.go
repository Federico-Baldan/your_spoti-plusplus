package auth

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/spotify"
)

// First logins that arrive at the same moment make one admin, and one account
// when registrations are closed.
func TestSimultaneousFirstLogins(t *testing.T) {
	// The Spotify account is whatever the code says.
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/token" {
			_ = r.ParseForm()
			io.WriteString(w, `{"access_token":"`+r.Form.Get("code")+`","refresh_token":"rt","expires_in":3600}`)
			return
		}
		_, id, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		io.WriteString(w, `{"id":"`+id+`"}`)
	}))
	t.Cleanup(fake.Close)
	const logins = 8
	for name, open := range map[string]bool{"open": true, "closed": false} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			pool := dbtest.New(t)
			log := slog.New(slog.NewTextHandler(io.Discard, nil))
			cfg := &config.Config{BaseURL: "http://localhost:8080", SessionKey: strings.Repeat("k", 32)}
			sp := spotify.New("cid", "secret", &TokenStore{Pool: pool, Log: log}, nil)
			sp.SetBaseURLs(fake.URL+"/v1", fake.URL)
			s := New(cfg, pool, sp, log)
			if err := db.SaveGlobalPreferences(ctx, pool, db.GlobalPreferences{AllowRegistrations: open, AllowAffinity: true}); err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			start := make(chan struct{})
			for i := range logins {
				rec := httptest.NewRecorder()
				s.HandleLogin(rec, httptest.NewRequest("GET", "/api/oauth/spotify", nil))
				loc, err := url.Parse(rec.Result().Header.Get("Location"))
				if err != nil {
					t.Fatal(err)
				}
				req := httptest.NewRequest("GET", "/api/oauth/spotify/callback?code=account"+string(rune('a'+i))+
					"&state="+loc.Query().Get("state"), nil)
				for _, c := range rec.Result().Cookies() {
					req.AddCookie(c)
				}
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					s.HandleCallback(httptest.NewRecorder(), req)
				}()
			}
			close(start)
			wg.Wait()
			var users, admins int
			if err := pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE admin) FROM users`).Scan(&users, &admins); err != nil {
				t.Fatal(err)
			}
			want := 1
			if open {
				want = logins
			}
			if users != want || admins != 1 {
				t.Fatalf("%d accounts, %d admins, want %d and 1", users, admins, want)
			}
		})
	}
}
