package mcpserver_test

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/reports"
)

// A report may have 15 MB of files (the tool says so), sent base64 in one
// request: the MCP endpoint must take that much.
func TestSaveReportAtTheStatedSize(t *testing.T) {
	e := newEnv(t, "")
	_, access, _ := e.authorize(e.session(e.admin.ID))
	s := e.mcpSession(access)

	image := base64.StdEncoding.EncodeToString(make([]byte, reports.MaxTotalBytes-1024))
	out := mustOK(t, s, "save_listening_report", map[string]any{"title": "Large", "files": []map[string]any{
		{"path": "index.html", "content": "<p>" + strings.Repeat("a", 500) + "</p>"},
		{"path": "photo.png", "content": image, "encoding": "base64"},
	}})
	if out["id"] == "" {
		t.Fatalf("saved: %v", out)
	}
}

// Text is sent as it is, and JSON writes a quote or a line break in two bytes
// and, as Go does it, "<" in six.
func TestSaveTextReportAtTheStatedSize(t *testing.T) {
	e := newEnv(t, "")
	_, access, _ := e.authorize(e.session(e.admin.ID))
	s := e.mcpSession(access)

	page := strings.Repeat("<p class=\"a\">\n", (reports.MaxTotalBytes-1024)/14)
	out := mustOK(t, s, "save_listening_report", map[string]any{"title": "Text", "files": []map[string]any{
		{"path": "index.html", "content": page},
	}})
	if out["id"] == "" {
		t.Fatalf("saved: %v", out)
	}
}
