package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	mcpauth "github.com/modelcontextprotocol/go-sdk/auth"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
)

func TestValidateRedirectURI(t *testing.T) {
	ok := []string{"https://claude.ai/api/mcp/auth_callback", "https://chatgpt.com/connector_platform_oauth_redirect",
		"http://localhost:6274/oauth/callback", "http://127.0.0.1:33418/callback", "http://[::1]:8080/cb"}
	bad := []string{"", "http://example.com/cb", "https://example.com/cb#frag", "ftp://example.com", "/relative",
		"https://user:pw@example.com/cb", "javascript:alert(1)", "http://localhost.evil.com/cb", "myapp://cb"}
	for _, u := range ok {
		if err := validateRedirectURI(u); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
	for _, u := range bad {
		if err := validateRedirectURI(u); err == nil {
			t.Errorf("%s accepted", u)
		}
	}
}

// A verifier has 43 to 128 unreserved characters (RFC 7636 section 4.1), even
// when it matches the challenge.
func TestVerifierSyntax(t *testing.T) {
	e := newTestServer(t)
	ctx := context.Background()
	u := &db.User{ID: db.NewID(), SpotifyID: "x", Username: "x", Admin: true, Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, e.s.pool, u); err != nil {
		t.Fatal(err)
	}
	_, m, _ := e.post(t, "/oauth/register", "application/json", `{"redirect_uris":["https://a.example/cb"]}`, nil)
	clientID, _ := m["client_id"].(string)
	for verifier, valid := range map[string]bool{
		strings.Repeat("abcDEF123-._~", 4): true,
		"short":                            false,
		strings.Repeat("a", 42):            false,
		strings.Repeat("a", 42) + "!":      false,
		strings.Repeat("a", 129):           false,
	} {
		form := url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "redirect_uri": {"https://a.example/cb"},
			"code": {e.issueCode(t, clientID, u.ID, testChallenge(verifier))}, "code_verifier": {verifier}}
		status, body, _ := e.post(t, "/oauth/token", "application/x-www-form-urlencoded", form.Encode(), nil)
		if valid != (status == http.StatusOK) || (!valid && body["error"] != "invalid_grant" && body["error"] != "invalid_request") {
			t.Errorf("%d characters %.10q: %d %v", len(verifier), verifier, status, body["error"])
		}
	}
}

// testChallenge is the S256 code challenge of a verifier.
func testChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

type testEnv struct {
	s    *Server
	base string
}

func newTestServer(t *testing.T) *testEnv {
	t.Helper()
	pool := dbtest.New(t)
	mux := http.NewServeMux()
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	cfg := &config.Config{BaseURL: ts.URL, SessionKey: strings.Repeat("s", 40), DefaultTimezone: "UTC"}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := New(cfg, pool, auth.New(cfg, pool, nil, log), log)
	s.Register(mux)
	return &testEnv{s: s, base: ts.URL}
}

