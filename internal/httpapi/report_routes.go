package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/reports"
	"github.com/Federico-Baldan/your_spoti-plusplus/web"
)

// reportSandboxFlags are the sandbox flags of the report content (CSP and
// iframe attribute).
//
// Without REPORTS_URL the content is served under BASE_URL: the sandbox
// without allow-same-origin gives it an opaque origin, so its scripts cannot
// read cookies, use the session or call the API of the app. Chromium then
// blocks encrypted-media for nested players (Spotify embed does not play).
//
// With REPORTS_URL the content has its own host. It keeps its origin there
// (allow-same-origin) when its scripts cannot plant the app's cookies (see
// config.ReportsOwnOrigin); the app cookie is host-only and the API rejects
// cross-origin writes (see blockCrossOriginWrites in cmd/app).
const reportSandboxFlags = "allow-scripts allow-popups allow-popups-to-escape-sandbox allow-downloads allow-modals"

// reportContentCSP: external https resources (Spotify images and players,
// fonts, script CDNs) are allowed.
func (a *API) reportContentCSP() string {
	ancestors, own := "'self'", a.Cfg.BaseURL
	if a.reportsSeparate() {
		ancestors, own = a.Cfg.BaseURL, a.Cfg.ReportsURL
	}
	// WebKit matches 'self' against the origin of the document, which the
	// sandbox takes away: name the origin too, or a report's own scripts,
	// styles and images do not load in Safari over plain HTTP.
	self := "'self'"
	if u, err := url.Parse(own); err == nil && u.Host != "" {
		self += " " + u.Scheme + "://" + u.Host
	}
	return "sandbox " + a.iframeSandbox() + "; " +
		"default-src " + self + " https: data: blob: 'unsafe-inline' 'unsafe-eval'; " +
		"frame-ancestors " + ancestors + "; base-uri 'self'; form-action 'none'"
}

// iframeAllow passes media features on to iframes inside the report (e.g.
// the Spotify player, another origin).
const iframeAllow = "autoplay *; encrypted-media *; fullscreen *; clipboard-write *; picture-in-picture *"

// reportsSeparate reports whether report content has its own origin (REPORTS_URL).
func (a *API) reportsSeparate() bool { return a.Cfg != nil && a.Cfg.ReportsURL != "" }

// iframeSandbox is the sandbox attribute of the iframes that show a report
// (same flags as the CSP, as second layer).
func (a *API) iframeSandbox() string {
	if a.reportsSeparate() && a.Cfg.ReportsOwnOrigin() {
		return reportSandboxFlags + " allow-same-origin"
	}
	return reportSandboxFlags
}

// viewURL is the URL of the entry page of a report (fresh view token):
// absolute on the reports origin, else a path under BASE_URL.
func (a *API) viewURL(id string) string { return a.contentURL(a.Reports.ViewPath(id)) }

func (a *API) contentURL(path string) string {
	if a.reportsSeparate() {
		return a.Cfg.ReportsURL + path
	}
	return path
}

func (a *API) registerReports() {
	rt := a.Router
	rt.Handle("GET /api/reports", Logged, func(w http.ResponseWriter, r *http.Request) error {
		list, err := a.Reports.List(r.Context(), Me(r).User.ID)
		if err != nil {
			return err
		}
		return OK(w, list)
	})
	rt.Handle("GET /api/reports/{id}", Logged, a.reportDetail)
	rt.Handle("POST /api/reports/{id}/share", Logged, func(w http.ResponseWriter, r *http.Request) error {
		var body struct {
			Enabled bool `json:"enabled"`
		}
		if err := DecodeJSON(r, &body); err != nil {
			return err
		}
		wr, err := a.Reports.SetShared(r.Context(), Me(r).User.ID, r.PathValue("id"), body.Enabled)
		if err != nil {
			return reportError(err)
		}
		return OK(w, wr)
	})
	rt.Handle("DELETE /api/reports/{id}", Logged, func(w http.ResponseWriter, r *http.Request) error {
		if err := a.Reports.Delete(r.Context(), Me(r).User.ID, r.PathValue("id")); err != nil {
			return reportError(err)
		}
		return NoContent(w)
	})
	rt.Handle("POST /api/reports/upload", Logged, a.reportUpload)

	// sandboxed content and the public share page (outside /api)
	rt.Handle("GET /report-view/{token}/{file...}", Public, a.reportContent)
	rt.Handle("GET /r/{token}", Public, a.reportSharePage)
}

func reportError(err error) error {
	var ie *reports.InputError
	switch {
	case errors.Is(err, reports.ErrNotFound):
		return NotFound("listening report not found")
	case errors.As(err, &ie):
		return BadRequest("%s", ie.Msg)
	}
	return err
}

// reportDetail is a report with its files and the URL of its sandboxed content.
type reportDetail struct {
	*reports.Report
	ViewURL string             `json:"viewUrl"`
	Files   []reports.FileInfo `json:"files"`
}

