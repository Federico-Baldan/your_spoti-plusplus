package httpapi

import (
	"archive/zip"
	"bytes"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"
)

// A title the server takes from the file name is cut, not refused: nobody
// typed it.
func TestReportUploadCutsALongFileNameTitle(t *testing.T) {
	srv := newReportServer(t, false)
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	f, _ := zw.Create("index.html")
	f.Write([]byte("<p>no title</p>")) //nolint:errcheck
	zw.Close()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", strings.Repeat("ä", 150)+".zip")
	fw.Write(zbuf.Bytes()) //nolint:errcheck
	mw.Close()
	status, m := send(t, http.MethodPost, srv.URL+"/api/reports/upload", mw.FormDataContentType(), &body)
	title, _ := m["title"].(string)
	if status != 200 || utf8.RuneCountInString(title) != 120 {
		t.Fatalf("upload: %d %v", status, m)
	}
}