func (e *testEnv) post(t *testing.T, path, contentType, body string, basic []string) (int, map[string]any, http.Header) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, e.base+path, strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if basic != nil {
		req.SetBasicAuth(basic[0], basic[1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m, resp.Header
}

func TestRegisterValidation(t *testing.T) {
	e := newTestServer(t)
	cases := map[string]string{
		`{"redirect_uris":["http://example.com/cb"]}`:  "invalid_redirect_uri",
		`{"redirect_uris":[]}`:                         "invalid_redirect_uri",
		`{"redirect_uris":["https://a.example/cb#x"]}`: "invalid_redirect_uri",
		`{"redirect_uris":["https://a.example/cb"],"token_endpoint_auth_method":"private_key_jwt"}`:   "invalid_client_metadata",
		`{"redirect_uris":["https://a.example/cb"],"grant_types":["client_credentials"]}`:             "invalid_client_metadata",
		`{"redirect_uris":["https://a.example/cb"],"client_name":"` + strings.Repeat("x", 201) + `"}`: "invalid_client_metadata",
		`not json`: "invalid_client_metadata",
	}
	var many []string
	for i := 0; i < maxRedirectURIs+1; i++ {
		many = append(many, `"https://a.example/cb`+string(rune('a'+i))+`"`)
	}
	cases[`{"redirect_uris":[`+strings.Join(many, ",")+`]}`] = "invalid_redirect_uri"
	for body, want := range cases {
		code, m, _ := e.post(t, "/oauth/register", "application/json", body, nil)
		if code != http.StatusBadRequest || m["error"] != want {
			t.Errorf("%.60s: %d %v, want %s", body, code, m, want)
		}
	}
	code, m, _ := e.post(t, "/oauth/register", "application/json", `{"redirect_uris":["http://127.0.0.1:9999/cb"],"client_name":"CLI"}`, nil)
	if code != http.StatusCreated || m["token_endpoint_auth_method"] != "none" || m["client_secret"] != nil || m["client_id"] == "" {
		t.Fatalf("public client: %d %v", code, m)
	}
}

// issueCode gets an authorization code by approving the request as the user.
func (e *testEnv) issueCode(t *testing.T, clientID, userID, challenge string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	if err := e.s.auth.CreateSession(context.Background(), rec, userID); err != nil {
		t.Fatal(err)
	}
	cookie := rec.Result().Cookies()[0]
	params := url.Values{"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {"https://a.example/cb"},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"}}
	_, body := authorize(t, e, http.MethodGet, params, cookie)
	_, rest, ok := strings.Cut(body, `name="csrf" value="`)
	if !ok {
		t.Fatalf("consent page: %s", body)
	}
	params.Set("csrf", rest[:strings.IndexByte(rest, '"')])
	params.Set("action", "allow")
	resp, body := authorize(t, e, http.MethodPost, params, cookie)
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || loc.Query().Get("code") == "" {
		t.Fatalf("consent: %d %s %s", resp.StatusCode, resp.Header.Get("Location"), body)
	}
	return loc.Query().Get("code")
}

func TestConfidentialClientAndRevoke(t *testing.T) {
	e := newTestServer(t)
	ctx := context.Background()
	u := &db.User{ID: db.NewID(), SpotifyID: "x", Username: "x", Admin: true, Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, e.s.pool, u); err != nil {
		t.Fatal(err)
	}
	code, m, _ := e.post(t, "/oauth/register", "application/json",
		`{"redirect_uris":["https://a.example/cb"],"client_name":"Conf","token_endpoint_auth_method":"client_secret_basic"}`, nil)
	if code != http.StatusCreated || m["client_secret"] == nil {
		t.Fatalf("register: %d %v", code, m)
	}
	clientID, secret := m["client_id"].(string), m["client_secret"].(string)
	verifier := auth.RandomToken(32)
	authCode := e.issueCode(t, clientID, u.ID, testChallenge(verifier))
	form := url.Values{"grant_type": {"authorization_code"}, "code": {authCode}, "redirect_uri": {"https://a.example/cb"},
		"code_verifier": {verifier}, "client_id": {clientID}}
	// RFC 6749 section 5.2: 401 is only required after an Authorization header
	// missing secret
	status, m, _ := e.post(t, "/oauth/token", "application/x-www-form-urlencoded", form.Encode(), nil)
	if status != http.StatusBadRequest || m["error"] != "invalid_client" {
		t.Fatalf("without secret: %d %v", status, m)
	}
	// wrong secret via basic
	status, m, hdr := e.post(t, "/oauth/token", "application/x-www-form-urlencoded", form.Encode(), []string{clientID, "wrong"})
	if status != http.StatusUnauthorized || m["error"] != "invalid_client" || !strings.HasPrefix(hdr.Get("WWW-Authenticate"), "Basic") {
		t.Fatalf("wrong secret: %d %v", status, m)
	}
	form.Del("client_id")
	status, m, _ = e.post(t, "/oauth/token", "application/x-www-form-urlencoded", form.Encode(), []string{clientID, secret})
	if status != http.StatusOK {
		t.Fatalf("token: %d %v", status, m)
	}
	access, refresh := m["access_token"].(string), m["refresh_token"].(string)
	if _, err := e.s.verifyToken(ctx, access, nil); err != nil {
		t.Fatalf("verify: %v", err)
	}
	ti, _ := e.s.verifyToken(ctx, access, nil)
	if ti.UserID != u.ID || len(ti.Scopes) != 1 || ti.Scopes[0] != ScopeMCP {
		t.Fatalf("token info: %+v", ti)
	}
	// a refresh token is not an access token
	if _, err := e.s.verifyToken(ctx, refresh, nil); !errors.Is(err, mcpauth.ErrInvalidToken) {
		t.Fatalf("refresh token used as access token: %v", err)
	}

	// unknown grant type, unknown token
	status, m, _ = e.post(t, "/oauth/token", "application/x-www-form-urlencoded", "grant_type=password", nil)
	if status != http.StatusBadRequest || m["error"] != "unsupported_grant_type" {
		t.Fatalf("grant type: %d %v", status, m)
	}
	// revocation authenticates the client (RFC 7009 section 2.1)
	unknown := url.Values{"token": {"unknown"}}.Encode()
	status, m, _ = e.post(t, "/oauth/revoke", "application/x-www-form-urlencoded", unknown, nil)
	if status != http.StatusBadRequest || m["error"] != "invalid_client" {
		t.Fatalf("revoke without a client: %d %v", status, m)
	}
	status, _, _ = e.post(t, "/oauth/revoke", "application/x-www-form-urlencoded", unknown, []string{clientID, secret})
	if status != http.StatusOK {
		t.Fatalf("revoke unknown: %d", status)
	}
	// revoking the refresh token revokes the grant and its access token
	status, _, _ = e.post(t, "/oauth/revoke", "application/x-www-form-urlencoded", url.Values{"token": {refresh}}.Encode(), []string{clientID, secret})
	if status != http.StatusOK {
		t.Fatalf("revoke: %d", status)
	}
	if _, err := e.s.verifyToken(ctx, access, nil); !errors.Is(err, mcpauth.ErrInvalidToken) {
		t.Fatalf("access token after revoke: %v", err)
	}
}

func TestCleanup(t *testing.T) {
	e := newTestServer(t)
	ctx := context.Background()
	pool := e.s.pool
	u := &db.User{ID: db.NewID(), SpotifyID: "x", Username: "x", Admin: true, Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO oauth_clients (id, redirect_uris) VALUES ('c1', '{https://a.example/cb}')`)
	exec(`INSERT INTO oauth_codes (code_hash, client_id, user_id, request, expires_at)
		VALUES ('old', 'c1', $1, '{}', now() - interval '1 minute'), ('new', 'c1', $1, '{}', now() + interval '1 minute')`, u.ID)
	exec(`INSERT INTO oauth_pkce_challenges (client_id, challenge_hash, expires_at)
		VALUES ('c1', 'old', now() - interval '1 minute'), ('c1', 'new', now() + interval '1 minute')`)
	exec(`INSERT INTO oauth_grants (id, client_id, user_id, revoked_at) VALUES
		('g_active', 'c1', $1, NULL), ('g_recent', 'c1', $1, now() - interval '1 day'), ('g_old', 'c1', $1, now() - interval '31 days')`, u.ID)
	exec(`INSERT INTO oauth_tokens (token_hash, grant_id, kind, expires_at) VALUES
		('t_old', 'g_active', 'access', now() - interval '1 minute'), ('t_new', 'g_active', 'refresh', now() + interval '1 day')`)
	exec(`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES
		('s_old', $1, now() - interval '1 minute'), ('s_new', $1, now() + interval '1 day')`, u.ID)
	if err := e.s.cleanupOnce(ctx); err != nil {
		t.Fatal(err)
	}
	count := func(q string) int {
		var n int
		if err := pool.QueryRow(ctx, q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count(`SELECT count(*) FROM oauth_codes`) != 1 || count(`SELECT count(*) FROM oauth_pkce_challenges`) != 1 || count(`SELECT count(*) FROM oauth_tokens`) != 1 ||
		count(`SELECT count(*) FROM oauth_grants`) != 2 || count(`SELECT count(*) FROM oauth_grants WHERE id = 'g_old'`) != 0 {
		t.Fatal("cleanup removed the wrong rows")
	}
	if count(`SELECT count(*) FROM sessions WHERE token_hash = 's_old'`) != 0 || count(`SELECT count(*) FROM sessions WHERE token_hash = 's_new'`) != 1 {
		t.Fatal("cleanup must remove expired sessions and keep the others")
	}
}
