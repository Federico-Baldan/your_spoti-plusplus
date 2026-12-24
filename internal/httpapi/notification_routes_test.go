package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/notify"
)

// request sends method and JSON body with the session of the token ("" none).
func request(t *testing.T, method, url, token, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: token})
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestNotificationRoutes(t *testing.T) {
	// Values that must never show up in an answer.
	const appriseKey, apprisePass = "apprise-key-value", "apprise-pass-value"
	status, received := 200, 0
	apprise := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		received++
		w.WriteHeader(status)
		io.WriteString(w, "ANSWER-OF-APPRISE") //nolint:errcheck
	}))
	defer apprise.Close()

	e := newMeServer(t, nil) // "tok" is Alex
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.api.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE users SET admin = true, public_token = 'share' WHERE id = $1`, e.user.ID)
	other := &db.User{ID: db.NewID(), SpotifyID: "s2", Username: "Other", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, e.api.Pool, other); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, now() + interval '1 hour')`,
		auth.HashToken(testSessionKey, "other"), other.ID)
	target := notify.Target{URL: strings.Replace(apprise.URL, "://", "://u:"+apprisePass+"@", 1), Key: appriseKey}
	e.api.Notify = notify.New(e.api.Pool, target, slog.New(slog.DiscardHandler))
	e.api.registerNotifications()
	base := e.srv.URL + "/api/notifications"

	routes := []struct {
		method, path, body string
		admin              bool
	}{
		{"GET", "", "", false},
		{"PUT", "", `{"events":{"weekly":true}}`, false},
		{"PUT", "/instance", `{"events":{},"digestTime":"09:00"}`, true},
		{"POST", "/test", `{}`, true},
	}
	for _, r := range routes {
		// no session; public link (also to read); view-as by an admin
		for name, url := range map[string]string{"nobody": base + r.path, "public link": base + r.path + "?token=share"} {
			if code, body := request(t, r.method, url, "", r.body); code != 401 && code != 403 {
				t.Errorf("%s %s %s: %d %s", name, r.method, r.path, code, body)
			}
		}
		if code, _ := request(t, r.method, base+r.path, "other", r.body); r.admin && code != 403 {
			t.Errorf("not admin %s %s: %d", r.method, r.path, code)
		}
	}
	if received != 0 {
		t.Fatalf("refused requests sent %d messages", received)
	}

	type view struct {
		Configured bool            `json:"configured"`
		Events     map[string]bool `json:"events"`
		Instance   *struct {
			Mode      string          `json:"mode"`
			Events    map[string]bool `json:"events"`
			MaxPerDay int             `json:"maxPerDay"`
			LastError *notify.Failure `json:"lastError"`
		} `json:"instance"`
	}
	read := func(token, query string) view {
		t.Helper()
		code, body := request(t, "GET", base+query, token, "")
		var v view
		if code != 200 || json.Unmarshal([]byte(body), &v) != nil {
			t.Fatalf("%d %s", code, body)
		}
		for _, secret := range []string{appriseKey, apprisePass, "ANSWER", apprise.URL} {
			if strings.Contains(body, secret) {
				t.Errorf("answer contains %q: %s", secret, body)
			}
		}
		return v
	}

	// personal switches belong to the session's account, whatever the query says
	if code, body := request(t, "PUT", base+"?viewAs="+e.user.ID, "other", `{"events":{"weekly":true}}`); code != 204 {
		t.Fatalf("%d %s", code, body)
	}
	if v := read("other", "?viewAs="+e.user.ID); !v.Configured || v.Instance != nil || !v.Events["weekly"] || v.Events["new_releases"] {
		t.Errorf("other: %+v", v)
	}
	if v := read("tok", ""); v.Events["weekly"] || !v.Events["new_releases"] || v.Instance == nil || v.Instance.Mode != "key" ||
		!v.Instance.Events["reconnect"] || v.Instance.MaxPerDay != 20 {
		t.Errorf("admin: %+v %+v", v, v.Instance)
	}

	for _, c := range []struct{ path, body string }{
		{"", `{"events":{"reconnect":false}}`},
		{"", `{"events":{"nope":true}}`},
		{"", `{"events":{"weekly":"yes"}}`},
		{"/instance", `{"events":{"weekly":true},"digestTime":"09:00"}`},
		{"/instance", `{"events":{},"digestTime":"9"}`},
		{"/instance", `{"events":{},"digestTime":"09:00","url":"http://elsewhere"}`},
	} {
		if code, body := request(t, "PUT", base+c.path, "tok", c.body); code != 400 {
			t.Errorf("%s %s: %d %s", c.path, c.body, code, body)
		}
	}
	if code, body := request(t, "PUT", base+"/instance", "tok",
		`{"events":{"reconnect":false},"digestTime":"07:30","maxPerDay":5,"tags":{"problems":"ops"},"quietStart":"22:00","quietEnd":"07:00"}`); code != 204 {
		t.Fatalf("%d %s", code, body)
	}
	if v := read("tok", ""); v.Instance.Events["reconnect"] || v.Instance.MaxPerDay != 5 {
		t.Errorf("saved: %+v", v.Instance)
	}

	// the test button: the answer has a code, no text of Apprise; rate limited
	status = 424
	code, body := request(t, "POST", base+"/test", "tok", `{"category":"problems"}`)
	if code != 200 || !strings.Contains(body, `"sent":false`) || !strings.Contains(body, `"code":"partial"`) || strings.Contains(body, "ANSWER") {
		t.Errorf("test: %d %s", code, body)
	}
	if code, _ := request(t, "POST", base+"/test", "tok", `{}`); code != 429 {
		t.Errorf("second test at once: %d", code)
	}
	if code, _ := request(t, "POST", base+"/test", "tok", `{"category":"nope"}`); code != 400 {
		t.Errorf("unknown category: %d", code)
	}
	if received != 1 {
		t.Errorf("messages: %d", received)
	}
}

func TestNotificationRoutesWithoutApprise(t *testing.T) {
	e := newMeServer(t, nil)
	if _, err := e.api.Pool.Exec(context.Background(), `UPDATE users SET admin = true`); err != nil {
		t.Fatal(err)
	}
	e.api.Notify = notify.New(e.api.Pool, notify.Target{}, slog.New(slog.DiscardHandler))
	e.api.registerNotifications()
	code, body := request(t, "GET", e.srv.URL+"/api/notifications", "tok", "")
	if code != 200 || !strings.Contains(body, `"configured":false`) {
		t.Errorf("%d %s", code, body)
	}
	if code, _ := request(t, "POST", e.srv.URL+"/api/notifications/test", "tok", `{}`); code != 409 {
		t.Errorf("test without Apprise: %d", code)
	}
}

func TestSaveLanguage(t *testing.T) {
	e := newMeServer(t, nil)
	if code, body := request(t, "POST", e.srv.URL+"/api/settings", "tok", `{"language":"de"}`); code != 204 {
		t.Fatalf("%d %s", code, body)
	}
	if got := e.me(t)["settings"].(map[string]any)["language"]; got != "de" {
		t.Errorf("language: %v", got)
	}
	if code, _ := request(t, "POST", e.srv.URL+"/api/settings", "tok", `{"language":"xx"}`); code != 400 {
		t.Errorf("unknown language: %d", code)
	}
}
