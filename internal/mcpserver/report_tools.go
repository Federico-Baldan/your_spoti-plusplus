package mcpserver

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/reports"
)

// maxTextReturn limits the text returned by get_listening_report (all files together).
const maxTextReturn = 2 << 20

func (t *tools) registerReports(s *mcp.Server) {
	addTool(s, t, &mcp.Tool{Name: "save_listening_report",
		// Destructive: with an id it replaces the files, also of a shared report.
		Annotations: &mcp.ToolAnnotations{Title: "Save a listening report", DestructiveHint: boolp(true), OpenWorldHint: boolp(false)},
		Description: "Store a listening report: a static website (index.html plus optional JS, CSS, SVG, images, fonts, audio) about the user's listening, " +
			"shown in the web UI of the app and shareable by the user with a public link. Without id a new report is created; with id the existing one is " +
			"updated (all files replaced, or only the given files with keep_existing_files). Files: path relative (index.html is required), content as text " +
			"(encoding text, default) or base64 (encoding base64, for images/fonts). Limits: 200 files, 15 MB. " +
			"See the server instructions (Listening reports) for the sandbox rules. Returns the id and the URL of the report in the app (and the share link if sharing is on)."},
		t.saveReport)
	addTool(s, t, &mcp.Tool{Name: "list_listening_reports", Annotations: readLocal("List listening reports"),
		Description: "The user's stored listening reports, newest first: id, title, summary, period, cover image, created by (client), shared or not, number of files, size, created and updated time, URL in the app."},
		t.listReports)
	addTool(s, t, &mcp.Tool{Name: "get_listening_report", Annotations: readLocal("Get a listening report"),
		Description: "One listening report with its file list. With include_content the text files (HTML, JS, CSS, JSON, SVG) are returned with their content (max 2 MB in total), to change and save them again with save_listening_report. Binary files only with their size."},
		t.getReport)
}

type reportFileIn struct {
	Path     string `json:"path" jsonschema:"Relative path inside the report, e.g. index.html, app.js, img/cover.svg"`
	Content  string `json:"content" jsonschema:"File content: text, or base64 when encoding is base64"`
	Encoding string `json:"encoding,omitempty" jsonschema:"text (default) or base64"`
}

type saveReportIn struct {
	ID                string         `json:"id,omitempty" jsonschema:"Id of an existing report to update; empty creates a new one"`
	Title             string         `json:"title,omitempty" jsonschema:"Title, e.g. Listening report 2026 (required for a new report, max 120 characters)"`
	Summary           string         `json:"summary,omitempty" jsonschema:"One or two sentences for the card in the app and the link preview (max 500 characters)"`
	PeriodFrom        string         `json:"period_from,omitempty" jsonschema:"First day of the covered period, YYYY-MM-DD"`
	PeriodTo          string         `json:"period_to,omitempty" jsonschema:"Last day of the covered period, YYYY-MM-DD"`
	CoverImageURL     string         `json:"cover_image_url,omitempty" jsonschema:"https image for the card and the link preview, e.g. an image_url of the top artist"`
	Files             []reportFileIn `json:"files" jsonschema:"The files; index.html is required (unless keep_existing_files keeps it)"`
	KeepExistingFiles bool           `json:"keep_existing_files,omitempty" jsonschema:"On update: keep stored files that are not in files (default false: replace all files)"`
}

type reportOut struct {
	*reports.Report
	AppURL string `json:"app_url"`
}

func (t *tools) reportOut(w *reports.Report) reportOut {
	return reportOut{Report: w, AppURL: t.d.Reports.AppURL(w.ID)}
}

func reportErr(err error) error {
	var ie *reports.InputError
	switch {
	case errors.Is(err, reports.ErrNotFound):
		return userErrorf("listening report not found; use list_listening_reports for the ids")
	case errors.As(err, &ie):
		return userErrorf("%s", ie.Msg)
	}
	return err
}

func (t *tools) saveReport(ctx context.Context, c *caller, in saveReportIn) (any, error) {
	files := make([]reports.File, 0, len(in.Files))
	for _, f := range in.Files {
		var data []byte
		switch strings.ToLower(f.Encoding) {
		case "", "text", "utf-8", "utf8":
			data = []byte(f.Content)
		case "base64":
			b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(f.Content))
			if err != nil {
				return nil, userErrorf("file %q: invalid base64", f.Path)
			}
			data = b
		default:
			return nil, userErrorf("file %q: encoding text or base64 expected, got %q", f.Path, f.Encoding)
		}
		files = append(files, reports.File{Path: f.Path, Data: data})
	}
	client := t.d.Reports.ClientName(ctx, c.grantID)
	if client == "" {
		client = "KI"
	}
	meta := reports.Meta{Title: in.Title, Summary: in.Summary, PeriodFrom: in.PeriodFrom, PeriodTo: in.PeriodTo,
		CoverURL: in.CoverImageURL, CreatedBy: client}
	w, err := t.d.Reports.Save(ctx, c.user.ID, strings.TrimSpace(in.ID), meta, files, in.KeepExistingFiles)
	if err != nil {
		return nil, reportErr(err)
	}
	out := map[string]any{"report": t.reportOut(w),
		"note": "Stored. The user finds it in the app under Listening reports (app_url) and can share it there."}
	return out, nil
}

func (t *tools) listReports(ctx context.Context, c *caller, _ noIn) (any, error) {
	list, err := t.d.Reports.List(ctx, c.user.ID)
	if err != nil {
		return nil, err
	}
	out := make([]reportOut, 0, len(list))
	for _, w := range list {
		out = append(out, t.reportOut(w))
	}
	return map[string]any{"reports": out}, nil
}

type getReportIn struct {
	ID             string `json:"id" jsonschema:"Id of the report (see list_listening_reports)"`
	IncludeContent bool   `json:"include_content,omitempty" jsonschema:"Return the content of text files (default false: file list only)"`
}

type reportFileOut struct {
	Path        string `json:"path"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	Content     string `json:"content,omitempty"`
	Omitted     string `json:"omitted,omitempty"`
}

func (t *tools) getReport(ctx context.Context, c *caller, in getReportIn) (any, error) {
	id := strings.TrimSpace(in.ID)
	if id == "" {
		return nil, userErrorf("id is required")
	}
	w, err := t.d.Reports.Get(ctx, c.user.ID, id)
	if err != nil {
		return nil, reportErr(err)
	}
	var files []reportFileOut
	if in.IncludeContent {
		list, err := t.d.Reports.FileContents(ctx, c.user.ID, id)
		if err != nil {
			return nil, err
		}
		budget := maxTextReturn
		for _, f := range list {
			o := reportFileOut{Path: f.Path, ContentType: f.ContentType, Size: int64(len(f.Data))}
			switch {
			case !reports.IsText(f.ContentType):
				o.Omitted = "binary file"
			case len(f.Data) > budget:
				o.Omitted = "text limit of this answer reached"
			default:
				o.Content = string(f.Data)
				budget -= len(f.Data)
			}
			files = append(files, o)
		}
	} else {
		list, err := t.d.Reports.Files(ctx, c.user.ID, id)
		if err != nil {
			return nil, err
		}
		for _, f := range list {
			files = append(files, reportFileOut{Path: f.Path, ContentType: f.ContentType, Size: f.Size})
		}
	}
	return map[string]any{"report": t.reportOut(w), "files": files}, nil
}
