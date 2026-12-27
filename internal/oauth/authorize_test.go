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

// The consent and message pages follow Accept-Language: German for "de…",
// else English, also without the header.
func TestAuthorizePagesLanguage(t *testing.T) {
	e := newTestServer(t)
	ctx := context.Background()
	session := func(admin bool) *http.Cookie {
		t.Helper()
		u := &db.User{ID: db.NewID(), SpotifyID: db.NewID(), Username: "alex", Admin: admin, Settings: db.DefaultSettings()}
		if err := db.InsertUser(ctx, e.s.pool, u); err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		if err := e.s.auth.CreateSession(ctx, rec, u.ID); err != nil {
			t.Fatal(err)
		}
		return rec.Result().Cookies()[0]
	}
	admin, user := session(true), session(false)

	code, m, _ := e.post(t, "/oauth/register", "application/json", `{"redirect_uris":["https://a.example/cb"],"client_name":"Lang Client"}`, nil)
	if code != http.StatusCreated {
		t.Fatalf("register: %d %v", code, m)
	}
	params := url.Values{"response_type": {"code"}, "client_id": {m["client_id"].(string)}, "redirect_uri": {"https://a.example/cb"},
		"code_challenge": {testChallenge(strings.Repeat("a", 43))}, "code_challenge_method": {"S256"}, "state": {"s"}}

	get := func(query string, cookie *http.Cookie, acceptLanguage string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, e.base+"/oauth/authorize?"+query, nil)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if acceptLanguage != "" {
			req.Header.Set("Accept-Language", acceptLanguage)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		// html/template writes the "+" of the app name as &#43;.
		return resp.StatusCode, strings.ReplaceAll(string(b), "&#43;", "+")
	}

	cases := []struct {
		name, query    string
		cookie         *http.Cookie
		acceptLanguage string
		status         int
		want, notWant  []string
	}{
		{"consent en", params.Encode(), admin, "en-US,en;q=0.9,de;q=0.8", http.StatusOK,
			[]string{`<html lang="en">`, `<link rel="icon" type="image/svg+xml" href="/favicon.svg">`, "<title>Connect MCP client · your_spoti++</title>", "<strong>Lang Client</strong> wants to access your your_spoti++ account.",
				"<dt>Redirect</dt><dd>a.example</dd>", "<dt>Signed in as</dt><dd>alex</dd>", "<li>control playback.</li>",
				"<li>create and change listening reports, shared ones included,</li>", "<li>read and change superlikes and song contexts,</li>",
				">Deny</button>", ">Allow</button>"},
			[]string{"Erlauben", "Ablehnen", "verbinden"}},
		{"consent de", params.Encode(), admin, "de-DE,de;q=0.9", http.StatusOK,
			[]string{`<html lang="de">`, "<h1>MCP-Client verbinden</h1>", "<strong>Lang Client</strong> möchte auf dein your_spoti++-Konto zugreifen.",
				"<dt>Weiterleitung</dt><dd>a.example</dd>", "<li>Hörberichte erstellen und ändern, auch geteilte,</li>", "<li>Superlikes und Song-Kontexte lesen und ändern,</li>", ">Ablehnen</button>", ">Erlauben</button>"},
			[]string{"Allow"}},
		{"consent without header", params.Encode(), admin, "", http.StatusOK,
			[]string{`<html lang="en">`, "<h1>Connect MCP client</h1>", ">Allow</button>"}, nil},
		{"missing client_id en", "", nil, "en", http.StatusBadRequest,
			[]string{`<html lang="en">`, "<h1>Connection not possible</h1>", "<p>The parameter client_id is missing.</p>"}, nil},
		{"missing client_id de", "", nil, "de", http.StatusBadRequest,
			[]string{`<html lang="de">`, "<h1>Verbindung nicht möglich</h1>", "<p>Der Parameter client_id fehlt.</p>"}, nil},
		{"not admin en", params.Encode(), user, "en-GB", http.StatusForbidden,
			[]string{`<html lang="en">`, "<h1>No permission</h1>", "<p>Only admins can connect MCP clients.</p>"}, nil},
		{"not admin de", params.Encode(), user, "de-AT", http.StatusForbidden,
			[]string{"<h1>Keine Berechtigung</h1>", "<p>Nur Admins können MCP-Clients verbinden.</p>"}, nil},
		{"consent it", params.Encode(), admin, "it-IT,it;q=0.9", http.StatusOK,
			[]string{`<html lang="it">`, "<h1>Collega un client MCP</h1>", "<strong>Lang Client</strong> vuole accedere al tuo account your_spoti++.",
				"<dt>Reindirizzamento</dt><dd>a.example</dd>", "<li>creare e modificare resoconti di ascolto, anche quelli condivisi,</li>", "<li>leggere e modificare Superlike e contesti dei brani,</li>", ">Rifiuta</button>", ">Consenti</button>"},
			[]string{"Allow", "Erlauben"}},
		{"missing client_id it", "", nil, "it", http.StatusBadRequest,
			[]string{`<html lang="it">`, "<h1>Connessione non possibile</h1>", "<p>Manca il parametro client_id.</p>"}, nil},
		{"not admin it", params.Encode(), user, "it-CH", http.StatusForbidden,
			[]string{"<h1>Permesso negato</h1>", "<p>Solo gli amministratori possono collegare client MCP.</p>"}, nil},
	}
	for _, c := range cases {
		status, body := get(c.query, c.cookie, c.acceptLanguage)
		if status != c.status {
			t.Fatalf("%s: status %d, want %d:\n%s", c.name, status, c.status, body)
		}
		for _, s := range c.want {
			if !strings.Contains(body, s) {
				t.Fatalf("%s: misses %q:\n%s", c.name, s, body)
			}
		}
		for _, s := range c.notWant {
			if strings.Contains(body, s) {
				t.Fatalf("%s: contains %q:\n%s", c.name, s, body)
			}
		}
	}
}
