package oauth

// The authorization endpoint: the library validates the request and answers it,
// in between the person logs in with Spotify and approves it on our page.

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"authelia.com/provider/oauth2"
	"golang.org/x/net/xsrftoken"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/httpapi"
	"github.com/Federico-Baldan/your_spoti-plusplus/web"
)

// consentParameters are the request parameters the consent form carries, and
// that its CSRF token is bound to.
var consentParameters = []string{"response_type", "client_id", "redirect_uri", "code_challenge", "code_challenge_method", "state", "scope", "resource"}

func consentFields(form url.Values) url.Values {
	fields := url.Values{}
	for _, k := range consentParameters {
		if v := form.Get(k); v != "" {
			fields.Set(k, v)
		}
	}
	return fields
}

// readRequest validates an authorization request. It returns false after
// answering a refused one.
func (s *Server) readRequest(w http.ResponseWriter, r *http.Request) (oauth2.AuthorizeRequester, bool) {
	ctx := r.Context()
	if err := dropIgnoredScopes(r); err != nil {
		s.refuseRequest(w, r, nil, oauth2.ErrInvalidRequest.WithDebugError(err))
		return nil, false
	}
	ar, err := s.provider.NewAuthorizeRequest(ctx, r)
	if err == nil {
		// The library checks these only when it issues the code; the person
		// should not be asked to approve a request that will fail.
		err = s.config.GetResourceStrategy(ctx)(ar.GetClient().GetResource(), ar.GetRequestedResource())
		if err == nil {
			err = s.config.GetAudienceStrategy(ctx)(ar.GetClient().GetAudience(), ar.GetRequestedAudience())
		}
	}
	if err != nil {
		s.refuseRequest(w, r, ar, err)
		return nil, false
	}
	return ar, true
}

// refuseRequest shows an error page, or redirects with the error. It redirects
// only to a client that this admin has authorized before: anybody can register
// one, and a link with a broken request would otherwise forward visitors
// anywhere (RFC 9700 4.11.2).
func (s *Server) refuseRequest(w http.ResponseWriter, r *http.Request, ar oauth2.AuthorizeRequester, err error) {
	s.logRefusal("authorize", err)
	rfc := oauth2.ErrorToRFC6749Error(err)
	if rfc.CodeField >= http.StatusInternalServerError {
		s.page(w, r, http.StatusInternalServerError, txtError, txtInternal)
		return
	}
	if ar != nil && ar.IsRedirectURIValid() {
		if s.authorizedBefore(r, ar.GetClient().GetID()) {
			s.sendError(w, r, ar, err)
			return
		}
		d := rfc.GetDescription()
		s.page(w, r, http.StatusBadRequest, txtNoConnection, text{
			"Die Anfrage des MCP-Clients ist ungültig: " + d,
			"The request of the MCP client is invalid: " + d,
			"La richiesta del client MCP non è valida: " + d})
		return
	}
	message := text{"Die redirect_uri ist für diesen Client nicht registriert.", "The redirect_uri is not registered for this client.", "Il redirect_uri non è registrato per questo client."}
	switch {
	case r.FormValue("client_id") == "":
		message = text{"Der Parameter client_id fehlt.", "The parameter client_id is missing.", "Manca il parametro client_id."}
	case errors.Is(err, oauth2.ErrInvalidClient):
		message = text{"Unbekannter Client. Bitte die Verbindung im MCP-Client neu einrichten.", "Unknown client. Please set up the connection in the MCP client again.", "Client sconosciuto. Configura di nuovo il collegamento nel client MCP."}
	}
	s.page(w, r, http.StatusBadRequest, txtNoConnection, message)
}

// redirectPolicy lets the library send an error to the redirect URI only where
// sendError asked for it.
type redirectPolicy struct{}

type trustedRedirectKey struct{}

func (redirectPolicy) TrustAuthorizeErrorRedirectURI(ctx context.Context, _ oauth2.AuthorizeRequester, _ error) bool {
	trusted, _ := ctx.Value(trustedRedirectKey{}).(bool)
	return trusted
}

func (s *Server) sendError(w http.ResponseWriter, r *http.Request, ar oauth2.AuthorizeRequester, err error) {
	s.provider.WriteAuthorizeError(context.WithValue(r.Context(), trustedRedirectKey{}, true), w, ar, err)
}