func (a *API) reportDetail(w http.ResponseWriter, r *http.Request) error {
	uid := Me(r).User.ID
	wr, err := a.Reports.Get(r.Context(), uid, r.PathValue("id"))
	if err != nil {
		return reportError(err)
	}
	files, err := a.Reports.Files(r.Context(), uid, wr.ID)
	if err != nil {
		return err
	}
	return OK(w, reportDetail{Report: wr, ViewURL: a.viewURL(wr.ID), Files: files})
}

// reportUpload stores a ZIP upload (multipart field "file") as a new
// report, or replaces the files of an existing one (field "id"). Optional
// field "title"; default: <title> of index.html, else the file name.
func (a *API) reportUpload(w http.ResponseWriter, r *http.Request) error {
	AllowSlowBody(w, 10*time.Minute)
	r.Body = http.MaxBytesReader(w, r.Body, reports.MaxZipBytes+1<<20)
	mr, err := r.MultipartReader()
	if err != nil {
		return BadRequest("multipart body with field \"file\" expected")
	}
	var data []byte
	var id, title, fileName string
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return BadRequest("read upload: %v", err)
		}
		switch part.FormName() {
		case "file":
			fileName = part.FileName()
			data, err = io.ReadAll(io.LimitReader(part, reports.MaxZipBytes+1))
			if err == nil && len(data) > reports.MaxZipBytes {
				err = BadRequest("the ZIP file is larger than %d MB", reports.MaxZipBytes>>20)
			}
		case "id", "title":
			var b []byte
			b, err = io.ReadAll(io.LimitReader(part, 1024))
			if part.FormName() == "id" {
				id = strings.TrimSpace(string(b))
			} else {
				title = strings.TrimSpace(string(b))
			}
		}
		part.Close()
		if err != nil {
			var apiErr *Error
			if errors.As(err, &apiErr) {
				return apiErr
			}
			return BadRequest("read upload: %v", err)
		}
	}
	if data == nil {
		return BadRequest("no file in field \"file\"")
	}
	files, err := reports.ReadZip(data)
	if err != nil {
		return reportError(err)
	}
	if title == "" {
		title = reports.TitleOf(files)
	}
	if title == "" && id == "" {
		title = strings.TrimSuffix(path.Base(strings.ReplaceAll(fileName, "\\", "/")), path.Ext(fileName))
		if r := []rune(title); len(r) > reports.MaxTitleLen {
			title = string(r[:reports.MaxTitleLen])
		}
	}
	if title == "" && id == "" {
		title = "Listening report"
	}
	wr, err := a.Reports.Save(r.Context(), Me(r).User.ID, id, reports.Meta{Title: title, CreatedBy: "ZIP-Upload"}, files, false)
	if err != nil {
		return reportError(err)
	}
	return OK(w, wr)
}

// reportWriteWindow is how long a visitor has to take one file of a report:
// the file is held in memory until then (15 MB at most, 50 KB/s is enough).
const reportWriteWindow = 5 * time.Minute

// reportContent serves a file of a report for a valid view token, sandboxed.
func (a *API) reportContent(w http.ResponseWriter, r *http.Request) error {
	// With REPORTS_URL the content never runs on the origin of the app.
	if a.reportsSeparate() && !strings.EqualFold(r.Host, a.Cfg.ReportsHost()) {
		http.NotFound(w, r)
		return nil
	}
	// Shown in an iframe of the app, also the answers below ("link expired"):
	// the server's ban on framing does not apply here.
	w.Header().Del("X-Frame-Options")
	w.Header().Set("Content-Security-Policy", a.reportContentCSP())
	id, ok := a.Reports.CheckViewToken(r.PathValue("token"), time.Now())
	if !ok {
		var err error
		if id, ok, err = a.Reports.CheckSharedViewToken(r.Context(), r.PathValue("token"), time.Now()); err != nil {
			return err
		}
	}
	if !ok {
		http.Error(w, "This link has expired. Open the report again.", http.StatusForbidden)
		return nil
	}
	name := r.PathValue("file")
	if name == "" || strings.HasSuffix(name, "/") {
		name += reports.Index
	}
	p, err := reports.CleanPath(name)
	if err != nil {
		http.NotFound(w, r)
		return nil
	}
	f, mod, err := a.Reports.File(r.Context(), id, p)
	if errors.Is(err, reports.ErrNotFound) {
		http.NotFound(w, r)
		return nil
	}
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Referrer-Policy", "no-referrer") // the URL contains the view token
	h.Set("X-Robots-Tag", "noindex")
	h.Set("Content-Type", f.ContentType)
	h.Set("Cache-Control", "private, no-cache")
	sum := sha256.Sum256(f.Data)
	h.Set("ETag", `"`+hex.EncodeToString(sum[:16])+`"`)
	window := a.Router.WriteTimeout
	if window == 0 {
		window = reportWriteWindow
	}
	// fails only for writers without a connection (tests with a recorder)
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(window))
	http.ServeContent(w, r, p, mod, bytes.NewReader(f.Data))
	return nil
}

