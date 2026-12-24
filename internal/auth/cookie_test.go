package auth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// Over HTTPS the cookies carry the __Host- prefix: the browser then refuses
// the same names set by a sibling subdomain (e.g. the reports host) or with a
// longer path, and a cookie without the prefix is not accepted.
func TestHostCookiesWithHTTPS(t *testing.T) {
	s, _ := setup(t)
	s.cfg.BaseURL, s.cfg.SecureCookies = "https://music.example.com", true
	hostOnly := func(c *http.Cookie) {
		t.Helper()
		if !strings.HasPrefix(c.Name, "__Host-") || !c.Secure || c.Path != "/" || c.Domain != "" || !c.HttpOnly {
			t.Errorf("not a __Host- cookie: %s", c)
		}
	}

	rec := httptest.NewRecorder()
	s.HandleLogin(rec, httptest.NewRequest("GET", "/api/oauth/spotify", nil))
	oauth := rec.Result().Cookies()
	if len(oauth) != 1 {
		t.Fatalf("cookies %v", oauth)
	}
	hostOnly(oauth[0])
	loc, _ := url.Parse(rec.Header().Get("Location"))

	req := httptest.NewRequest("GET", "/api/oauth/spotify/callback?code=good-code&state="+loc.Query().Get("state"), nil)
	req.AddCookie(oauth[0])
	rec = httptest.NewRecorder()
	s.HandleCallback(rec, req)
	var session *http.Cookie
	for _, c := range rec.Result().Cookies() {
		hostOnly(c) // also the one that clears the state cookie
		if c.Value != "" {
			session = c
		}
	}
	if session == nil || session.Name != "__Host-ys_session" {
		t.Fatalf("session cookie: %v", rec.Result().Cookies())
	}

	req = httptest.NewRequest("GET", "/api/me", nil)
	req.AddCookie(session)
	if id, err := s.Resolve(req, false); err != nil || id == nil {
		t.Fatalf("resolve: %+v %v", id, err)
	}
	old := httptest.NewRequest("GET", "/api/me", nil)
	old.AddCookie(&http.Cookie{Name: "ys_session", Value: session.Value})
	if id, _ := s.Resolve(old, false); id != nil {
		t.Fatal("a cookie without the prefix is accepted: it can be planted")
	}

	rec = httptest.NewRecorder()
	s.Logout(rec, req)
	cleared := rec.Result().Cookies()
	if len(cleared) != 1 || cleared[0].Name != session.Name || cleared[0].MaxAge >= 0 {
		t.Fatalf("logout: %v", cleared)
	}
	hostOnly(cleared[0])
	if id, _ := s.Resolve(req, false); id != nil {
		t.Fatal("session still valid after logout")
	}
}

// Plain HTTP (loopback, LAN) cannot use the prefix: the names stay.
func TestPlainCookiesWithHTTP(t *testing.T) {
	s, _ := setup(t)
	res := login(t, s, "/", "good-code", false)
	if c := sessionCookie(res); c == nil || c.Name != "ys_session" || c.Secure {
		t.Fatalf("cookies %v", res.Cookies())
	}
}
