package oauth

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

// With HTTPS the session cookie has another name: the consent page and its
// form must use it too (they read the cookie themselves for the form token).
func TestConsentWithHostCookie(t *testing.T) {
	e := newTestServer(t)
	e.s.cfg.SecureCookies = true
	ctx := context.Background()
	u := &db.User{ID: db.NewID(), SpotifyID: db.NewID(), Username: "alex", Admin: true, Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, e.s.pool, u); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	if err := e.s.auth.CreateSession(ctx, rec, u.ID); err != nil {
		t.Fatal(err)
	}
	session := rec.Result().Cookies()[0]
	code, m, _ := e.post(t, "/oauth/register", "application/json", `{"redirect_uris":["https://a.example/cb"]}`, nil)
	if code != http.StatusCreated {
		t.Fatalf("register: %d %v", code, m)
	}
	params := url.Values{"response_type": {"code"}, "client_id": {m["client_id"].(string)}, "redirect_uri": {"https://a.example/cb"},
		"code_challenge": {testChallenge(strings.Repeat("a", 43))}, "code_challenge_method": {"S256"}}

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	do := func(req *http.Request) (*http.Response, string) {
		t.Helper()
		req.AddCookie(session)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, string(b)
	}
	req, _ := http.NewRequest(http.MethodGet, e.base+"/oauth/authorize?"+params.Encode(), nil)
	resp, body := do(req)
	_, form, ok := strings.Cut(body, `name="csrf" value="`)
	if resp.StatusCode != http.StatusOK || !ok {
		t.Fatalf("consent page: %d %s", resp.StatusCode, body)
	}
	params.Set("csrf", form[:strings.IndexByte(form, '"')])
	params.Set("action", "allow")
	req, _ = http.NewRequest(http.MethodPost, e.base+"/oauth/authorize", strings.NewReader(params.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, body = do(req)
	if loc, _ := url.Parse(resp.Header.Get("Location")); resp.StatusCode != http.StatusSeeOther || loc.Query().Get("code") == "" {
		t.Fatalf("consent: %d %s %s", resp.StatusCode, resp.Header.Get("Location"), body)
	}
}
