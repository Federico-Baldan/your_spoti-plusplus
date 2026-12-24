package httpapi

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// The content URL handed out by the share page stops working when sharing is
// turned off; the owner's own URL keeps working.
func TestUnsharingEndsSharedContentURLs(t *testing.T) {
	srv := newReportServer(t, false)
	status, w := uploadZip(t, srv, "", map[string]string{"index.html": "<p>hi</p>"})
	if status != 200 {
		t.Fatalf("upload: %d %v", status, w)
	}
	id := w["id"].(string)
	_, body := get(t, srv.URL+"/api/reports/"+id, true)
	var owner struct {
		ViewURL string `json:"viewUrl"`
	}
	if err := json.Unmarshal([]byte(body), &owner); err != nil {
		t.Fatal(err)
	}
	share := func(on bool) map[string]any {
		t.Helper()
		b := `{"enabled":false}`
		if on {
			b = `{"enabled":true}`
		}
		status, out := send(t, http.MethodPost, srv.URL+"/api/reports/"+id+"/share", "application/json", strings.NewReader(b))
		if status != 200 {
			t.Fatalf("share: %d %v", status, out)
		}
		return out
	}
	frame := func(shareURL string) string {
		t.Helper()
		_, page := get(t, shareURL, false)
		m := regexp.MustCompile(`<iframe src="([^"]+)"`).FindStringSubmatch(page)
		if m == nil {
			t.Fatalf("share page: %s", page)
		}
		return srv.URL + m[1]
	}
	status200 := func(url string, want int, what string) {
		t.Helper()
		if resp, body := get(t, url, false); resp.StatusCode != want {
			t.Errorf("%s: %d %s, want %d", what, resp.StatusCode, body, want)
		}
	}

	old := frame(share(true)["shareUrl"].(string))
	status200(old, 200, "shared content")
	status200(srv.URL+owner.ViewURL, 200, "owner, shared")
	share(false)
	status200(old, 403, "after unsharing")
	status200(srv.URL+owner.ViewURL, 200, "owner, unshared")
	fresh := frame(share(true)["shareUrl"].(string))
	status200(fresh, 200, "new share")
	status200(old, 403, "old URL after sharing again")
}
