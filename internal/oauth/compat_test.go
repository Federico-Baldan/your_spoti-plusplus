package oauth_test

// Requests real clients send besides the usual ones, and storage failures in
// the middle of a token request.

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Scope and resource are optional, also for the refresh that follows.
func TestWithoutScopeAndResource(t *testing.T) {
	a := newApp(t)
	cookie := a.session(a.admin)
	c := a.newClient("")
	for what, atToken := range map[string]bool{"no resource at all": false, "resource at the token endpoint only": true} {
		verifier, challenge := newPKCE()
		params := a.authzParams(c, challenge)
		params.Del("scope")
		params.Del("resource")
		code := a.approve(params, cookie).Query().Get("code")
		form := codeForm(c, code, verifier)
		if atToken {
			form.Set("resource", a.base+"/mcp")
		}
		got := a.issued(a.token(c, form))
		a.works(what, got.access)
		form = refreshForm(got.refresh)
		if atToken {
			form.Set("resource", a.base+"/mcp")
		}
		a.works(what+", refreshed", a.issued(a.token(c, form)).access)
	}
}

func TestOptionalAuthorizeParameters(t *testing.T) {
	a := newApp(t)
	cookie := a.session(a.admin)
	c := a.newClient("")
	for name, value := range map[string]string{"response_mode": "query", "prompt": "consent", "something_else": "1", "nonce": "abc"} {
		verifier, challenge := newPKCE()
		params := a.authzParams(c, challenge)
		params.Set(name, value)
		r := a.authorizePage(params, cookie)
		if r.status != http.StatusOK {
			t.Errorf("%s=%s: %d %s", name, value, r.status, r.body)
			continue
		}
		loc := a.approve(params, cookie)
		a.issued(a.token(c, codeForm(c, loc.Query().Get("code"), verifier)))
	}
}

// Only the query response mode is offered.
func TestOtherResponseModesAreRefused(t *testing.T) {
	a := newApp(t)
	cookie := a.session(a.admin)
	c := a.newClient("")
	for _, mode := range []string{"fragment", "form_post", "jwt", "query.jwt"} {
		_, challenge := newPKCE()
		params := a.authzParams(c, challenge)
		params.Set("response_mode", mode)
		a.noCode("response_mode "+mode, a.authorizePage(params, cookie))
	}
}

func TestRegistrationAsClientsSendIt(t *testing.T) {
	a := newApp(t)
	r := a.do(http.MethodPost, "/oauth/register", "application/json; charset=utf-8",
		`{"redirect_uris":["https://client.example/cb"],"scope":"mcp offline_access","application_type":"native","software_id":"x"}`, nil, nil)
	if r.status != http.StatusCreated || r.json()["scope"] != "mcp" {
		t.Errorf("register: %d %s", r.status, r.body)
	}
}

