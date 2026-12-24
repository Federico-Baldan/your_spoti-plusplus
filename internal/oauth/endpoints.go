package oauth

// The token (RFC 6749), revocation (RFC 7009) and registration (RFC 7591)
// endpoints: the library's handlers, behind this server's limits.

import (
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"authelia.com/provider/oauth2"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/metrics"
)

// Registration is open to everybody, so it is bounded: per address, in total,
// and by the number of clients nobody has authorized (see CreateClient).
// Behind a reverse proxy all requests share one address: a real client
// registers once, so this is still far more than it needs.
const (
	registerBurst      = 20
	registerEvery      = registerEveryTotal * 6
	registerBurstTotal = 60
	registerEveryTotal = 10 * time.Second
	maxUnusedClients   = 100
)

// unusedClient selects clients of alias c without an authorization, past or
// running. Deleting a client deletes its codes, grants and tokens.
const unusedClient = `NOT EXISTS (SELECT 1 FROM oauth_grants g WHERE g.client_id = c.id)
	AND NOT EXISTS (SELECT 1 FROM oauth_codes o WHERE o.client_id = c.id AND o.expires_at > now())`

// clientAddress is the key of a request for the rate limit: the address, for
// IPv6 its /64.
func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
		return ip.Mask(net.CIDRMask(64, 128)).String()
	}
	return host
}

// logRefusal records why a request was refused; the client only learns what the
// standards allow.
func (s *Server) logRefusal(endpoint string, err error) {
	rfc := oauth2.ErrorToRFC6749Error(err)
	log := s.log.Debug
	if rfc.CodeField >= http.StatusInternalServerError {
		log = s.log.Error
	}
	log("oauth: request refused", "endpoint", endpoint, "error", rfc.ErrorField, "debug", rfc.DebugField)
}

// ignoredScopes are standard scopes that clients may ask for and that mean
// nothing here: refresh tokens are issued anyway and there is no OpenID
// Connect. RFC 6749 section 3.3 lets the server ignore them; the grant and the
// token response say "mcp". Every other scope is refused.
var ignoredScopes = []string{"offline_access", "openid", "profile", "email"}

// dropIgnoredScopes removes them from the request before the library reads it,
// so that they are neither checked nor granted.
func dropIgnoredScopes(r *http.Request) error {
	if err := r.ParseForm(); err != nil {
		return err
	}
	ignored := func(scope string) bool { return scope == "" || slices.Contains(ignoredScopes, scope) }
	for _, form := range []url.Values{r.Form, r.PostForm} {
		for i, value := range form["scope"] {
			form["scope"][i] = strings.Join(slices.DeleteFunc(strings.Split(value, " "), ignored), " ")
		}
	}
	return nil
}

func (s *Server) handleToken(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := dropIgnoredScopes(r); err != nil {
		refused := oauth2.ErrInvalidRequest.WithHint("The request body could not be read.").WithDebugError(err)
		s.logRefusal("token", refused)
		s.provider.WriteAccessError(ctx, w, oauth2.NewAccessRequest(&oauth2.DefaultSession{}), refused)
		return
	}
	request, err := s.provider.NewAccessRequest(ctx, r, &oauth2.DefaultSession{})
	if err != nil {
		s.logRefusal("token", err)
		s.provider.WriteAccessError(ctx, w, request, err)
		return
	}
	response, err := s.provider.NewAccessResponse(ctx, request)
	if err != nil {
		s.logRefusal("token", err)
		s.provider.WriteAccessError(ctx, w, request, err)
		return
	}
	// One of the two grant types: nothing else gets this far.
	metrics.OAuthTokens.WithLabelValues(strings.Join(request.GetGrantTypes(), " ")).Inc()
	// Token types are case-insensitive (RFC 6749 section 5.1), but clients that
	// compare them exactly expect this spelling.
	response.SetTokenType("Bearer")
	s.provider.WriteAccessResponse(ctx, w, request, response)
}

// handleRevoke: revoking a refresh token ends the whole grant, revoking an
// access token only that access.
func (s *Server) handleRevoke(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	err := s.provider.NewRevocationRequest(ctx, r)
	if err != nil {
		s.logRefusal("revoke", err)
	}
	s.provider.WriteRevocationResponse(ctx, w, err)
}

// handleRegister is dynamic client registration. It is open unless
// MCP_REGISTRATION=false; only admin users can authorize a client afterwards.
func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	refuse := func(err error) {
		s.logRefusal("register", err)
		s.provider.WriteRFC7591ClientRegistrationError(ctx, w, nil, nil, err)
	}
	if s.cfg.RegistrationOff {
		refuse(oauth2.ErrAccessDenied.WithHint("Registration of new clients is switched off on this server (MCP_REGISTRATION)."))
		return
	}
	// The address first: one caller cannot use up the total.
	if !s.registrations.Allow(clientAddress(r)) || !s.allRegistrations.Allow("") {
		w.Header().Set("Retry-After", "60")
		refuse(oauth2.ErrTemporarilyUnavailable.WithHint("Too many registrations, try again later.").WithCode(http.StatusTooManyRequests))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	request, err := s.provider.NewRFC7591ClientRegistrationRequest(ctx, r)
	if err != nil {
		refuse(err)
		return
	}
	reduceMetadata(request.GetMetadata())
	response, err := s.provider.NewRFC7591ClientRegistrationResponse(ctx, request)
	if err != nil {
		refuse(err)
		return
	}
	// There is no client configuration endpoint (RFC 7592).
	response.SetRegistrationAccessToken("")
	response.SetRegistrationClientURI("")
	s.log.Info("oauth client registered", "client_id", response.ToMap()["client_id"],
		"name", response.GetMetadata().ClientName, "redirect_uris", response.GetMetadata().RedirectURIs)
	s.provider.WriteRFC7591ClientRegistrationResponse(ctx, w, request, response)
}
