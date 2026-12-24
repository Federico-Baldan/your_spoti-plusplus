package oauth

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
)

func register(t *testing.T, e *testEnv, body string) (int, string) {
	t.Helper()
	code, m, _ := e.post(t, "/oauth/register", "application/json", body, nil)
	id, _ := m["client_id"].(string)
	return code, id
}

const oneURI = `{"redirect_uris":["https://a.example/cb"],"client_name":"c"}`

// Registration is open to everybody: one address only gets so many clients.
func TestRegistrationIsRateLimited(t *testing.T) {
	e := newTestServer(t)
	ok, limited := 0, 0
	for range registerBurst + 15 {
		switch code, _ := register(t, e, oneURI); code {
		case http.StatusCreated:
			ok++
		case http.StatusTooManyRequests:
			limited++
		default:
			t.Fatalf("status %d", code)
		}
	}
	if ok < registerBurst || ok > registerBurst+2 || limited == 0 {
		t.Fatalf("%d registered, %d limited", ok, limited)
	}
}

// Clients nobody authorized are capped (the oldest go first, so a flood cannot
// lock the owner out) and expire. Authorized clients and running
// authorizations stay.
func TestUnusedClientsAreCappedAndExpire(t *testing.T) {
	e := newTestServer(t)
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := e.s.pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	count := func(where string) (n int) {
		t.Helper()
		if err := e.s.pool.QueryRow(ctx, `SELECT count(*) FROM oauth_clients WHERE `+where).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	u := &db.User{ID: db.NewID(), SpotifyID: "x", Username: "x", Admin: true, Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, e.s.pool, u); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO oauth_clients (id, redirect_uris, created_at)
		SELECT 'old' || n, '{https://a.example/cb}', now() - interval '2 days' + n * interval '1 second'
		FROM generate_series(1, $1) n`, maxUnusedClients+2)
	exec(`INSERT INTO oauth_grants (id, client_id, user_id) VALUES ('g', 'old1', $1)`, u.ID)
	exec(`INSERT INTO oauth_codes (code_hash, client_id, user_id, request, expires_at)
		VALUES ('h', 'old2', $1, '{}', now() + interval '1 minute')`, u.ID)

	code, id := register(t, e, oneURI)
	if code != http.StatusCreated {
		t.Fatalf("register at the cap: %d", code)
	}
	unused := `id NOT IN (SELECT client_id FROM oauth_grants) AND id NOT IN (SELECT client_id FROM oauth_codes)`
	if n := count(unused); n != maxUnusedClients {
		t.Fatalf("%d unused clients, want %d", n, maxUnusedClients)
	}
	if count(fmt.Sprintf(`id IN ('%s', 'old1', 'old2')`, id)) != 3 || count(`id = 'old3'`) != 0 {
		t.Fatal("the wrong clients were removed")
	}
	if err := e.s.cleanupOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count("true"); n != 3 {
		t.Fatalf("%d clients after cleanup, want the new, the authorized and the pending one", n)
	}
}

func TestRegistrationSizeLimits(t *testing.T) {
	e := newTestServer(t)
	long := `{"redirect_uris":["https://a.example/` + strings.Repeat("a", maxRedirectURILen) + `"]}`
	if code, _ := register(t, e, long); code != http.StatusBadRequest {
		t.Errorf("long redirect URI: %d", code)
	}
	bidi := `{"redirect_uris":["https://a.example/cb"],"client_name":"Claude\u202e"}`
	if code, _ := register(t, e, bidi); code != http.StatusBadRequest {
		t.Errorf("text direction control in the name: %d", code)
	}
}

// authorize sends a request to the authorization endpoint without following.
func authorize(t *testing.T, e *testEnv, method string, params url.Values, cookie *http.Cookie) (*http.Response, string) {
	t.Helper()
	target, body := e.base+"/oauth/authorize", ""
	if method == http.MethodGet {
		target += "?" + params.Encode()
	} else {
		body = params.Encode()
	}
	req, _ := http.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept-Language", "en")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func adminSession(t *testing.T, e *testEnv) (*db.User, *http.Cookie) {
	t.Helper()
	ctx := context.Background()
	u := &db.User{ID: db.NewID(), SpotifyID: db.NewID(), Username: "alex", Admin: true, Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, e.s.pool, u); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	if err := e.s.auth.CreateSession(ctx, rec, u.ID); err != nil {
		t.Fatal(err)
	}
	return u, rec.Result().Cookies()[0]
}

// Anybody can register a client with any https address: a broken request for
// it must not send a visitor there (RFC 9700 4.11.2). Only a client this admin
// has authorized gets its errors by redirect.
func TestNoRedirectToUnapprovedClients(t *testing.T) {
	e := newTestServer(t)
	u, cookie := adminSession(t, e)
	_, id := register(t, e, `{"redirect_uris":["https://evil.example/cb"]}`)
	params := url.Values{"client_id": {id}, "redirect_uri": {"https://evil.example/cb"}, "response_type": {"bad"}}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for name, c := range map[string]*http.Cookie{"visitor": nil, "admin": cookie} {
			resp, body := authorize(t, e, method, params, c)
			if resp.StatusCode != http.StatusBadRequest || resp.Header.Get("Location") != "" || !strings.Contains(body, "The request of the MCP client is invalid: ") {
				t.Errorf("%s %s: %d %q", method, name, resp.StatusCode, resp.Header.Get("Location"))
			}
		}
	}
	if _, err := e.s.pool.Exec(context.Background(), `INSERT INTO oauth_grants (id, client_id, user_id) VALUES ('g', $1, $2)`, id, u.ID); err != nil {
		t.Fatal(err)
	}
	resp, _ := authorize(t, e, http.MethodGet, params, cookie)
	if loc := resp.Header.Get("Location"); resp.StatusCode != http.StatusSeeOther || !strings.Contains(loc, "error=unsupported_response_type") || !strings.Contains(loc, "iss="+url.QueryEscape(e.base)) {
		t.Errorf("authorized client: %d %q", resp.StatusCode, loc)
	}
	if resp, _ := authorize(t, e, http.MethodGet, params, nil); resp.Header.Get("Location") != "" {
		t.Errorf("authorized client, visitor: %q", resp.Header.Get("Location"))
	}
}

// The consent page shows the host the way it is really written, so that a
// look-alike in another alphabet stands out, and says that the name is the
// client's own claim.
func TestConsentShowsTheRealHost(t *testing.T) {
	e := newTestServer(t)
	_, cookie := adminSession(t, e)
	uri := "https://ev\u0456l.example/cb" // Cyrillic i
	code, id := register(t, e, `{"redirect_uris":["`+uri+`"],"client_name":"Claude"}`)
	if code != http.StatusCreated {
		t.Fatalf("register: %d", code)
	}
	params := url.Values{"client_id": {id}, "redirect_uri": {uri}, "response_type": {"code"},
		"code_challenge": {testChallenge(strings.Repeat("a", 43))}, "code_challenge_method": {"S256"}}
	resp, body := authorize(t, e, http.MethodGet, params, cookie)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("consent: %d %s", resp.StatusCode, body)
	}
	for _, want := range []string{"<dd>xn--evl-khd.example", consentTexts["en"].NonASCII, consentTexts["en"].SelfRegistered} {
		if !strings.Contains(body, want) {
			t.Errorf("page misses %q", want)
		}
	}
	if strings.Contains(body, "<dd>ev\u0456l.example") {
		t.Error("the look-alike host is shown as is")
	}
}

// With registration switched off a flood has nothing to fill: nothing is
// stored, the endpoint is not announced, and known clients can still be
// authorized.
func TestRegistrationCanBeSwitchedOff(t *testing.T) {
	e := newTestServer(t)
	_, cookie := adminSession(t, e)
	_, id := register(t, e, oneURI)
	e.s.cfg.RegistrationOff = true

	if code, _ := register(t, e, oneURI); code != http.StatusForbidden {
		t.Errorf("register: %d", code)
	}
	var n int
	if err := e.s.pool.QueryRow(context.Background(), `SELECT count(*) FROM oauth_clients`).Scan(&n); err != nil || n != 1 {
		t.Errorf("%d clients, %v", n, err)
	}
	resp, err := http.Get(e.base + "/.well-known/oauth-authorization-server")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	meta, _ := io.ReadAll(resp.Body)
	if strings.Contains(string(meta), "registration_endpoint") || !strings.Contains(string(meta), "token_endpoint") {
		t.Errorf("metadata: %s", meta)
	}
	params := url.Values{"client_id": {id}, "redirect_uri": {"https://a.example/cb"}, "response_type": {"code"},
		"code_challenge": {testChallenge(strings.Repeat("a", 43))}, "code_challenge_method": {"S256"}}
	if resp, body := authorize(t, e, http.MethodGet, params, cookie); resp.StatusCode != http.StatusOK {
		t.Errorf("consent for a known client: %d %s", resp.StatusCode, body)
	}
}