// A token request that fails in the middle changes nothing: the code or refresh
// token still works, and no half of a connection stays behind.
func TestFailedTokenRequestChangesNothing(t *testing.T) {
	a := newApp(t)
	a.exec(`CREATE FUNCTION refuse_refresh() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN IF NEW.kind = 'refresh' THEN RAISE EXCEPTION 'broken for the test'; END IF; RETURN NEW; END $$`)
	break_ := func() {
		a.exec(`CREATE TRIGGER refuse_refresh BEFORE INSERT ON oauth_tokens FOR EACH ROW EXECUTE FUNCTION refuse_refresh()`)
	}
	repair := func() { a.exec(`DROP TRIGGER refuse_refresh ON oauth_tokens`) }
	rows := func() (n int) {
		t.Helper()
		if err := a.pool.QueryRow(context.Background(),
			`SELECT (SELECT count(*) FROM oauth_grants) + (SELECT count(*) FROM oauth_tokens)`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	failed := func(what string, r response) {
		t.Helper()
		if r.status < 500 || r.json()["access_token"] != nil {
			t.Errorf("%s: %d %s, want a server error", what, r.status, r.body)
		}
	}
	c := a.newClient("")
	code, verifier := a.code(c, a.session(a.admin))

	break_()
	failed("code exchange", a.token(c, codeForm(c, code, verifier)))
	if n := rows(); n != 0 {
		t.Errorf("%d rows of grants and tokens after the failed exchange", n)
	}
	repair()
	first := a.issued(a.token(c, codeForm(c, code, verifier)))

	break_()
	failed("refresh", a.token(c, refreshForm(first.refresh)))
	a.works("the access token after the failed refresh", first.access)
	repair()
	a.works("the refresh token after the failed refresh", a.issued(a.token(c, refreshForm(first.refresh))).access)
}

// The error page is ours: a link must not be able to put text on it.
func TestErrorPageDoesNotRepeatTheResource(t *testing.T) {
	a := newApp(t)
	c := a.newClient("")
	_, challenge := newPKCE()
	params := a.authzParams(c, challenge)
	params.Set("resource", "https://attacker.example/call-this-number")
	r := a.authorizePage(params, a.session(a.admin))
	a.noCode("unknown resource", r)
	if strings.Contains(r.body, "call-this-number") {
		t.Errorf("the page repeats the value: %s", r.body)
	}
}

// Clients ask for these standard scopes without depending on them. They are
// ignored (RFC 6749 section 3.3): the grant is for mcp and says so.
func TestStandardScopesAreIgnored(t *testing.T) {
	a := newApp(t)
	cookie := a.session(a.admin)
	c := a.newClient("")
	for _, scope := range []string{"mcp offline_access", "offline_access", "openid profile email", "openid mcp offline_access"} {
		verifier, challenge := newPKCE()
		params := a.authzParams(c, challenge)
		params.Set("scope", scope)
		code := a.approve(params, cookie).Query().Get("code")
		form := codeForm(c, code, verifier)
		form.Set("scope", scope)
		got := a.issued(a.token(c, form)) // issued checks that the scope is "mcp"
		a.works(scope, got.access)
		form = refreshForm(got.refresh)
		form.Set("scope", scope)
		a.works(scope+", refreshed", a.issued(a.token(c, form)).access)
	}
	var other int
	if err := a.pool.QueryRow(context.Background(), `SELECT count(*) FROM oauth_grants WHERE scope <> 'mcp'`).Scan(&other); err != nil || other != 0 {
		t.Errorf("%d grants for more than mcp, %v", other, err)
	}

	// Anything else is still refused, also next to an ignored scope.
	_, got := a.grant(a.admin)
	for _, scope := range []string{"admin", "mcp offline_access admin", "openid admin"} {
		_, challenge := newPKCE()
		params := a.authzParams(c, challenge)
		params.Set("scope", scope)
		a.noCode("scope "+scope, a.authorizePage(params, cookie))
		form := refreshForm(got.refresh)
		form.Set("scope", scope)
		a.refused("refresh with scope "+scope, a.token(c, form))
	}
}

// Refresh tokens come anyway, so offline_access is not offered as a scope.
func TestOnlyMCPIsAdvertised(t *testing.T) {
	a := newApp(t)
	for _, path := range []string{"/.well-known/oauth-authorization-server", "/.well-known/openid-configuration",
		"/.well-known/oauth-protected-resource/mcp"} {
		r := a.do(http.MethodGet, path, "", "", nil, nil)
		if got := fmt.Sprint(r.json()["scopes_supported"]); got != "[mcp]" {
			t.Errorf("%s: scopes_supported %s", path, got)
		}
	}
	if h := a.mcpStatus("").header.Get("WWW-Authenticate"); strings.Contains(h, "offline_access") {
		t.Errorf("challenge: %q", h)
	}
}

// Anybody can post to the token endpoint, so a body that cannot be read is the
// client's mistake and must not fill the error log.
func TestUnreadableTokenRequestIsNotAServerError(t *testing.T) {
	a := newApp(t)
	for name, body := range map[string]string{"malformed": "grant_type=%zz", "oversized": "scope=" + strings.Repeat("a", 1<<20)} {
		r := a.do(http.MethodPost, "/oauth/token", "application/x-www-form-urlencoded", body, nil, nil)
		if r.status != http.StatusBadRequest || r.json()["error"] != "invalid_request" {
			t.Errorf("%s: %d %.200s", name, r.status, r.body)
		}
	}
	if a.errors.Len() != 0 {
		t.Errorf("logged as errors: %.300s", a.errors.String())
	}
}
