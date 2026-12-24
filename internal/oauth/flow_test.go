package oauth_test

// Black-box tests of the authorization server: what an MCP client and the
// person approving it can do over HTTP, plus the few SQL statements that stand
// in for time passing or for an admin changing accounts.

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	mcpauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/httpapi"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/oauth"
)

const clientRedirect = "https://client.example/cb"

type app struct {
	t       *testing.T
	base    string
	cfg     *config.Config
	pool    *pgxpool.Pool
	authSvc *auth.Service
	srv     *oauth.Server
	http    *http.Client // does not follow redirects
	admin   *db.User
	errors  *bytes.Buffer // what was logged at Error level
}

func newApp(t *testing.T, options ...func(*config.Config)) *app {
	t.Helper()
	pool := dbtest.New(t)
	logged := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(logged, &slog.HandlerOptions{Level: slog.LevelError}))
	mux := http.NewServeMux()
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	cfg := &config.Config{BaseURL: ts.URL, SessionKey: strings.Repeat("k", 40), DefaultTimezone: "UTC"}
	for _, o := range options {
		o(cfg)
	}
	authSvc := auth.New(cfg, pool, nil, log)
	srv := oauth.New(cfg, pool, authSvc, log)
	srv.Register(mux)
	srv.RegisterAPI(&httpapi.Router{Mux: mux, Auth: authSvc, Pool: pool, Log: log})

	tools := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	mcp.AddTool(tools, &mcp.Tool{Name: "whoami", Description: "the authorized user"},
		func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: req.Extra.TokenInfo.UserID}}}, nil, nil
		})
	mux.Handle("/mcp", srv.Protect(mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		id := auth.FromContext(r.Context())
		if id == nil || id.User == nil || !id.User.Admin {
			return nil // Protect must have refused this request
		}
		return tools
	}, &mcp.StreamableHTTPOptions{Stateless: true})))

	a := &app{t: t, errors: logged, base: ts.URL, cfg: cfg, pool: pool, authSvc: authSvc, srv: srv,
		http: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	a.admin = a.addUser("admin", true)
	return a
}

func (a *app) addUser(name string, admin bool) *db.User {
	a.t.Helper()
	u := &db.User{ID: db.NewID(), SpotifyID: "sp_" + name, Username: name, Admin: admin, Settings: db.DefaultSettings()}
	if err := db.InsertUser(context.Background(), a.pool, u); err != nil {
		a.t.Fatal(err)
	}
	return u
}

func (a *app) session(u *db.User) *http.Cookie {
	a.t.Helper()
	rec := httptest.NewRecorder()
	if err := a.authSvc.CreateSession(context.Background(), rec, u.ID); err != nil {
		a.t.Fatal(err)
	}
	return rec.Result().Cookies()[0]
}

func (a *app) exec(query string, args ...any) {
	a.t.Helper()
	if _, err := a.pool.Exec(context.Background(), query, args...); err != nil {
		a.t.Fatal(err)
	}
}

func (a *app) expireCodes() {
	a.exec(`UPDATE oauth_codes SET expires_at = now() - interval '1 minute'`)
}

func (a *app) expireTokens(kind string) {
	a.exec(`UPDATE oauth_tokens SET expires_at = now() - interval '1 minute' WHERE kind = $1`, kind)
}

type response struct {
	status int
	header http.Header
	body   string
}

func (r response) json() map[string]any {
	var m map[string]any
	_ = json.Unmarshal([]byte(r.body), &m)
	return m
}

