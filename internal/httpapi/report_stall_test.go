package httpapi

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db/dbtest"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/reports"
)

// A visitor of a report who takes nothing is cut off: the file is not held in
// memory for as long as the connection stays open.
func TestReportContentHasAWriteDeadline(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	cfg := &config.Config{SessionKey: testSessionKey, BaseURL: srv.URL}
	u := &db.User{ID: db.NewID(), SpotifyID: "s1", Username: "Alex", Settings: db.DefaultSettings()}
	if err := db.InsertUser(ctx, pool, u); err != nil {
		t.Fatal(err)
	}
	svc := reports.New(pool, cfg.SessionKey, cfg.BaseURL)
	// far more than the socket buffers of the loopback take
	report, err := svc.Save(ctx, u.ID, "", reports.Meta{Title: "big"},
		[]reports.File{{Path: "index.html", Data: []byte(strings.Repeat("x", reports.MaxTotalBytes))}}, false)
	if err != nil {
		t.Fatal(err)
	}
	a := &API{Router: &Router{Mux: mux, Pool: pool, Log: log, WriteTimeout: 500 * time.Millisecond},
		Cfg: cfg, Pool: pool, Reports: svc, Log: log}
	a.registerReports()

	conn, err := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := io.WriteString(conn, "GET "+svc.ViewPath(report.ID)+" HTTP/1.1\r\nHost: x\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second) // takes nothing
	_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatal(resp.StatusCode)
	}
	n, err := io.Copy(io.Discard, resp.Body)
	// the server closed the connection; a time out here would mean it still waits
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("a reader that stalled got %d bytes: %v", n, err)
	}
}
