package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBlockCrossOriginWrites(t *testing.T) {
	h := blockCrossOriginWrites(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	cases := []struct {
		name, method, path string
		headers            map[string]string
		want               int
	}{
		{"same origin fetch", "POST", "/api/reports/x/share", map[string]string{"Sec-Fetch-Site": "same-origin"}, 204},
		{"other subdomain", "POST", "/api/reports/x/share", map[string]string{"Sec-Fetch-Site": "same-site"}, 403},
		{"other site", "DELETE", "/api/reports/x", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		{"typed URL", "POST", "/api/logout", map[string]string{"Sec-Fetch-Site": "none"}, 204},
		{"read from other site", "GET", "/api/me", map[string]string{"Sec-Fetch-Site": "cross-site"}, 204},
		{"origin header same host", "POST", "/api/x", map[string]string{"Origin": "https://music.example"}, 204},
		{"origin header other host", "POST", "/api/x", map[string]string{"Origin": "https://reports.example"}, 403},
		{"opaque origin", "POST", "/api/x", map[string]string{"Origin": "null"}, 403},
		{"no browser", "POST", "/api/x", nil, 204},
		{"outside api", "POST", "/oauth/token", map[string]string{"Sec-Fetch-Site": "cross-site"}, 204},
		{"put from other site", "PUT", "/api/x", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		{"patch from other site", "PATCH", "/api/x", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		{"preflight", "OPTIONS", "/api/x", map[string]string{"Sec-Fetch-Site": "cross-site"}, 204},
		{"head", "HEAD", "/api/me", map[string]string{"Sec-Fetch-Site": "cross-site"}, 204},
		{"fetch metadata wins over origin", "POST", "/api/x", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "https://other.example"}, 204},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, "https://music.example"+c.path, nil)
		for k, v := range c.headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: got %d, want %d", c.name, rec.Code, c.want)
		}
	}
}

func TestReportsHostOnly(t *testing.T) {
	h := reportsHostOnly("reports.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	cases := []struct {
		url  string
		want int
	}{
		{"https://reports.example/report-view/tok/index.html", 204},
		{"https://reports.example/", 404},
		{"https://reports.example/api/me", 404},
		{"https://reports.example/mcp", 404},
		{"https://Reports.Example/r/abc", 404},
		{"https://music.example/", 204},
		{"https://music.example/api/me", 204},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", c.url, nil))
		if rec.Code != c.want {
			t.Errorf("%s: got %d, want %d", c.url, rec.Code, c.want)
		}
	}
	if reportsHostOnly("", http.NotFoundHandler()) == nil {
		t.Fatal("nil handler")
	}
}
