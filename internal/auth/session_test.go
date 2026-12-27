package auth

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// loggedIn finishes a Spotify login in a browser that already has the given
// cookies and returns its new session cookie.
func loggedIn(t *testing.T, s *Service, cookies ...*http.Cookie) *http.Cookie {
	t.Helper()
	rec := httptest.NewRecorder()
	s.HandleLogin(rec, httptest.NewRequest("GET", "/api/oauth/spotify", nil))
	res := rec.Result()
	loc, _ := url.Parse(res.Header.Get("Location"))
	req := httptest.NewRequest("GET", "/api/oauth/spotify/callback?code=good-code&state="+loc.Query().Get("state"), nil)
	for _, c := range append(res.Cookies(), cookies...) {
		req.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	s.HandleCallback(rec, req)
	for _, c := range rec.Result().Cookies() {
		if c.Name == SessionCookie && c.Value != "" {
			return c
		}
	}
	t.Fatalf("no session: %d %s", rec.Code, rec.Header().Get("Location"))
	return nil
}

// Signing in again ends the session the browser had; other devices stay
// signed in.
func TestSigningInAgainEndsTheOldSession(t *testing.T) {
	s, _ := setup(t)
	resolves := func(c *http.Cookie) bool {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/me", nil)
		req.AddCookie(c)
		id, err := s.Resolve(req, false)
		if err != nil {
			t.Fatal(err)
		}
		return id != nil
	}
	first := loggedIn(t, s)
	otherDevice := loggedIn(t, s)
	second := loggedIn(t, s, first)
	if resolves(first) {
		t.Error("the replaced session still works")
	}
	if !resolves(second) || !resolves(otherDevice) {
		t.Error("the new session and the other device must work")
	}
}