var sharePage = template.Must(template.New("share").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<meta name="robots" content="noindex">
<link rel="icon" type="image/svg+xml" href="/favicon.svg">
<title>{{.Title}}</title>
{{if .Description}}<meta name="description" content="{{.Description}}">{{end}}
<meta property="og:type" content="website">
<meta property="og:title" content="{{.Title}}">
{{if .Description}}<meta property="og:description" content="{{.Description}}">{{end}}
<meta property="og:url" content="{{.URL}}">
{{if .Image}}<meta property="og:image" content="{{.Image}}"><meta name="twitter:card" content="summary_large_image">{{end}}
<style>{{.CSS}}
html,body{height:100%}
body{display:flex;flex-direction:column;height:100vh;height:100dvh}
header{display:flex;flex-wrap:wrap;align-items:center;column-gap:1.5rem;row-gap:.25rem;padding:.75rem 1rem;border-bottom:2px solid var(--rule)}
header h1{font-size:1.375rem}
main{flex:1;min-height:0;display:flex;flex-direction:column}
iframe{flex:1;width:100%;border:0;background:#000}
.msg{margin:auto;width:100%;max-width:32rem;padding:2rem 1rem}
.msg p{margin-top:.75rem;color:var(--muted)}
.credit{padding:0 1rem}
</style>
</head>
<body>
<header>{{.Brand}}
{{if .ViewURL}}<h1>{{.Title}}</h1>{{if .Period}}<span class="meta">{{.Period}}</span>{{end}}{{end}}</header>
<main>
{{if .ViewURL}}<iframe src="{{.ViewURL}}" title="{{.Title}}" sandbox="{{.Sandbox}}" allow="{{.Allow}}" allowfullscreen></iframe>
{{else if eq .Lang "de"}}<div class="msg"><h1>Nicht gefunden</h1><p>Dieser Link ist ungültig oder wurde deaktiviert.</p></div>
{{- else if eq .Lang "it"}}<div class="msg"><h1>Non trovato</h1><p>Questo link non è valido o è stato disattivato.</p></div>
{{- else}}<div class="msg"><h1>Not found</h1><p>This link is invalid or has been disabled.</p></div>{{end}}
</main>
{{.Credit}}
</body>
</html>`))

// sharePeriod writes the report's days ("YYYY-MM-DD") the way lang does.
func sharePeriod(from, to *string, lang string) string {
	layout := "2 Jan 2006"
	switch lang {
	case "de":
		layout = "02.01.2006"
	case "it":
		layout = "02/01/2006"
	}
	var days []string
	for _, d := range []*string{from, to} {
		if d == nil {
			continue
		}
		if t, err := time.Parse(time.DateOnly, *d); err == nil {
			days = append(days, t.Format(layout))
		}
	}
	return strings.Join(days, " – ")
}

// reportSharePage is the public page of a shared report: a full screen
// iframe with the sandboxed content, plus Open Graph tags for link previews.
// Language: Accept-Language (see Lang).
func (a *API) reportSharePage(w http.ResponseWriter, r *http.Request) error {
	token := r.PathValue("token")
	info, err := a.Reports.GetShared(r.Context(), token)
	lang := Lang(r)
	data := map[string]any{"Lang": lang, "Title": "Listening report"}
	status := http.StatusOK
	switch {
	case errors.Is(err, reports.ErrNotFound):
		status = http.StatusNotFound
	case err != nil:
		return err
	default:
		desc := info.Summary
		if desc == "" {
			desc = "A music recap by " + info.Owner
			switch lang {
			case "de":
				desc = "Ein Musik-Rückblick von " + info.Owner
			case "it":
				desc = "Un riepilogo musicale di " + info.Owner
			}
		}
		data = map[string]any{
			"Lang": lang, "Title": info.Title, "Description": desc, "Image": info.CoverURL, "URL": info.ShareURL,
			"Period":  sharePeriod(info.PeriodFrom, info.PeriodTo, lang),
			"ViewURL": a.contentURL(a.Reports.SharedViewPath(info.ID, token)), "Sandbox": a.iframeSandbox(), "Allow": iframeAllow,
		}
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store") // contains a fresh view token
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Robots-Tag", "noindex")
	frameSrc := "'self'"
	if a.reportsSeparate() {
		frameSrc = a.Cfg.ReportsURL
	}
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; font-src 'self'; img-src 'self'; frame-src "+frameSrc+"; base-uri 'none'; form-action 'none'")
	data["CSS"], data["Credit"], data["Brand"] = web.PageCSS(), web.SpotifyCredit(lang), web.Brand()
	w.WriteHeader(status)
	return sharePage.Execute(w, data)
}
