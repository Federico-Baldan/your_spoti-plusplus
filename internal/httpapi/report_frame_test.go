package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

// The server forbids framing for every answer; the report content is the one
// thing the app frames itself, also its "link expired" and "not found" answers.
func TestReportContentMayBeFramed(t *testing.T) {
	srv := newReportServer(t, false)
	routes := srv.Config.Handler
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY") // as cmd/app does
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
		routes.ServeHTTP(w, r)
	})
	status, up := uploadZip(t, srv, "", map[string]string{"index.html": "<title>x</title>"})
	if status != 200 {
		t.Fatalf("upload: %d %v", status, up)
	}
	_, body := get(t, srv.URL+"/api/reports/"+up["id"].(string), true)
	_, view, _ := strings.Cut(body, `"viewUrl":"`)
	view, _, _ = strings.Cut(view, `"`)
	for name, c := range map[string]struct {
		path string
		want int
	}{
		"content": {view, 200},
		"missing": {view + "nothing.js", 404},
		"expired": {"/report-view/not-a-token/index.html", 403},
	} {
		resp, _ := get(t, srv.URL+c.path, false)
		csp := resp.Header.Get("Content-Security-Policy")
		if resp.StatusCode != c.want || resp.Header.Get("X-Frame-Options") != "" ||
			!strings.Contains(csp, "frame-ancestors 'self'") || !strings.HasPrefix(csp, "sandbox ") {
			t.Errorf("%s: %d %q %q", name, resp.StatusCode, resp.Header.Get("X-Frame-Options"), csp)
		}
	}
}
