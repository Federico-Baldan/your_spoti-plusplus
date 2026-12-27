package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

// PostgreSQL refuses text with a zero byte or broken UTF-8. A request with
// one is wrong, not a failure of the server.
func TestTextTheDatabaseCannotHoldIsABadRequest(t *testing.T) {
	e := newMeServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) })
	e.api.registerSuperlikes()
	for _, path := range []string{
		"/api/contexts/tracks?name=a%00b",
		"/api/contexts/tracks?name=a%ffb",
		"/api/track/a%00b/local",
	} {
		if resp, body := get(t, e.srv.URL+path, true); resp.StatusCode != 400 {
			t.Errorf("%s: %d %s", path, resp.StatusCode, body)
		}
	}
	if code, out := send(t, http.MethodPost, e.srv.URL+"/api/track/abc/context", "application/json",
		strings.NewReader(`{"name":"a\u0000b"}`)); code != 400 {
		t.Errorf("JSON body: %d %v", code, out)
	}
}

// The public report pages take their tokens from the address.
func TestTextTheDatabaseCannotHoldInReportLinks(t *testing.T) {
	srv := newReportServer(t, false)
	for _, path := range []string{
		"/r/a%00b",
		"/r/a%ffb",
		"/report-view/a%00b.9999999999.sig/index.html",
		"/report-view/a%ffb.9999999999.sig/index.html",
	} {
		if resp, body := get(t, srv.URL+path, false); resp.StatusCode >= 500 {
			t.Errorf("%s: %d %s", path, resp.StatusCode, body)
		}
	}
}