func (a *app) do(method, path, contentType, body string, cookie *http.Cookie, hdr map[string]string) response {
	a.t.Helper()
	if !strings.HasPrefix(path, "http") {
		path = a.base + path
	}
	req, err := http.NewRequest(method, path, strings.NewReader(body))
	if err != nil {
		a.t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := a.http.Do(req)
	if err != nil {
		a.t.Error(err)
		return response{header: http.Header{}}
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return response{resp.StatusCode, resp.Header, string(b)}
}

func (a *app) form(path string, form url.Values, cookie *http.Cookie, hdr map[string]string) response {
	a.t.Helper()
	return a.do(http.MethodPost, path, "application/x-www-form-urlencoded", form.Encode(), cookie, hdr)
}

type client struct {
	id, secret, redirect, method string
}

// register does dynamic client registration with exactly the given metadata.
func (a *app) register(metadata map[string]any) response {
	a.t.Helper()
	b, err := json.Marshal(metadata)
	if err != nil {
		a.t.Fatal(err)
	}
	return a.do(http.MethodPost, "/oauth/register", "application/json", string(b), nil, nil)
}

func (a *app) newClient(method string, redirects ...string) client {
	a.t.Helper()
	if len(redirects) == 0 {
		redirects = []string{clientRedirect}
	}
	md := map[string]any{"client_name": "Test Client", "redirect_uris": redirects}
	if method != "" {
		md["token_endpoint_auth_method"] = method
	}
	r := a.register(md)
	m := r.json()
	if r.status != http.StatusCreated {
		a.t.Fatalf("register: %d %s", r.status, r.body)
	}
	c := client{redirect: redirects[0], method: method}
	c.id, _ = m["client_id"].(string)
	c.secret, _ = m["client_secret"].(string)
	if c.method == "" {
		c.method = "none"
	}
	if c.id == "" || (c.method == "none") != (c.secret == "") || m["token_endpoint_auth_method"] != c.method {
		a.t.Fatalf("registration response: %s", r.body)
	}
	return c
}

func newPKCE() (verifier, challenge string) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	verifier = base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

func (a *app) authzParams(c client, challenge string) url.Values {
	return url.Values{
		"response_type": {"code"}, "client_id": {c.id}, "redirect_uri": {c.redirect},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"}, "state": {"st4te"},
		"scope": {"mcp"}, "resource": {a.base + "/mcp"},
	}
}

func (a *app) authorizePage(params url.Values, cookie *http.Cookie) response {
	a.t.Helper()
	return a.do(http.MethodGet, "/oauth/authorize?"+params.Encode(), "", "", cookie, nil)
}

var hiddenRe = regexp.MustCompile(`<input type="hidden" name="([^"]*)" value="([^"]*)">`)

// consentForm returns what a browser would send from the consent page.
func (a *app) consentForm(params url.Values, cookie *http.Cookie) url.Values {
	a.t.Helper()
	r := a.authorizePage(params, cookie)
	if r.status != http.StatusOK {
		a.t.Fatalf("consent page: %d %s", r.status, r.body)
	}
	form := url.Values{}
	for _, m := range hiddenRe.FindAllStringSubmatch(r.body, -1) {
		form.Add(html.UnescapeString(m[1]), html.UnescapeString(m[2]))
	}
	if form.Get("csrf") == "" {
		a.t.Fatalf("no form on the consent page: %s", r.body)
	}
	return form
}

// approve allows the request on the consent page and returns the redirect.
func (a *app) approve(params url.Values, cookie *http.Cookie) *url.URL {
	a.t.Helper()
	form := a.consentForm(params, cookie)
	form.Set("action", "allow")
	r := a.form("/oauth/authorize", form, cookie, nil)
	loc, err := url.Parse(r.header.Get("Location"))
	if r.status != http.StatusSeeOther || err != nil {
		a.t.Fatalf("consent post: %d %q %s", r.status, r.header.Get("Location"), r.body)
	}
	return loc
}

// code runs consent and returns the authorization code and its verifier.
func (a *app) code(c client, cookie *http.Cookie) (code, verifier string) {
	a.t.Helper()
	verifier, challenge := newPKCE()
	loc := a.approve(a.authzParams(c, challenge), cookie)
	q := loc.Query()
	if !strings.HasPrefix(loc.String(), c.redirect+"?") || q.Get("code") == "" || q.Get("state") != "st4te" || q.Get("iss") != a.base {
		a.t.Fatalf("redirect: %s", loc)
	}
	return q.Get("code"), verifier
}

// token calls the token endpoint authenticated as c.
func (a *app) token(c client, form url.Values) response {
	a.t.Helper()
	hdr := map[string]string{}
	switch c.method {
	case "client_secret_basic":
		hdr["Authorization"] = "Basic " + base64.StdEncoding.EncodeToString([]byte(url.QueryEscape(c.id)+":"+url.QueryEscape(c.secret)))
	case "client_secret_post":
		form.Set("client_id", c.id)
		form.Set("client_secret", c.secret)
	default:
		form.Set("client_id", c.id)
	}
	return a.form("/oauth/token", form, nil, hdr)
}

func codeForm(c client, code, verifier string) url.Values {
	return url.Values{"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier}, "redirect_uri": {c.redirect}}
}

func refreshForm(refresh string) url.Values {
	return url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}
}

type tokens struct{ access, refresh string }

func (a *app) issued(r response) tokens {
	a.t.Helper()
	m := r.json()
	access, _ := m["access_token"].(string)
	refresh, _ := m["refresh_token"].(string)
	tokenType, _ := m["token_type"].(string)
	expiresIn, _ := m["expires_in"].(float64)
	if r.status != http.StatusOK || access == "" || refresh == "" || !strings.EqualFold(tokenType, "bearer") ||
		m["scope"] != "mcp" || expiresIn < 3500 || expiresIn > 3600 || r.header.Get("Cache-Control") != "no-store" {
		a.t.Fatalf("token response: %d %s %v", r.status, r.body, r.header)
	}
	return tokens{access, refresh}
}

// grant connects a new public client for the user and returns its tokens.
func (a *app) grant(u *db.User) (client, tokens) {
	a.t.Helper()
	c := a.newClient("")
	code, verifier := a.code(c, a.session(u))
	return c, a.issued(a.token(c, codeForm(c, code, verifier)))
}

// refused checks that a token request failed with one of the errors.
func (a *app) refused(what string, r response, errs ...string) {
	a.t.Helper()
	m := r.json()
	got, _ := m["error"].(string)
	ok := r.status >= 400 && r.status < 500 && m["access_token"] == nil && m["refresh_token"] == nil
	if ok && len(errs) > 0 {
		ok = false
		for _, e := range errs {
			ok = ok || got == e
		}
	}
	if !ok {
		a.t.Errorf("%s: %d %s, want %v", what, r.status, r.body, errs)
	}
}

// mcpStatus sends an MCP initialize request with the bearer token.
func (a *app) mcpStatus(token string) response {
	a.t.Helper()
	hdr := map[string]string{"Accept": "application/json, text/event-stream"}
	if token != "" {
		hdr["Authorization"] = "Bearer " + token
	}
	return a.do(http.MethodPost, "/mcp", "application/json",
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`, nil, hdr)
}

func (a *app) works(what, access string) {
	a.t.Helper()
	if r := a.mcpStatus(access); r.status != http.StatusOK {
		a.t.Errorf("%s: %d %s, want 200", what, r.status, r.body)
	}
}

func (a *app) rejected(what, access string) {
	a.t.Helper()
	r := a.mcpStatus(access)
	if r.status != http.StatusUnauthorized || !strings.Contains(r.header.Get("WWW-Authenticate"), "resource_metadata=") {
		a.t.Errorf("%s: %d %q %s, want 401", what, r.status, r.header.Get("WWW-Authenticate"), r.body)
	}
}

// noCode checks that the authorization endpoint neither shows a consent form
// nor sends a code anywhere.
func (a *app) noCode(what string, r response) {
	a.t.Helper()
	if strings.Contains(r.body, `name="csrf"`) {
		a.t.Errorf("%s: consent form shown", what)
	}
	if loc := r.header.Get("Location"); loc != "" {
		u, err := url.Parse(loc)
		if err != nil || u.Query().Get("code") != "" || u.Query().Get("error") == "" {
			a.t.Errorf("%s: redirected to %q", what, loc)
		}
		return
	}
	if r.status < 400 || r.status > 499 {
		a.t.Errorf("%s: %d %s", what, r.status, r.body)
	}
}

type connection struct {
	ID           string     `json:"id"`
	ClientName   string     `json:"clientName"`
	RedirectHost string     `json:"redirectHost"`
	CreatedAt    time.Time  `json:"createdAt"`
	LastUsedAt   *time.Time `json:"lastUsedAt"`
}

func (a *app) connections(cookie *http.Cookie) []connection {
	a.t.Helper()
	r := a.do(http.MethodGet, "/api/mcp/connections", "", "", cookie, nil)
	var list []connection
	if r.status != http.StatusOK || json.Unmarshal([]byte(r.body), &list) != nil {
		a.t.Fatalf("connections: %d %s", r.status, r.body)
	}
	return list
}

// ---------- discovery ----------

func TestDiscovery(t *testing.T) {
	a := newApp(t)
	for _, path := range []string{"/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-protected-resource"} {
		r := a.do(http.MethodGet, path, "", "", nil, nil)
		m := r.json()
		servers, _ := m["authorization_servers"].([]any)
		scopes, _ := m["scopes_supported"].([]any)
		if r.status != http.StatusOK || m["resource"] != a.base+"/mcp" || len(servers) != 1 || servers[0] != a.base ||
			len(scopes) != 1 || scopes[0] != "mcp" {
			t.Errorf("%s: %d %s", path, r.status, r.body)
		}
	}
	for _, path := range []string{"/.well-known/oauth-authorization-server", "/.well-known/oauth-authorization-server/mcp",
		"/.well-known/openid-configuration", "/.well-known/openid-configuration/mcp", "/mcp/.well-known/openid-configuration",
		"/mcp/.well-known/oauth-authorization-server"} {
		r := a.do(http.MethodGet, path, "", "", nil, nil)
		m := r.json()
		for key, want := range map[string]any{
			"issuer":                 a.base,
			"authorization_endpoint": a.base + "/oauth/authorize",
			"token_endpoint":         a.base + "/oauth/token",
			"registration_endpoint":  a.base + "/oauth/register",
			"revocation_endpoint":    a.base + "/oauth/revoke",
			"authorization_response_iss_parameter_supported": true,
		} {
			if m[key] != want {
				t.Errorf("%s %s = %v, want %v", path, key, m[key], want)
			}
		}
		for key, want := range map[string]string{
			"code_challenge_methods_supported":           "S256",
			"response_types_supported":                   "code",
			"scopes_supported":                           "mcp",
			"grant_types_supported":                      "authorization_code refresh_token",
			"token_endpoint_auth_methods_supported":      "client_secret_basic client_secret_post none",
			"revocation_endpoint_auth_methods_supported": "client_secret_basic client_secret_post none",
		} {
			if got := joinSorted(m[key]); got != want {
				t.Errorf("%s %s = %q, want %q", path, key, got, want)
			}
		}
		if r.header.Get("Access-Control-Allow-Origin") != "*" {
			t.Errorf("%s: no CORS header", path)
		}
	}
	r := a.mcpStatus("")
	if h := r.header.Get("WWW-Authenticate"); r.status != http.StatusUnauthorized ||
		!strings.Contains(h, `resource_metadata="`+a.base+`/.well-known/oauth-protected-resource/mcp"`) || !strings.Contains(h, "mcp") {
		t.Errorf("unauthenticated /mcp: %d %q", r.status, h)
	}
	for _, path := range []string{"/oauth/token", "/oauth/register", "/oauth/revoke", "/mcp"} {
		r := a.do(http.MethodOptions, path, "", "", nil, map[string]string{"Origin": "https://x.example",
			"Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": "authorization,content-type"})
		if r.status != http.StatusNoContent || r.header.Get("Access-Control-Allow-Origin") != "*" {
			t.Errorf("preflight %s: %d %v", path, r.status, r.header)
		}
	}
	// The authorization endpoint is for the browser of the person, not for scripts.
	r = a.do(http.MethodGet, "/oauth/authorize", "", "", nil, map[string]string{"Origin": "https://x.example"})
	if r.header.Get("Access-Control-Allow-Origin") != "" {
		t.Error("CORS on the authorization endpoint")
	}
}

func joinSorted(v any) string {
	list, _ := v.([]any)
	var out []string
	for _, x := range list {
		s, _ := x.(string)
		out = append(out, s)
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

// ---------- the flow ----------

func TestFlowPublicClient(t *testing.T) {
	a := newApp(t)
	c := a.newClient("")
	verifier, challenge := newPKCE()
	params := a.authzParams(c, challenge)

	// Without a session the browser is sent to the login and back.
	r := a.authorizePage(params, nil)
	if r.status != http.StatusFound || !strings.HasPrefix(r.header.Get("Location"), "/api/oauth/spotify?next=") ||
		!strings.Contains(r.header.Get("Location"), url.QueryEscape("/oauth/authorize?")) {
		t.Fatalf("login redirect: %d %q", r.status, r.header.Get("Location"))
	}

	cookie := a.session(a.admin)
	r = a.authorizePage(params, cookie)
	for _, want := range []string{"Test Client", "client.example", "admin", "Allow", "Deny"} {
		if !strings.Contains(r.body, want) {
			t.Fatalf("consent page misses %q: %s", want, r.body)
		}
	}
	if csp := r.header.Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") ||
		r.header.Get("X-Frame-Options") != "DENY" || r.header.Get("Cache-Control") != "no-store" {
		t.Errorf("consent page headers: %v", r.header)
	}
	if len(a.connections(cookie)) != 0 {
		t.Error("connection before the code was redeemed")
	}

	q := a.approve(params, cookie).Query()
	tk := a.issued(a.token(c, codeForm(c, q.Get("code"), verifier)))
	a.works("access token", tk.access)
	if got := a.whoami(tk.access); got != a.admin.ID {
		t.Errorf("whoami = %q, want %q", got, a.admin.ID)
	}

	list := a.connections(cookie)
	if len(list) != 1 || list[0].ClientName != "Test Client" || list[0].RedirectHost != "client.example" || list[0].LastUsedAt == nil {
		t.Fatalf("connections: %+v", list)
	}

	// Rotation: a new pair, the new one works.
	second := a.issued(a.token(c, refreshForm(tk.refresh)))
	if second.access == tk.access || second.refresh == tk.refresh {
		t.Fatal("tokens not rotated")
	}
	a.works("rotated access token", second.access)
	third := a.issued(a.token(c, refreshForm(second.refresh)))
	a.works("third access token", third.access)
	if len(a.connections(cookie)) != 1 {
		t.Error("rotation changed the number of connections")
	}
}

func TestDenyConsent(t *testing.T) {
	a := newApp(t)
	c := a.newClient("")
	cookie := a.session(a.admin)
	_, challenge := newPKCE()
	form := a.consentForm(a.authzParams(c, challenge), cookie)
	form.Set("action", "deny")
	r := a.form("/oauth/authorize", form, cookie, nil)
	loc, err := url.Parse(r.header.Get("Location"))
	if err != nil || r.status != http.StatusSeeOther || !strings.HasPrefix(loc.String(), c.redirect+"?") {
		t.Fatalf("deny: %d %q", r.status, r.header.Get("Location"))
	}
	if q := loc.Query(); q.Get("error") != "access_denied" || q.Get("code") != "" || q.Get("state") != "st4te" || q.Get("iss") != a.base {
		t.Errorf("deny: %v", q)
	}
}

func TestFlowConfidentialClients(t *testing.T) {
	a := newApp(t)
	cookie := a.session(a.admin)
	for _, method := range []string{"client_secret_basic", "client_secret_post"} {
		t.Run(method, func(t *testing.T) {
			a.t = t
			c := a.newClient(method)
			code, verifier := a.code(c, cookie)

			wrong := c
			wrong.secret = "wrong" + c.secret
			a.refused("wrong secret", a.token(wrong, codeForm(c, code, verifier)), "invalid_client")
			public := c
			public.method = "none"
			a.refused("no secret", a.token(public, codeForm(c, code, verifier)), "invalid_client")

			tk := a.issued(a.token(c, codeForm(c, code, verifier)))
			a.works("access token", tk.access)
			a.refused("refresh without secret", a.token(public, refreshForm(tk.refresh)), "invalid_client")
			a.issued(a.token(c, refreshForm(tk.refresh)))
		})
	}
}

// Native clients listen on loopback, over plain HTTP and on any host name of
// it, whether or not they say how they registered.
func TestFlowLoopbackClients(t *testing.T) {
	a := newApp(t)
	cookie := a.session(a.admin)
	for _, redirect := range []string{"http://localhost:6274/oauth/callback", "http://127.0.0.1:33418/callback", "http://[::1]:8080/cb"} {
		for _, method := range []string{"none", "client_secret_post"} {
			c := a.newClient(method, redirect, "https://client.example/cb")
			code, verifier := a.code(c, cookie)
			a.issued(a.token(c, codeForm(c, code, verifier)))
		}
	}
}

// ---------- attacks ----------

func TestCodeReuse(t *testing.T) {
	a := newApp(t)
	cookie := a.session(a.admin)
	c := a.newClient("")
	code, verifier := a.code(c, cookie)
	tk := a.issued(a.token(c, codeForm(c, code, verifier)))
	a.refused("second redemption", a.token(c, codeForm(c, code, verifier)), "invalid_grant")
	// The code leaked: everything issued from it is revoked.
	a.rejected("access token of a replayed code", tk.access)
	a.refused("refresh token of a replayed code", a.token(c, refreshForm(tk.refresh)), "invalid_grant")
	if n := len(a.connections(cookie)); n != 0 {
		t.Errorf("%d connections after a replay", n)
	}
}

func TestRefreshReuse(t *testing.T) {
	a := newApp(t)
	c, first := a.grant(a.admin)
	_, other := a.grant(a.admin)
	second := a.issued(a.token(c, refreshForm(first.refresh)))
	a.refused("rotated refresh token", a.token(c, refreshForm(first.refresh)), "invalid_grant")
	a.rejected("access token after refresh reuse", second.access)
	a.refused("newest refresh token after reuse", a.token(c, refreshForm(second.refresh)), "invalid_grant")
	a.works("the other connection", other.access)
}

// Of requests racing for one code or one refresh token at most one wins.
func TestParallelRedemption(t *testing.T) {
	a := newApp(t)
	c := a.newClient("")
	race := func(form func() url.Values) (won int) {
		var wg sync.WaitGroup
		results := make(chan response, 12)
		for range cap(results) {
			f := form()
			wg.Go(func() { results <- a.token(c, f) })
		}
		wg.Wait()
		close(results)
		for r := range results {
			if r.status == http.StatusOK {
				won++
			} else if r.status >= 500 {
				t.Errorf("server error: %d %s", r.status, r.body)
			}
		}
		return won
	}
	for range 5 {
		code, verifier := a.code(c, a.session(a.admin))
		if n := race(func() url.Values { return codeForm(c, code, verifier) }); n > 1 {
			t.Fatalf("%d redemptions of one code", n)
		}
		code, verifier = a.code(c, a.session(a.admin))
		tk := a.issued(a.token(c, codeForm(c, code, verifier)))
		if n := race(func() url.Values { return refreshForm(tk.refresh) }); n > 1 {
			t.Fatalf("%d rotations of one refresh token", n)
		}
	}
}

func TestPKCE(t *testing.T) {
	a := newApp(t)
	cookie := a.session(a.admin)
	c := a.newClient("")

	verifier, challenge := newPKCE()
	for what, change := range map[string]func(url.Values){
		"no challenge":            func(v url.Values) { v.Del("code_challenge"); v.Del("code_challenge_method") },
		"plain":                   func(v url.Values) { v.Set("code_challenge_method", "plain"); v.Set("code_challenge", verifier) },
		"method missing is plain": func(v url.Values) { v.Del("code_challenge_method") },
		"short challenge":         func(v url.Values) { v.Set("code_challenge", "short") },
		"unknown method":          func(v url.Values) { v.Set("code_challenge_method", "S512") },
	} {
		p := a.authzParams(c, challenge)
		change(p)
		a.noCode(what, a.authorizePage(p, cookie))
	}

	code, verifier := a.code(c, cookie)
	other, _ := newPKCE()
	a.refused("wrong verifier", a.token(c, codeForm(c, code, other)), "invalid_grant")
	a.refused("no verifier", a.token(c, codeForm(c, code, "")), "invalid_grant", "invalid_request")
	sum := sha256.Sum256([]byte(verifier))
	a.refused("challenge sent as verifier", a.token(c, codeForm(c, code, base64.RawURLEncoding.EncodeToString(sum[:]))), "invalid_grant")
	// A wrong guess does not burn the code of the legitimate client.
	a.issued(a.token(c, codeForm(c, code, verifier)))
}

func TestRedirectURIIsExact(t *testing.T) {
	a := newApp(t)
	cookie := a.session(a.admin)
	c := a.newClient("", clientRedirect, "https://client.example/other")
	_, challenge := newPKCE()
	for _, uri := range []string{"https://evil.example/cb", clientRedirect + "/x", clientRedirect + "?x=1", "https://client.example:8443/cb",
		"http://client.example/cb", "https://client.example/CB", "https://client.example.evil.example/cb"} {
		p := a.authzParams(c, challenge)
		p.Set("redirect_uri", uri)
		r := a.authorizePage(p, cookie)
		if r.status != http.StatusBadRequest || r.header.Get("Location") != "" || !strings.HasPrefix(r.header.Get("Content-Type"), "text/html") {
			t.Errorf("%s: %d %q %s", uri, r.status, r.header.Get("Location"), r.body)
		}
	}
	p := a.authzParams(c, challenge)
	p.Set("client_id", "nobody")
	if r := a.authorizePage(p, cookie); r.status != http.StatusBadRequest || r.header.Get("Location") != "" {
		t.Errorf("unknown client: %d %q", r.status, r.header.Get("Location"))
	}

	// The token request has to name the URI the code went to.
	code, verifier := a.code(c, cookie)
	f := codeForm(c, code, verifier)
	f.Set("redirect_uri", "https://client.example/other")
	a.refused("other registered redirect URI", a.token(c, f), "invalid_grant")
}

func TestResourceIndicator(t *testing.T) {
	a := newApp(t)
	cookie := a.session(a.admin)
	c := a.newClient("")
	for _, resource := range []string{"https://other.example/mcp", a.base, a.base + "/mcp/other", a.base + "/api"} {
		_, challenge := newPKCE()
		p := a.authzParams(c, challenge)
		p.Set("resource", resource)
		a.noCode(resource, a.authorizePage(p, cookie))
	}
	code, verifier := a.code(c, cookie)
	f := codeForm(c, code, verifier)
	f.Set("resource", "https://other.example/mcp")
	a.refused("wrong resource at the token endpoint", a.token(c, f), "invalid_target")

	code, verifier = a.code(c, cookie)
	f = codeForm(c, code, verifier)
	f.Set("resource", a.base+"/mcp")
	tk := a.issued(a.token(c, f))
	a.works("token of a request naming the resource", tk.access)

	// A client that sends no resource still gets a token for this server only.
	verifier, challenge := newPKCE()
	p := a.authzParams(c, challenge)
	p.Del("resource")
	p.Del("scope")
	q := a.approve(p, cookie).Query()
	a.works("token of a request without resource and scope", a.issued(a.token(c, codeForm(c, q.Get("code"), verifier))).access)
}

func TestScopeAndGrantTypes(t *testing.T) {
	a := newApp(t)
	cookie := a.session(a.admin)
	c := a.newClient("")
	_, challenge := newPKCE()
	for _, responseType := range []string{"token", "code token", "id_token"} {
		p := a.authzParams(c, challenge)
		p.Set("response_type", responseType)
		a.noCode(responseType, a.authorizePage(p, cookie))
	}

	_, tk := a.grant(a.admin)
	for _, grantType := range []string{"client_credentials", "password", "implicit",
		"urn:ietf:params:oauth:grant-type:device_code", "urn:ietf:params:oauth:grant-type:token-exchange", ""} {
		a.refused(grantType, a.token(c, url.Values{"grant_type": {grantType}, "refresh_token": {tk.refresh},
			"username": {"admin"}, "password": {"x"}, "scope": {"mcp"}}))
	}
	f := refreshForm(tk.refresh)
	f.Set("scope", "mcp admin")
	a.refused("wider scope on refresh", a.token(c, f))
}

func TestExpiry(t *testing.T) {
	a := newApp(t)
	cookie := a.session(a.admin)
	c := a.newClient("")
	code, verifier := a.code(c, cookie)
	a.expireCodes()
	a.refused("expired code", a.token(c, codeForm(c, code, verifier)), "invalid_grant")

	code, verifier = a.code(c, cookie)
	tk := a.issued(a.token(c, codeForm(c, code, verifier)))
	a.expireTokens("access")
	a.rejected("expired access token", tk.access)
	tk = a.issued(a.token(c, refreshForm(tk.refresh)))
	a.expireTokens("refresh")
	a.refused("expired refresh token", a.token(c, refreshForm(tk.refresh)), "invalid_grant")
}

func TestTokenConfusion(t *testing.T) {
	a := newApp(t)
	cookie := a.session(a.admin)
	c, tk := a.grant(a.admin)
	code, _ := a.code(c, cookie)
	a.rejected("refresh token as bearer token", tk.refresh)
	a.rejected("authorization code as bearer token", code)
	a.rejected("garbage", "ysa_nope")
	a.rejected("client id", c.id)
	a.refused("access token as refresh token", a.token(c, refreshForm(tk.access)), "invalid_grant")
	a.refused("code as refresh token", a.token(c, refreshForm(code)), "invalid_grant")
	a.works("none of that revoked the connection", tk.access)
}

func TestRevocationEndpoint(t *testing.T) {
	a := newApp(t)
	c, tk := a.grant(a.admin)
	other := a.newClient("")
	revoke := func(cl client, token string) response {
		return a.form("/oauth/revoke", url.Values{"client_id": {cl.id}, "token": {token}}, nil, nil)
	}
	revoke(other, tk.access)
	revoke(other, tk.refresh)
	a.works("another client cannot revoke", tk.access)

	if r := revoke(c, "unknown-token"); r.status != http.StatusOK {
		t.Errorf("unknown token: %d %s", r.status, r.body)
	}
	if r := revoke(c, tk.access); r.status != http.StatusOK {
		t.Errorf("revoke access token: %d %s", r.status, r.body)
	}
	a.rejected("revoked access token", tk.access)
	tk = a.issued(a.token(c, refreshForm(tk.refresh)))
	a.works("refresh after revoking the access token", tk.access)

	if r := revoke(c, tk.refresh); r.status != http.StatusOK {
		t.Errorf("revoke refresh token: %d %s", r.status, r.body)
	}
	a.rejected("access token of a revoked refresh token", tk.access)
	a.refused("revoked refresh token", a.token(c, refreshForm(tk.refresh)), "invalid_grant")
}

func TestOtherUsersAndClients(t *testing.T) {
	a := newApp(t)
	second := a.addUser("second", true)
	cookie, secondCookie := a.session(a.admin), a.session(second)
	c, mine := a.grant(a.admin)
	_, theirs := a.grant(second)
	if got := a.whoami(mine.access); got != a.admin.ID {
		t.Errorf("first token is for %q", got)
	}
	if got := a.whoami(theirs.access); got != second.ID {
		t.Errorf("second token is for %q", got)
	}

	other := a.newClient("")
	code, verifier := a.code(c, cookie)
	a.refused("code of another client", a.token(other, codeForm(c, code, verifier)), "invalid_grant")
	a.refused("refresh token of another client", a.token(other, refreshForm(mine.refresh)), "invalid_grant")
	a.works("the grant survives", mine.access)

	list, theirList := a.connections(cookie), a.connections(secondCookie)
	if len(list) != 1 || len(theirList) != 1 || list[0].ID == theirList[0].ID {
		t.Fatalf("connections: %+v %+v", list, theirList)
	}
	if r := a.do(http.MethodDelete, "/api/mcp/connections/"+list[0].ID, "", "", secondCookie, nil); r.status != http.StatusNotFound {
		t.Errorf("delete of a foreign connection: %d", r.status)
	}
	a.works("after the foreign delete", mine.access)
	if r := a.do(http.MethodDelete, "/api/mcp/connections/"+list[0].ID, "", "", cookie, nil); r.status != http.StatusNoContent {
		t.Fatalf("delete: %d %s", r.status, r.body)
	}
	a.rejected("deleted connection", mine.access)
	a.refused("refresh of a deleted connection", a.token(c, refreshForm(mine.refresh)), "invalid_grant")
	a.works("the other user keeps theirs", theirs.access)
	if len(a.connections(cookie)) != 0 {
		t.Error("connection still listed")
	}
}

func TestAccountChanges(t *testing.T) {
	a := newApp(t)
	second := a.addUser("second", true)
	c, tk := a.grant(second)
	a.exec(`UPDATE users SET admin = false WHERE id = $1`, second.ID)
	if r := a.mcpStatus(tk.access); r.status != http.StatusForbidden {
		t.Errorf("demoted admin: %d %s", r.status, r.body)
	}
	a.exec(`DELETE FROM users WHERE id = $1`, second.ID)
	a.rejected("token of a deleted user", tk.access)
	a.refused("refresh token of a deleted user", a.token(c, refreshForm(tk.refresh)), "invalid_grant")

	user := a.addUser("plain", false)
	_, challenge := newPKCE()
	r := a.authorizePage(a.authzParams(c, challenge), a.session(user))
	if r.status != http.StatusForbidden || r.header.Get("Location") != "" || strings.Contains(r.body, `name="csrf"`) {
		t.Errorf("non-admin: %d %s", r.status, r.body)
	}
}

func TestConsentCannotBeForged(t *testing.T) {
	a := newApp(t)
	second := a.addUser("second", true)
	cookie := a.session(a.admin)
	c := a.newClient("", clientRedirect, "https://client.example/other")
	_, challenge := newPKCE()
	_, otherChallenge := newPKCE()
	params := a.authzParams(c, challenge)
	good := a.consentForm(params, cookie)
	foreign := a.consentForm(params, a.session(second))

	for what, change := range map[string]func(url.Values){
		"no token":             func(v url.Values) { v.Del("csrf") },
		"forged token":         func(v url.Values) { v.Set("csrf", v.Get("csrf")+"x") },
		"token of another one": func(v url.Values) { v.Set("csrf", foreign.Get("csrf")) },
		"other redirect URI":   func(v url.Values) { v.Set("redirect_uri", "https://client.example/other") },
		"other challenge":      func(v url.Values) { v.Set("code_challenge", otherChallenge) },
		"other state":          func(v url.Values) { v.Set("state", "other-state") },
		"other client":         func(v url.Values) { v.Set("client_id", a.newClient("").id) },
	} {
		f := url.Values{}
		for k, v := range good {
			f[k] = v
		}
		f.Set("action", "allow")
		change(f)
		r := a.form("/oauth/authorize", f, cookie, nil)
		if r.status != http.StatusBadRequest || r.header.Get("Location") != "" {
			t.Errorf("%s: %d %q", what, r.status, r.header.Get("Location"))
		}
	}
	// Without the session of the person the form is worth nothing.
	f := url.Values{}
	for k, v := range good {
		f[k] = v
	}
	f.Set("action", "allow")
	r := a.form("/oauth/authorize", f, nil, nil)
	if !strings.HasPrefix(r.header.Get("Location"), "/api/oauth/spotify?next=") {
		t.Errorf("no session: %d %q", r.status, r.header.Get("Location"))
	}
}

// Nothing in the database can be used as a credential.
func TestCredentialsAreNotStored(t *testing.T) {
	a := newApp(t)
	cookie := a.session(a.admin)
	c := a.newClient("client_secret_post")
	used, verifier := a.code(c, cookie)
	tk := a.issued(a.token(c, codeForm(c, used, verifier)))
	second := a.issued(a.token(c, refreshForm(tk.refresh)))
	pending, _ := a.code(c, cookie)

	ctx := context.Background()
	rows, err := a.pool.Query(ctx, `SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_name LIKE 'oauth%'`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	if rows.Err() != nil || len(tables) < 4 {
		t.Fatalf("tables: %v %v", tables, rows.Err())
	}
	var dump strings.Builder
	for _, table := range tables {
		var content string
		if err := a.pool.QueryRow(ctx, `SELECT COALESCE(string_agg(row_to_json(t)::text, E'\n'), '') FROM `+table+` t`).Scan(&content); err != nil {
			t.Fatal(err)
		}
		dump.WriteString(content)
	}
	for what, secret := range map[string]string{"client secret": c.secret, "used code": used, "pending code": pending,
		"verifier": verifier, "access token": second.access, "refresh token": second.refresh, "old refresh token": tk.refresh} {
		if strings.Contains(dump.String(), secret) {
			t.Errorf("%s stored in clear", what)
		}
	}
}

func TestRequestLimits(t *testing.T) {
	a := newApp(t)
	big := strings.Repeat("x", 70<<10)
	for what, r := range map[string]response{
		"register":  a.register(map[string]any{"redirect_uris": []string{clientRedirect}, "client_name": "x", "padding": big}),
		"token":     a.form("/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {big}}, nil, nil),
		"revoke":    a.form("/oauth/revoke", url.Values{"token": {big}}, nil, nil),
		"authorize": a.form("/oauth/authorize", url.Values{"state": {big}}, a.session(a.admin), nil),
	} {
		if r.status < 400 || r.status > 499 {
			t.Errorf("%s: %d %.100s", what, r.status, r.body)
		}
	}
	for _, path := range []string{"/oauth/token", "/oauth/register", "/oauth/revoke"} {
		if r := a.do(http.MethodGet, path, "", "", nil, nil); r.status != http.StatusMethodNotAllowed || r.header.Get("Allow") == "" {
			t.Errorf("GET %s: %d %v", path, r.status, r.header)
		}
	}
}

func TestRegistrationOff(t *testing.T) {
	a := newApp(t, func(c *config.Config) { c.RegistrationOff = true })
	m := a.do(http.MethodGet, "/.well-known/oauth-authorization-server", "", "", nil, nil).json()
	if _, ok := m["registration_endpoint"]; ok {
		t.Error("registration endpoint advertised")
	}
	r := a.register(map[string]any{"redirect_uris": []string{clientRedirect}})
	if r.status != http.StatusForbidden || r.json()["error"] != "access_denied" {
		t.Errorf("register: %d %s", r.status, r.body)
	}
	var n int
	if err := a.pool.QueryRow(context.Background(), `SELECT count(*) FROM oauth_clients`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d clients, %v", n, err)
	}
}

func TestCleanupKeepsWhatIsInUse(t *testing.T) {
	a := newApp(t)
	cookie := a.session(a.admin)
	c, tk := a.grant(a.admin)
	abandoned := a.newClient("")
	a.code(abandoned, cookie)
	a.expireCodes()
	a.exec(`UPDATE oauth_clients SET created_at = now() - interval '2 days'`)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); a.srv.Cleanup(ctx) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var clients, codes int
		if err := a.pool.QueryRow(context.Background(),
			`SELECT (SELECT count(*) FROM oauth_clients), (SELECT count(*) FROM oauth_codes WHERE expires_at < now())`).Scan(&clients, &codes); err != nil {
			t.Fatal(err)
		}
		if clients == 1 && codes == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("cleanup left %d clients, %d expired codes", clients, codes)
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	a.works("connection after cleanup", tk.access)
	a.issued(a.token(c, refreshForm(tk.refresh)))
}

// ---------- real client libraries ----------

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

func (a *app) callWhoami(transport *mcp.StreamableClientTransport) string {
	a.t.Helper()
	ctx := context.Background()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "c", Version: "1"}, nil).Connect(ctx, transport, nil)
	if err != nil {
		a.t.Fatal(err)
	}
	defer session.Close()
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "whoami"})
	if err != nil || res.IsError || len(res.Content) != 1 {
		a.t.Fatal(res, err)
	}
	return res.Content[0].(*mcp.TextContent).Text
}

func (a *app) whoami(access string) string {
	a.t.Helper()
	return a.callWhoami(&mcp.StreamableClientTransport{Endpoint: a.base + "/mcp", HTTPClient: &http.Client{Transport: bearer(access)},
		DisableStandaloneSSE: true})
}

// The official MCP SDK does discovery, registration, PKCE, the resource
// indicator, the iss check and the token exchange by itself; the test is only
// the person in the browser.
func TestOfficialMCPClient(t *testing.T) {
	a := newApp(t)
	const redirect = "http://127.0.0.1:33418/callback"
	cookie := a.session(a.admin)
	handler, err := mcpauth.NewAuthorizationCodeHandler(&mcpauth.AuthorizationCodeHandlerConfig{
		DynamicClientRegistrationConfig: &mcpauth.DynamicClientRegistrationConfig{Metadata: &oauthex.ClientRegistrationMetadata{
			ClientName: "SDK client", RedirectURIs: []string{redirect},
			GrantTypes: []string{"authorization_code", "refresh_token"}, TokenEndpointAuthMethod: "none",
		}},
		RequestRefreshToken: true,
		AuthorizationCodeFetcher: func(_ context.Context, args *mcpauth.AuthorizationArgs) (*mcpauth.AuthorizationResult, error) {
			u, err := url.Parse(args.URL)
			if err != nil {
				return nil, err
			}
			q := a.approve(u.Query(), cookie).Query()
			return &mcpauth.AuthorizationResult{Code: q.Get("code"), State: q.Get("state"), Iss: q.Get("iss")}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	transport := &mcp.StreamableClientTransport{Endpoint: a.base + "/mcp", OAuthHandler: handler, DisableStandaloneSSE: true}
	if got := a.callWhoami(transport); got != a.admin.ID {
		t.Errorf("whoami = %q, want %q", got, a.admin.ID)
	}
	if list := a.connections(cookie); len(list) != 1 || list[0].ClientName != "SDK client" {
		t.Errorf("connections: %+v", list)
	}

	// The token the SDK got can be refreshed with the Go OAuth 2 client.
	source, err := handler.TokenSource(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	first, err := source.Token()
	if err != nil || first.RefreshToken == "" {
		t.Fatalf("token: %v %v", first, err)
	}
	var id string
	if err := a.pool.QueryRow(context.Background(), `SELECT id FROM oauth_clients`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	conf := &oauth2.Config{ClientID: id, Endpoint: oauth2.Endpoint{TokenURL: a.base + "/oauth/token", AuthStyle: oauth2.AuthStyleInParams}}
	second, err := conf.TokenSource(context.Background(), &oauth2.Token{RefreshToken: first.RefreshToken}).Token()
	if err != nil || second.AccessToken == first.AccessToken || second.RefreshToken == first.RefreshToken {
		t.Fatalf("refresh: %v %v", second, err)
	}
	a.works("refreshed by the Go client", second.AccessToken)
}
