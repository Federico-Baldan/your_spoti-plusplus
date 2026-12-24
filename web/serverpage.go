package web

import (
	_ "embed" // the official Spotify logo files
	"html/template"
	"io/fs"
	"strings"
)

// The pages the server renders itself (OAuth consent, shared report) use the
// design of the app: the same tokens (src/index.css), the same font and the
// same Spotify credit. They run without JavaScript under a strict CSP, so
// everything but the font is inline.

//go:embed src/assets/brand/symbol.svg
var symbol string

//go:embed src/assets/spotify/Full_Logo_Black_RGB.svg
var spotifyLogoBlack string

//go:embed src/assets/spotify/Full_Logo_White_RGB.svg
var spotifyLogoWhite string

const pageTokens = `:root{color-scheme:light dark;--background:#eef3f2;--foreground:#0a2a2b;--card:#f7f9f8;--muted:#476260;--accent:#dce7e5;--primary:#0a6a6f;--primary-hover:#085a5e;--on-primary:#fff;--ring:#2d6f8a;--bad:#a5333b;--border:#0a2a2b21;--rule:#2f5254;--input:#6b8886}
@media (prefers-color-scheme:dark){:root{--background:#031716;--foreground:#e3eeed;--card:#072a2b;--muted:#9db7b7;--accent:#12393c;--primary:#0c969c;--primary-hover:#17a8ae;--on-primary:#031716;--ring:#6ba3be;--bad:#f09a96;--border:#e3eeed1c;--rule:#5f8688;--input:#57807f}}
*{box-sizing:border-box}
body{margin:0;background:var(--background);color:var(--foreground);font:16px/1.5 "Schibsted Grotesk Variable",ui-sans-serif,system-ui,sans-serif;-webkit-font-smoothing:antialiased}
h1{margin:0;font-weight:800;letter-spacing:-.018em;font-size:1.875rem;line-height:1.1;text-wrap:balance;overflow-wrap:anywhere}
p{margin:0}
a{color:inherit}
:focus-visible{outline:2px solid var(--ring);outline-offset:2px}
.wordmark{display:inline-flex;align-items:center;gap:.375rem;font-weight:850;letter-spacing:-.02em;font-size:1.3125rem;line-height:1;white-space:nowrap}
.wordmark svg{width:1.75rem;height:1.75rem}
.wordmark span{display:inline-block;transform:translateY(-.12em)}
.meta{color:var(--muted);font-size:.875rem}
.credit{display:flex;flex-wrap:wrap;align-items:center;gap:.25rem .75rem;border-top:1px solid var(--border);color:var(--muted);font-size:.875rem}
.credit a{display:inline-block;padding:.75rem 0}
.credit svg{display:block;width:92px;height:auto}
.credit .on-dark{display:none}
@media (prefers-color-scheme:dark){.credit .on-light{display:none}.credit .on-dark{display:block}}
`

// Brand returns the lockup of the header: the symbol (the same file the app
// uses) and the name.
func Brand() template.HTML {
	//nolint:gosec // the embedded symbol file and a constant text
	return template.HTML(`<span class="wordmark" translate="no">` +
		strings.Replace(strings.TrimSpace(symbol), "<svg", `<svg aria-hidden="true"`, 1) +
		`<span>your_spoti++</span></span>`)
}

// PageCSS returns the styles of a server-rendered page: font and tokens.
// Without a built frontend the system font is used.
func PageCSS() template.CSS {
	css := pageTokens
	if m, err := fs.Glob(Dist(), "assets/schibsted-grotesk-latin-wght-normal-*.woff2"); err == nil && len(m) > 0 {
		css = `@font-face{font-family:"Schibsted Grotesk Variable";font-style:normal;font-weight:400 900;font-display:swap;src:url("/` + m[0] + `") format("woff2")}` + "\n" + css
	}
	return template.CSS(css) //nolint:gosec // constant text and a file name of the build
}

// inlineSVG turns a logo file into an inline element. Its class rule would
// apply to both logos in one page, so the fill moves onto the paths.
func inlineSVG(file, fill string) string {
	if i := strings.Index(file, "<svg"); i > 0 {
		file = file[i:]
	}
	if a, b := strings.Index(file, "<defs>"), strings.Index(file, "</defs>"); a >= 0 && b > a {
		file = file[:a] + file[b+len("</defs>"):]
	}
	file = strings.Replace(file, ` id="Layer_1"`, "", 1)
	return strings.ReplaceAll(file, `class="cls-1"`, `fill="`+fill+`"`)
}

// SpotifyCredit returns the attribution footer in lang ("de", "en" or "it").
func SpotifyCredit(lang string) template.HTML {
	text, home := "Music data and artwork from", "Spotify, opens spotify.com"
	switch lang {
	case "de":
		text, home = "Musikdaten und Cover von", "Spotify, öffnet spotify.com"
	case "it":
		text, home = "Dati musicali e copertine da", "Spotify, apre spotify.com"
	}
	//nolint:gosec // constant texts and the embedded logo files
	return template.HTML(`<footer class="credit"><span>` + text + `</span>` +
		`<a href="https://www.spotify.com" target="_blank" rel="noreferrer" aria-label="` + home + `">` +
		`<span class="on-light" aria-hidden="true">` + inlineSVG(spotifyLogoBlack, "#000") + `</span>` +
		`<span class="on-dark" aria-hidden="true">` + inlineSVG(spotifyLogoWhite, "#fff") + `</span></a></footer>`)
}
