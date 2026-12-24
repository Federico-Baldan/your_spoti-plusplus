package spotify

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

// accounts is a fake accounts.spotify.com that answers every token request
// with status and body and remembers the last one.
type accounts struct {
	status   int
	body     string
	requests int
	form     url.Values
	user     string
	password string
}

type seenStatus struct {
	endpoint string
	status   int
}

func newAccounts(t *testing.T, status int, body string) (*accounts, *Client, *memStore, *[]seenStatus) {
	t.Helper()
	a := &accounts{status: status, body: body}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/token" {
			_, _ = io.WriteString(w, `{"id":"me"}`)
			return
		}
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || r.URL.RawQuery != "" {
			t.Errorf("token request: %s %s %q", r.Method, r.URL, r.Header.Get("Content-Type"))
		}
		a.requests++
		_ = r.ParseForm()
		a.form = r.PostForm
		a.user, a.password, _ = r.BasicAuth()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(a.status)
		_, _ = io.WriteString(w, a.body)
	}))
	t.Cleanup(srv.Close)
	st := &memStore{access: "old", refresh: "the-refresh", exp: time.Now().Add(-time.Hour)}
	seen := &[]seenStatus{}
	c := New("the-client", "the-password", st, func(endpoint string, status int, _ time.Duration) {
		*seen = append(*seen, seenStatus{endpoint, status})
	})
	c.SetBaseURLs(srv.URL+"/v1", srv.URL)
	return a, c, st, seen
}

func checkForm(t *testing.T, a *accounts, want url.Values) {
	t.Helper()
	if a.form.Encode() != want.Encode() {
		t.Errorf("form %v, want %v", a.form, want)
	}
	// The client credentials go into the header, not the form.
	if a.user != "the-client" || a.password != "the-password" {
		t.Errorf("basic auth %q %q", a.user, a.password)
	}
}

func TestExchangeCode(t *testing.T) {
	a, c, _, seen := newAccounts(t, http.StatusOK,
		`{"access_token":"a1","token_type":"Bearer","refresh_token":"r1","scope":"one two","expires_in":3600}`)
	tok, err := c.Exchange(context.Background(), "the-code", "https://app.example/cb")
	if err != nil {
		t.Fatal(err)
	}
	checkForm(t, a, url.Values{"grant_type": {"authorization_code"}, "code": {"the-code"}, "redirect_uri": {"https://app.example/cb"}})
	if tok.AccessToken != "a1" || tok.RefreshToken != "r1" || tok.Scope != "one two" {
		t.Errorf("token %+v", tok)
	}
	if d := time.Until(tok.ExpiresAt); d < 3590*time.Second || d > 3600*time.Second {
		t.Errorf("expires in %v", d)
	}
	if len(*seen) != 1 || (*seen)[0] != (seenStatus{"token", http.StatusOK}) {
		t.Errorf("observed %v", *seen)
	}
}

// Spotify does not always send a new refresh token: the old one stays.
func TestRefreshKeepsTheRefreshToken(t *testing.T) {
	a, c, st, _ := newAccounts(t, http.StatusOK, `{"access_token":"a2","token_type":"Bearer","expires_in":3600}`)
	if _, err := c.Me(context.Background(), "u"); err != nil {
		t.Fatal(err)
	}
	checkForm(t, a, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {"the-refresh"}})
	if st.access != "a2" || st.refresh != "the-refresh" || st.saved != 1 || a.requests != 1 {
		t.Errorf("stored %q %q, saved %d, requests %d", st.access, st.refresh, st.saved, a.requests)
	}
}

// Only invalid_grant means the login is gone; every other failure keeps the
// stored tokens and says what the token endpoint answered.
func TestRefreshFailures(t *testing.T) {
	for name, f := range map[string]struct {
		status int
		body   string
		text   string
	}{
		"rate limit":     {429, `{"error":"slow_down"}`, "slow_down"},
		"server error":   {503, `<html>down</html>`, ""},
		"invalid client": {401, `{"error":"invalid_client","error_description":"Invalid client"}`, "invalid_client Invalid client"},
	} {
		t.Run(name, func(t *testing.T) {
			a, c, st, seen := newAccounts(t, f.status, f.body)
			_, err := c.Me(context.Background(), "u")
			var se *Error
			if !errors.Is(err, ErrRefreshFailed) || errors.Is(err, ErrRevoked) || !errors.As(err, &se) || se.Status != f.status || se.Message != f.text {
				t.Errorf("err %v (%+v)", err, se)
			}
			if st.revoked || st.refresh != "the-refresh" || st.saved != 0 {
				t.Errorf("store changed: %+v", st)
			}
			if a.requests != 1 {
				t.Errorf("%d requests", a.requests)
			}
			if len(*seen) != 1 || (*seen)[0] != (seenStatus{"token", f.status}) {
				t.Errorf("observed %v", *seen)
			}
		})
	}
}

func TestExchangeRejectedCode(t *testing.T) {
	a, c, _, _ := newAccounts(t, http.StatusBadRequest, `{"error":"invalid_grant"}`)
	if _, err := c.Exchange(context.Background(), "used", "https://app.example/cb"); !errors.Is(err, ErrRevoked) || a.requests != 1 {
		t.Errorf("err %v, %d requests", err, a.requests)
	}
}
