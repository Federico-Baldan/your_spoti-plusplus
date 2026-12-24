package oauth_test

// What the server refuses or limits beyond the hand-written one it replaced
// (flow_test.go holds what both do).

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestRefreshResourceIsChecked(t *testing.T) {
	a := newApp(t)
	c, first := a.grant(a.admin)
	form := refreshForm(first.refresh)
	form.Set("resource", "https://other.example/mcp")
	a.refused("refresh for another resource", a.token(c, form), "invalid_target")
	// the refusal did not use the refresh token up
	form = refreshForm(first.refresh)
	form.Set("resource", a.base+"/mcp")
	a.works("refresh for this resource", a.issued(a.token(c, form)).access)
}

func TestUnknownScopeIsRefused(t *testing.T) {
	a := newApp(t)
	c, cookie := a.newClient(""), a.session(a.admin)
	for _, scope := range []string{"admin", "mcp admin"} {
		_, challenge := newPKCE()
		params := a.authzParams(c, challenge)
		params.Set("scope", scope)
		a.noCode("scope "+scope, a.authorizePage(params, cookie))
	}
}

func TestNoRegistrationManagement(t *testing.T) {
	a := newApp(t)
	r := a.register(map[string]any{"redirect_uris": []string{clientRedirect}, "token_endpoint_auth_method": "client_secret_post"})
	m := r.json()
	if r.status != http.StatusCreated || m["client_id"] == nil {
		t.Fatalf("register: %d %s", r.status, r.body)
	}
	for _, field := range []string{"registration_access_token", "registration_client_uri"} {
		if _, ok := m[field]; ok {
			t.Errorf("%s in %s", field, r.body)
		}
	}
}

// Rotation does not push the end of a connection further away.
func TestConnectionLifetimeIsAbsolute(t *testing.T) {
	a := newApp(t)
	c, current := a.grant(a.admin)
	newest := func() (expires time.Time) {
		t.Helper()
		if err := a.pool.QueryRow(context.Background(),
			`SELECT expires_at FROM oauth_tokens WHERE kind = 'refresh' AND used_at IS NULL`).Scan(&expires); err != nil {
			t.Fatal(err)
		}
		return expires
	}
	first := newest()
	if d := time.Until(first); d < 179*24*time.Hour || d > 180*24*time.Hour+time.Minute {
		t.Fatalf("the first refresh token lasts %v, want 180 days", d)
	}
	time.Sleep(1100 * time.Millisecond)
	current = a.issued(a.token(c, refreshForm(current.refresh)))
	if later := newest(); later.After(first.Add(500 * time.Millisecond)) {
		t.Errorf("rotation moved the end from %v to %v", first, later)
	}
}

func TestCodeChallengeIsUsedOnce(t *testing.T) {
	a := newApp(t)
	c, cookie := a.newClient(""), a.session(a.admin)
	verifier, challenge := newPKCE()
	params := a.authzParams(c, challenge)
	code := a.approve(params, cookie).Query().Get("code")
	a.issued(a.token(c, codeForm(c, code, verifier)))

	form := a.consentForm(params, cookie)
	form.Set("action", "allow")
	a.noCode("same code challenge again", a.form("/oauth/authorize", form, cookie, nil))
}

// A confidential client authenticates the way it registered.
func TestRegisteredAuthenticationMethod(t *testing.T) {
	a := newApp(t)
	cookie := a.session(a.admin)
	for method, other := range map[string]string{"client_secret_basic": "client_secret_post", "client_secret_post": "client_secret_basic"} {
		c := a.newClient(method)
		code, verifier := a.code(c, cookie)
		wrong := c
		wrong.method = other
		a.refused(method+" client using "+other, a.token(wrong, codeForm(c, code, verifier)), "invalid_client")
		a.issued(a.token(c, codeForm(c, code, verifier)))
	}
}

func TestAccessTokenForAnotherResource(t *testing.T) {
	a := newApp(t)
	_, got := a.grant(a.admin)
	a.works("before", got.access)
	a.exec(`UPDATE oauth_tokens SET request = jsonb_set(request, '{granted_resource}', '["https://other.example/mcp"]') WHERE kind = 'access'`)
	a.rejected("token for another resource", got.access)
}

// Nothing a client names in a request or registration is fetched.
func TestNamedURLsAreNotFetched(t *testing.T) {
	var fetched atomic.Int32
	outside := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { fetched.Add(1) }))
	defer outside.Close()

	a := newApp(t)
	r := a.register(map[string]any{"redirect_uris": []string{clientRedirect}, "jwks_uri": outside.URL + "/jwks",
		"logo_uri": outside.URL + "/logo", "sector_identifier_uri": outside.URL + "/sector",
		"request_uris": []string{outside.URL + "/request"}, "backchannel_logout_uri": outside.URL + "/logout"})
	id, _ := r.json()["client_id"].(string)
	if r.status != http.StatusCreated || id == "" {
		t.Fatalf("register: %d %s", r.status, r.body)
	}
	c, cookie := client{id: id, redirect: clientRedirect, method: "none"}, a.session(a.admin)
	for _, parameter := range []string{"request_uri", "request"} {
		_, challenge := newPKCE()
		params := a.authzParams(c, challenge)
		params.Set(parameter, outside.URL+"/request")
		a.noCode(parameter, a.authorizePage(params, cookie))
	}
	if n := fetched.Load(); n != 0 {
		t.Errorf("%d requests to a URL named by the client", n)
	}
}

// The one thing that is more lenient than before: a native app listens on a
// port it only knows when it runs, so for a public client with an http loopback
// redirect URI the port may differ (RFC 8252 section 7.3, a MUST).
func TestLoopbackPortMayDiffer(t *testing.T) {
	a := newApp(t)
	cookie := a.session(a.admin)
	c := a.newClient("", "http://127.0.0.1:1111/cb")
	verifier, challenge := newPKCE()
	params := a.authzParams(c, challenge)
	params.Set("redirect_uri", "http://127.0.0.1:2222/cb")
	loc := a.approve(params, cookie)
	if loc.Host != "127.0.0.1:2222" || loc.Query().Get("code") == "" {
		t.Fatalf("redirect: %s", loc)
	}
	moved := c
	moved.redirect = "http://127.0.0.1:2222/cb"
	a.issued(a.token(moved, codeForm(moved, loc.Query().Get("code"), verifier)))

	confidential := a.newClient("client_secret_post", "http://127.0.0.1:1111/cb")
	for what, p := range map[string]struct {
		client   client
		redirect string
	}{
		"other path":          {c, "http://127.0.0.1:2222/other"},
		"other loopback host": {c, "http://localhost:1111/cb"},
		"not loopback":        {c, "http://10.0.0.1:1111/cb"},
		"confidential client": {confidential, "http://127.0.0.1:2222/cb"},
	} {
		_, challenge := newPKCE()
		params := a.authzParams(p.client, challenge)
		params.Set("redirect_uri", p.redirect)
		a.noCode(what, a.authorizePage(params, cookie))
	}
}