// authorizedBefore reports whether the request comes from an admin who has a
// grant for the client.
func (s *Server) authorizedBefore(r *http.Request, clientID string) bool {
	id, err := s.auth.Resolve(r, false)
	if err != nil || id == nil || !id.User.Admin {
		return false
	}
	var ok bool
	err = s.pool.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM oauth_grants
		WHERE client_id = $1 AND user_id = $2 AND revoked_at IS NULL)`, clientID, id.User.ID).Scan(&ok)
	return err == nil && ok
}

// admin returns the logged-in admin and the session cookie. It returns false
// after sending everybody else to the login (and back to next) or a page.
func (s *Server) admin(w http.ResponseWriter, r *http.Request, next string, status int) (*auth.Identity, string, bool) {
	id, err := s.auth.Resolve(r, false)
	if err != nil {
		s.log.Error("oauth authorize: resolve session", "err", err)
		s.page(w, r, http.StatusInternalServerError, txtError, txtInternal)
		return nil, "", false
	}
	if id == nil {
		http.Redirect(w, r, auth.LoginURL(next), status)
		return nil, "", false
	}
	if !id.User.Admin {
		s.page(w, r, http.StatusForbidden, txtForbidden, txtAdminsOnly)
		return nil, "", false
	}
	cookie, err := s.auth.RequestSession(r)
	if err != nil { // Resolve found the session through this cookie
		s.log.Error("oauth authorize: session cookie", "err", err)
		s.page(w, r, http.StatusInternalServerError, txtError, txtInternal)
		return nil, "", false
	}
	return id, cookie.Value, true
}

// handleAuthorize starts the authorization: login (Spotify), admin check,
// consent page.
func (s *Server) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	ar, ok := s.readRequest(w, r)
	if !ok {
		return
	}
	id, session, ok := s.admin(w, r, r.URL.RequestURI(), http.StatusFound)
	if !ok {
		return
	}
	lang := httpapi.Lang(r)
	var name string
	if c, ok := ar.GetClient().(*client); ok {
		name = c.name
	}
	if name == "" {
		name = text{"Unbenannter Client", "Unnamed client", "Client senza nome"}.in(lang)
	}
	host, lookalike := redirectHost(ar.GetRedirectURI().String())
	fields := consentFields(ar.GetRequestForm())
	s.render(w, http.StatusOK, "consent", map[string]any{
		"Lang":         lang,
		"Title":        consentTexts[lang].Title,
		"T":            consentTexts[lang],
		"ClientName":   name,
		"RedirectHost": host,
		"Lookalike":    lookalike,
		"UserName":     id.User.Username,
		"Fields":       fields,
		"CSRF":         xsrftoken.Generate(s.consentKey, session, fields.Encode()),
	})
}

// handleConsent is the form POST of the consent page.
func (s *Server) handleConsent(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		s.page(w, r, http.StatusBadRequest, text{"Ungültige Anfrage", "Invalid request", "Richiesta non valida"},
			text{"Das Formular konnte nicht gelesen werden.", "The form could not be read.", "Impossibile leggere il modulo."})
		return
	}
	ar, ok := s.readRequest(w, r)
	if !ok {
		return
	}
	fields := consentFields(ar.GetRequestForm())
	id, session, ok := s.admin(w, r, "/oauth/authorize?"+fields.Encode(), http.StatusSeeOther)
	if !ok {
		return
	}
	// Bound to the session and to every parameter shown on the page.
	if !xsrftoken.ValidFor(r.PostForm.Get("csrf"), s.consentKey, session, fields.Encode(), consentTTL) {
		s.page(w, r, http.StatusBadRequest, text{"Anfrage abgelaufen", "Request expired", "Richiesta scaduta"},
			text{"Die Bestätigung ist abgelaufen oder ungültig. Bitte die Verbindung im MCP-Client erneut starten.",
				"The confirmation has expired or is invalid. Please start the connection in the MCP client again.", "La conferma è scaduta o non è valida. Avvia di nuovo il collegamento nel client MCP."})
		return
	}
	if r.PostForm.Get("action") != "allow" {
		s.log.Info("oauth consent denied", "client_id", ar.GetClient().GetID(), "user", id.User.ID)
		s.sendError(w, r, ar, oauth2.ErrAccessDenied.WithHint("The user denied the request."))
		return
	}
	ar.GrantScope(ScopeMCP)
	ar.GrantResource(s.ResourceURL())
	response, err := s.issueCode(r.Context(), ar, id.User.ID)
	if err != nil {
		s.logRefusal("authorize", err)
		s.sendError(w, r, ar, err)
		return
	}
	s.log.Info("oauth consent granted", "client_id", ar.GetClient().GetID(), "user", id.User.ID)
	s.provider.WriteAuthorizeResponse(r.Context(), w, ar, response)
}

// issueCode lets the library create the code, all or nothing.
func (s *Server) issueCode(ctx context.Context, ar oauth2.AuthorizeRequester, userID string) (oauth2.AuthorizeResponder, error) {
	var response oauth2.AuthorizeResponder
	err := s.store.inTx(ctx, func(ctx context.Context) (err error) {
		response, err = s.provider.NewAuthorizeResponse(ctx, ar, &oauth2.DefaultSession{Subject: userID})
		return err
	})
	return response, err
}

// ---------- HTML ----------

// text is a user-visible text in German, English and Italian.
type text struct{ de, en, it string }

// in returns the text in lang ("de", "en" or "it", see httpapi.Lang).
func (t text) in(lang string) string {
	switch lang {
	case "de":
		return t.de
	case "it":
		return t.it
	}
	return t.en
}

var (
	txtNoConnection = text{"Verbindung nicht möglich", "Connection not possible", "Connessione non possibile"}
	txtError        = text{"Fehler", "Error", "Errore"}
	txtInternal     = text{"Interner Fehler, bitte später erneut versuchen.", "Internal error, please try again later.", "Errore interno, riprova più tardi."}
	txtForbidden    = text{"Keine Berechtigung", "No permission", "Permesso negato"}
	txtAdminsOnly   = text{"Nur Admins können MCP-Clients verbinden.", "Only admins can connect MCP clients.", "Solo gli amministratori possono collegare client MCP."}
)

// consentText are the texts of the consent page.
type consentText struct {
	Title, Wants, Redirect, SignedInAs, MayDo string
	Abilities                                 []string
	Revoke, Deny, Allow                       string
	SelfRegistered, NonASCII                  string
}

var consentTexts = map[string]consentText{
	"de": {
		Title:      "MCP-Client verbinden",
		Wants:      "möchte auf dein your_spoti++-Konto zugreifen.",
		Redirect:   "Weiterleitung",
		SignedInAs: "Angemeldet als",
		MayDo:      "Der Client darf dann:",
		Abilities:  []string{"deine Hörstatistiken lesen,", "Hörberichte erstellen und ändern, auch geteilte,", "Superlikes und Song-Kontexte lesen und ändern,", "Playlists und Lieblingssongs lesen und ändern,", "die Wiedergabe steuern."},
		Revoke:     "Du kannst den Zugriff jederzeit in den Einstellungen widerrufen.",
		Deny:       "Ablehnen",
		Allow:      "Erlauben",

		SelfRegistered: "Der Client hat sich selbst angemeldet: Sein Name ist nicht geprüft. Erlaube nur, wenn du die Verbindung gerade selbst gestartet hast und die Weiterleitung passt.",
		NonASCII:       "Achtung: Die Adresse enthält Zeichen aus anderen Alphabeten (xn--). Sie kann eine bekannte Adresse nachahmen.",
	},
	"en": {
		Title:      "Connect MCP client",
		Wants:      "wants to access your your_spoti++ account.",
		Redirect:   "Redirect",
		SignedInAs: "Signed in as",
		MayDo:      "The client can then:",
		Abilities:  []string{"read your listening statistics,", "create and change listening reports, shared ones included,", "read and change superlikes and song contexts,", "read and change playlists and liked songs,", "control playback."},
		Revoke:     "You can revoke access at any time in the settings.",
		Deny:       "Deny",
		Allow:      "Allow",

		SelfRegistered: "This client registered itself: its name is not verified. Allow it only if you have just started the connection yourself and the redirect address is right.",
		NonASCII:       "Careful: the address contains characters of other alphabets (xn--). It may imitate a well-known one.",
	},
	"it": {
		Title:      "Collega un client MCP",
		Wants:      "vuole accedere al tuo account your_spoti++.",
		Redirect:   "Reindirizzamento",
		SignedInAs: "Accesso effettuato come",
		MayDo:      "Il client potrà:",
		Abilities:  []string{"leggere le tue statistiche di ascolto,", "creare e modificare resoconti di ascolto, anche quelli condivisi,", "leggere e modificare Superlike e contesti dei brani,", "leggere e modificare playlist e brani che ti piacciono,", "controllare la riproduzione."},
		Revoke:     "Puoi revocare l'accesso in qualsiasi momento nelle impostazioni.",
		Deny:       "Rifiuta",
		Allow:      "Consenti",

		SelfRegistered: "Il client si è registrato da solo: il suo nome non è verificato. Consenti solo se hai appena avviato tu il collegamento e l'indirizzo di reindirizzamento è corretto.",
		NonASCII:       "Attenzione: l'indirizzo contiene caratteri di altri alfabeti (xn--). Può imitare un indirizzo noto.",
	},
}

// page shows a message page in the language of the request.
func (s *Server) page(w http.ResponseWriter, r *http.Request, status int, title, message text) {
	lang := httpapi.Lang(r)
	s.render(w, status, "message", map[string]any{"Lang": lang, "Title": title.in(lang), "Message": message.in(lang)})
}

func (s *Server) render(w http.ResponseWriter, status int, name string, data map[string]any) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; font-src 'self'; img-src 'self'; frame-ancestors 'none'; base-uri 'none'")
	h.Set("X-Frame-Options", "DENY")
	lang, _ := data["Lang"].(string)
	data["CSS"], data["Credit"], data["Brand"] = web.PageCSS(), web.SpotifyCredit(lang), web.Brand()
	w.WriteHeader(status)
	if err := s.tmpl.ExecuteTemplate(w, name, data); err != nil {
		s.log.Error("oauth: render page", "template", name, "err", err)
	}
}

const pagesTemplate = `{{define "head"}}<!DOCTYPE html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="referrer" content="no-referrer">
<link rel="icon" type="image/svg+xml" href="/favicon.svg">
<title>{{.Title}} · your_spoti++</title>
<style>{{.CSS}}
body{min-height:100vh;display:flex;flex-direction:column;padding:1.5rem 1rem}
main{width:100%;max-width:30rem;margin:auto;display:flex;flex-direction:column;gap:1rem;padding:2rem 0}
header,.credit{width:100%;max-width:30rem;margin:0 auto}
header{display:flex;align-items:center;min-height:2.75rem}
section{border-top:2px solid var(--rule);padding-top:1rem;display:flex;flex-direction:column;gap:1rem}
dl{margin:0;display:grid;grid-template-columns:auto minmax(0,1fr);column-gap:1rem}
dt,dd{margin:0;padding:.625rem 0;border-top:1px solid var(--border)}
dt{color:var(--muted)}
dd{overflow-wrap:anywhere;font-weight:600}
ul{margin:0;padding:0;list-style:none}
li{padding:.625rem 0;border-top:1px solid var(--border)}
li:last-child{border-bottom:1px solid var(--border)}
.actions{display:flex;flex-wrap:wrap;gap:.75rem}
button{flex:1 1 10rem;min-height:3rem;padding:.5rem 1rem;border-radius:4px;font:inherit;font-weight:700;cursor:pointer;border:1px solid var(--input);background:transparent;color:var(--foreground)}
button:hover{background:var(--accent)}
button.primary{background:var(--primary);border-color:var(--primary);color:var(--on-primary)}
button.primary:hover{background:var(--primary-hover)}
</style>
</head>
<body>
<header>{{.Brand}}</header>
<main>
<section>
{{end}}
{{define "foot"}}</section>
</main>
{{.Credit}}
</body>
</html>
{{end}}
{{define "message"}}{{template "head" .}}
<h1>{{.Title}}</h1>
<p>{{.Message}}</p>
{{template "foot" .}}{{end}}
{{define "consent"}}{{template "head" .}}
<h1>{{.Title}}</h1>
<p><strong>{{.ClientName}}</strong> {{.T.Wants}}</p>
<dl>
<dt>Client</dt><dd>{{.ClientName}}</dd>
<dt>{{.T.Redirect}}</dt><dd>{{.RedirectHost}}</dd>
<dt>{{.T.SignedInAs}}</dt><dd>{{.UserName}}</dd>
</dl>
{{if .Lookalike}}<p><strong>{{.T.NonASCII}}</strong></p>
{{end}}<p>{{.T.SelfRegistered}}</p>
<p>{{.T.MayDo}}</p>
<ul>
{{range .T.Abilities}}<li>{{.}}</li>
{{end}}</ul>
<p>{{.T.Revoke}}</p>
<form method="post" action="/oauth/authorize">
{{range $k, $v := .Fields}}<input type="hidden" name="{{$k}}" value="{{index $v 0}}">
{{end}}<input type="hidden" name="csrf" value="{{.CSRF}}">
<div class="actions">
<button type="submit" name="action" value="deny">{{.T.Deny}}</button>
<button type="submit" name="action" value="allow" class="primary">{{.T.Allow}}</button>
</div>
</form>
{{template "foot" .}}{{end}}`
