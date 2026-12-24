package httpapi

import (
	"bufio"
	"bytes"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/reports"
)

// deadlineServer serves h behind a very short body deadline.
func deadlineServer(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(BodyDeadline(200*time.Millisecond, h))
	t.Cleanup(srv.Close)
	return srv
}

// A client that sends its body byte by byte does not keep the connection.
func TestSlowBodyIsCutOff(t *testing.T) {
	read := make(chan error, 1)
	srv := deadlineServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(r.Body)
		read <- err
	})
	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	io.WriteString(conn, "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 60000\r\n\r\nx")
	select {
	case err := <-read:
		if err == nil {
			t.Error("the body was accepted")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("still waiting for the body after 3 s")
	}
}

// The deadline is for receiving the body only: a request that takes longer to
// answer (statistics, export, an MCP stream) is not cancelled.
func TestLongAnswersKeepRunning(t *testing.T) {
	srv := deadlineServer(t, func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.ReadAll(r.Body); err != nil {
			t.Error(err)
		}
		select {
		case <-r.Context().Done():
			http.Error(w, "cancelled", 500)
		case <-time.After(600 * time.Millisecond):
			io.WriteString(w, "done")
		}
	})
	for name, send := range map[string]func() (*http.Response, error){
		"GET": func() (*http.Response, error) { return http.Get(srv.URL) },
		"POST": func() (*http.Response, error) {
			return http.Post(srv.URL, "application/json", strings.NewReader(`{"a":1}`))
		},
		// no length announced
		"chunked POST": func() (*http.Response, error) {
			return http.Post(srv.URL, "application/json", io.NopCloser(strings.NewReader(`{"a":1}`)))
		},
	} {
		// twice on the same kept-alive connection
		for range 2 {
			resp, err := send()
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			body, _ := bufio.NewReader(resp.Body).ReadString('\n')
			resp.Body.Close()
			if resp.StatusCode != 200 || body != "done" {
				t.Errorf("%s: %d %q", name, resp.StatusCode, body)
			}
		}
	}
}

// slowly delivers a body in two halves with a pause longer than the deadline.
func slowly(data []byte) io.Reader {
	pr, pw := io.Pipe()
	go func() {
		pw.Write(data[:len(data)/2])
		time.Sleep(600 * time.Millisecond)
		pw.Write(data[len(data)/2:])
		pw.Close()
	}()
	return pr
}

// Uploads may take longer than other bodies, once the account is known.
func TestUploadsMayBeSlow(t *testing.T) {
	e := importEnv(t)
	e.api.Reports = reports.New(e.api.Pool, testSessionKey, e.api.Cfg.BaseURL)
	e.api.registerReports()
	srv := httptest.NewServer(BodyDeadline(200*time.Millisecond, e.api.Router.Mux))
	t.Cleanup(srv.Close)
	e.srv.URL = srv.URL

	body, contentType := form(`[{"ts":"2020-01-01T00:00:00Z","ms_played":1}]`)
	if code, out := upload(t, e, slowly(body.Bytes()), contentType); code != 200 {
		t.Errorf("import: %d %s", code, out)
	}

	// not a ZIP: answered for its content, so the whole body arrived
	zip := &bytes.Buffer{}
	w := multipart.NewWriter(zip)
	p, _ := w.CreateFormFile("file", "report.zip")
	io.WriteString(p, "not a zip")
	w.Close()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/reports/upload", slowly(zip.Bytes()))
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: "tok"})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 400 || strings.Contains(string(out), "read upload") {
		t.Errorf("report upload: %d %s", resp.StatusCode, out)
	}
}
