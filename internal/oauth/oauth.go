// Package oauth is the OAuth 2.1 authorization server for MCP clients
// (ChatGPT, Claude): metadata, dynamic client registration, authorize
// (login with Spotify), token, revocation and the bearer check for /mcp.
//
// The protocol is authelia.com/provider/oauth2. This package holds what it
// leaves to the application: the PostgreSQL storage, the consent page with the
// user's session, the metadata documents, the registration limits and the list
// of connections in the settings.
package oauth

import (
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/compose"
	hoauth2 "authelia.com/provider/oauth2/handler/oauth2"
	"github.com/jackc/pgx/v5/pgxpool"
	mcpauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/config"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/db"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/httpapi"
	"github.com/Federico-Baldan/your_spoti-plusplus/internal/ratelimit"
)

const (
	codeTTL   = 10 * time.Minute
	accessTTL = time.Hour
	// A connection lasts at most this long, then it is approved again (OAuth
	// 2.1 section 4.3.1: a rotated refresh token does not outlive the first).
	refreshTTL = 180 * 24 * time.Hour
	consentTTL = 15 * time.Minute

	// ScopeMCP is the only scope: full access to the MCP tools.
	ScopeMCP = "mcp"

	maxRedirectURIs  = 10
	maxFormBytes     = 64 << 10
	lastUsedInterval = time.Minute
)

// Server is the authorization server.
type Server struct {
	cfg  *config.Config
	pool *pgxpool.Pool
	auth *auth.Service
	log  *slog.Logger
	tmpl *template.Template

	config     *oauth2.Config
	provider   oauth2.Provider
	store      *store
	consentKey string

	registrations, allRegistrations *ratelimit.Keyed
}

// New creates the authorization server.
func New(cfg *config.Config, pool *pgxpool.Pool, authSvc *auth.Service, log *slog.Logger) *Server {
	s := &Server{cfg: cfg, pool: pool, auth: authSvc, log: log, tmpl: template.Must(template.New("pages").Parse(pagesTemplate)),
		registrations:    ratelimit.NewKeyed(registerEvery, registerBurst),
		allRegistrations: ratelimit.NewKeyed(registerEveryTotal, registerBurstTotal)}
	s.store = &store{pool: pool, secretKey: cfg.SessionKey, resourceURL: s.ResourceURL()}
	s.consentKey = string(deriveKey(cfg.SessionKey, "consent"))
	s.config = s.libraryConfig()
	s.provider = compose.Compose(s.config, s.store,
		&compose.CommonStrategy{CoreStrategy: hoauth2.NewHMACCoreStrategy(s.config, "ys%s_")},
		compose.OAuth2AuthorizeExplicitFactory,
		compose.OAuth2RefreshTokenGrantFactory,
		compose.OAuth2TokenRevocationFactory,
		compose.OAuth2TokenIntrospectionFactory, // used by Protect, no endpoint
		compose.OAuth2PKCEFactory,               // after the authorize code handler
		compose.RFC7591ClientRegistrationFactory,
	)
	if err := compose.ValidateOAuth21Profile(context.Background(), s.config); err != nil {
		panic(fmt.Sprintf("oauth: invalid configuration: %v", err)) // a programming error
	}
	return s
}

// deriveKey gives every use of SESSION_KEY its own key.
func deriveKey(sessionKey, use string) []byte {
	key, err := hkdf.Key(sha256.New, []byte(sessionKey), nil, "your_spoti++ oauth "+use, 32)
	if err != nil {
		panic(err) // only for a length hkdf cannot produce
	}
	return key
}

func (s *Server) libraryConfig() *oauth2.Config {
	b := s.cfg.BaseURL
	c := &oauth2.Config{
		Issuer: b,
		EndpointURLs: oauth2.EndpointURLs{Authorization: b + "/oauth/authorize", Token: b + "/oauth/token",
			Revocation: b + "/oauth/revoke", Registration: b + "/oauth/register"},

		GlobalSecret:                          deriveKey(s.cfg.SessionKey, "token"),
		RFC7591ClientRegistrationGlobalSecret: deriveKey(s.cfg.SessionKey, "registration"),

		AuthorizeCodeLifespan: codeTTL,
		AccessTokenLifespan:   accessTTL,
		RefreshTokenLifespan:  refreshTTL,
		RefreshTokenScopes:    []string{}, // every grant gets a refresh token
		// Revoking an access token leaves the refresh token alone.
		RevokeRefreshTokensExplicit: true,

		ScopeStrategy:    oauth2.ExactScopeStrategy,
		ResourceStrategy: matchResource,
		// "state" is the client's CSRF protection; PKCE protects the code here.
		MinParameterEntropy: 1,

		TokenEndpointAuthMethods:      clientAuthMethods,
		RevocationEndpointAuthMethods: clientAuthMethods,
		ClientAuthenticationRealm:     "oauth",
		RedirectSecureChecker:         secureRedirect,
		AuthorizeErrorRedirectPolicy:  redirectPolicy{},

		RFC7591ClientRegistrationEndpointAuthStrategy: openRegistration{},
		RFC7591ClientRegistrationStrategy:             registrationStrategy{secretKey: s.cfg.SessionKey, resourceURL: s.ResourceURL()},
		RFC7591ClientRegistrationValidators:           []oauth2.ClientRegistrationValidator{registrationPolicy{}},
	}
	// PKCE with S256 for every client, the iss parameter, short codes.
	compose.ApplyOAuth21Profile(c)
	return c
}

// matchResource compares resource indicators (RFC 8707) exactly, ignoring a
// trailing slash.
func matchResource(allowed, requested []string) error {
	for _, r := range requested {
		if !containsResource(allowed, r) {
			// The value is not repeated: it would appear on our error page.
			return oauth2.ErrInvalidTarget.WithHint("Unknown resource.")
		}
	}
	return nil
}

func containsResource(list []string, resource string) bool {
	for _, v := range list {
		if strings.TrimRight(v, "/") == strings.TrimRight(resource, "/") {
			return true
		}
	}
	return false
}

// ResourceURL is the protected resource (RFC 8707 / RFC 9728): BASE_URL + "/mcp".
func (s *Server) ResourceURL() string { return s.cfg.BaseURL + "/mcp" }

// ResourceMetadataURL is the URL of the protected resource metadata of /mcp.
func (s *Server) ResourceMetadataURL() string {
	return s.cfg.BaseURL + "/.well-known/oauth-protected-resource/mcp"
}

// Register adds /.well-known/* and /oauth/* to the mux.
func (s *Server) Register(mux *http.ServeMux) {
	prm := cors(mcpauth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{
		Resource:               s.ResourceURL(),
		AuthorizationServers:   []string{s.cfg.BaseURL},
		BearerMethodsSupported: []string{"header"},
		ScopesSupported:        []string{ScopeMCP},
		ResourceName:           "your_spoti++",
	}))
	mux.Handle("/.well-known/oauth-protected-resource", prm)
	mux.Handle("/.well-known/oauth-protected-resource/mcp", prm)

	asm := cors(http.HandlerFunc(s.handleMetadata))
	for _, p := range []string{
		"/.well-known/oauth-authorization-server",
		"/.well-known/oauth-authorization-server/mcp",
		"/.well-known/openid-configuration",
		"/.well-known/openid-configuration/mcp",
		"/mcp/.well-known/openid-configuration",
		"/mcp/.well-known/oauth-authorization-server",
	} {
		mux.Handle(p, asm)
	}

	mux.HandleFunc("GET /oauth/authorize", s.handleAuthorize)
	mux.HandleFunc("POST /oauth/authorize", s.handleConsent)
	mux.Handle("/oauth/token", cors(postOnly(s.handleToken)))
	mux.Handle("/oauth/register", cors(postOnly(s.handleRegister)))
	mux.Handle("/oauth/revoke", cors(postOnly(s.handleRevoke)))
}

// handleMetadata serves the authorization server metadata (RFC 8414). The
// document is the library's type, filled here: its builder refuses an issuer
// without https, and a self-hosted BASE_URL may be plain http.
func (s *Server) handleMetadata(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, OPTIONS")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ctx, urls := r.Context(), s.config.EndpointURLs
	meta := oauth2.OAuth2AuthorizationServerMetadata{
		Issuer:                                 s.config.Issuer,
		AuthorizationEndpoint:                  urls.Authorization,
		TokenEndpoint:                          urls.Token,
		RegistrationEndpoint:                   urls.Registration,
		RevocationEndpoint:                     urls.Revocation,
		ScopesSupported:                        []string{ScopeMCP},
		ResponseTypesSupported:                 []string{"code"},
		ResponseModesSupported:                 []string{"query"},
		GrantTypesSupported:                    grantTypes,
		TokenEndpointAuthMethodsSupported:      oauth2.SupportedEndpointAuthMethods(ctx, s.config, oauth2.ClientAuthEndpointToken),
		RevocationEndpointAuthMethodsSupported: oauth2.SupportedEndpointAuthMethods(ctx, s.config, oauth2.ClientAuthEndpointRevocation),
		CodeChallengeMethodsSupported:          oauth2.SupportedCodeChallengeMethods(ctx, s.config),
		RFC9207AuthorizationServerIssuerIdentificationMetadata: &oauth2.RFC9207AuthorizationServerIssuerIdentificationMetadata{
			AuthorizationResponseISSParameterSupported: true,
		},
	}
	if s.cfg.RegistrationOff {
		meta.RegistrationEndpoint = ""
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(meta)
}

// cors allows browser-based MCP clients to call the endpoint from any origin;
// authentication is by bearer token or client secret, never by cookie.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Expose-Headers", "WWW-Authenticate, Mcp-Session-Id, Mcp-Protocol-Version")
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			h.Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Mcp-Session-Id, Mcp-Protocol-Version, Mcp-Method, Mcp-Name, Last-Event-ID")
			h.Set("Access-Control-Max-Age", "600")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func postOnly(fn http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST, OPTIONS")
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusMethodNotAllowed)
			_, _ = w.Write([]byte(`{"error":"invalid_request"}` + "\n"))
			return
		}
		fn(w, r)
	})
}

// Protect guards a handler with OAuth bearer tokens: CORS, the go-sdk bearer
// middleware (401 with the resource_metadata challenge) and then the user of
// the grant, who must still be admin. The handler sees the user as
// auth.Identity in the context.
func (s *Server) Protect(next http.Handler) http.Handler {
	bearer := mcpauth.RequireBearerToken(s.verifyToken, &mcpauth.RequireBearerTokenOptions{
		ResourceMetadataURL: s.ResourceMetadataURL(),
		Scopes:              []string{ScopeMCP},
	})
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := mcpauth.TokenInfoFromContext(r.Context())
		if info == nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		u, err := db.GetUser(r.Context(), s.pool, info.UserID)
		if errors.Is(err, db.ErrNotFound) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if err != nil {
			s.log.Error("oauth: load user", "err", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		if !u.Admin {
			http.Error(w, "forbidden: the account is no longer an admin", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r.WithContext(auth.WithIdentity(r.Context(), &auth.Identity{User: u})))
	})
	return cors(bearer(inner))
}

// verifyToken implements the go-sdk TokenVerifier with the library's token
// introspection: signature, expiry and revocation, then audience (RFC 8707).
func (s *Server) verifyToken(ctx context.Context, token string, _ *http.Request) (*mcpauth.TokenInfo, error) {
	invalid := fmt.Errorf("%w: unknown, expired or revoked access token", mcpauth.ErrInvalidToken)
	use, grant, err := s.provider.IntrospectToken(ctx, token, oauth2.AccessToken, &oauth2.DefaultSession{})
	if err != nil {
		if rfc := oauth2.ErrorToRFC6749Error(err); rfc.CodeField >= http.StatusInternalServerError {
			s.log.Error("oauth: verify token", "err", err, "debug", rfc.DebugField)
			return nil, errors.New("token check failed")
		}
		return nil, invalid
	}
	if use != oauth2.AccessToken || !containsResource(grant.GetGrantedResource(), s.ResourceURL()) {
		return nil, invalid
	}
	if _, err := s.pool.Exec(ctx, `UPDATE oauth_grants SET last_used_at = now()
		WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < $2)`, grant.GetID(), time.Now().Add(-lastUsedInterval)); err != nil {
		s.log.Warn("oauth: update last_used_at", "err", err)
	}
	return &mcpauth.TokenInfo{
		Scopes:     grant.GetGrantedScopes(),
		Expiration: grant.GetSession().GetExpiresAt(oauth2.AccessToken),
		UserID:     grant.GetSession().GetSubject(),
		Extra:      map[string]any{"grant_id": grant.GetID()},
	}, nil
}

// ---------- REST API for the settings page ----------

// Connection is an active MCP client authorization, shown in the settings.
type Connection struct {
	ID           string     `json:"id"`
	ClientName   string     `json:"clientName"`
	RedirectHost string     `json:"redirectHost"`
	CreatedAt    time.Time  `json:"createdAt"`
	LastUsedAt   *time.Time `json:"lastUsedAt"`
}

// RegisterAPI adds the REST routes for the settings page (MCP connections).
func (s *Server) RegisterAPI(rt *httpapi.Router) {
	rt.Handle("GET /api/mcp/connections", httpapi.Logged, func(w http.ResponseWriter, r *http.Request) error {
		list, err := s.connections(r.Context(), httpapi.Me(r).User.ID)
		if err != nil {
			return err
		}
		return httpapi.OK(w, list)
	})
	rt.Handle("DELETE /api/mcp/connections/{id}", httpapi.Logged, func(w http.ResponseWriter, r *http.Request) error {
		ok, err := s.store.revokeGrant(r.Context(), r.PathValue("id"), httpapi.Me(r).User.ID)
		if err != nil {
			return err
		}
		if !ok {
			return httpapi.NotFound("connection not found")
		}
		return httpapi.NoContent(w)
	})
}

// connections returns the active grants of the user, newest first. A grant
// is active when it is not revoked and still has a valid token.
func (s *Server) connections(ctx context.Context, userID string) ([]Connection, error) {
	rows, err := s.pool.Query(ctx, `SELECT g.id, c.name, c.redirect_uris, g.redirect_uri, g.created_at, g.last_used_at
		FROM oauth_grants g JOIN oauth_clients c ON c.id = g.client_id
		WHERE g.user_id = $1 AND g.revoked_at IS NULL
		  AND EXISTS (SELECT 1 FROM oauth_tokens t WHERE t.grant_id = g.id AND t.expires_at > now()
		              AND (t.kind = 'access' OR t.used_at IS NULL))
		ORDER BY g.created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Connection{}
	for rows.Next() {
		var c Connection
		var uris []string
		var used string
		if err := rows.Scan(&c.ID, &c.ClientName, &uris, &used, &c.CreatedAt, &c.LastUsedAt); err != nil {
			return nil, err
		}
		c.RedirectHost = grantHosts(used, uris)
		out = append(out, c)
	}
	return out, rows.Err()
}

// grantHosts names the host that received the approval. When that address is
// not known, every host the client registered is named.
func grantHosts(used string, registered []string) string {
	if used != "" {
		registered = []string{used}
	}
	var hosts []string
	for _, uri := range registered {
		if host, _ := redirectHost(uri); !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	return strings.Join(hosts, ", ")
}

// ---------- cleanup ----------

// Cleanup deletes what has expired, and clients nobody authorized within a
// day, periodically until ctx ends.
func (s *Server) Cleanup(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := s.cleanupOnce(ctx); err != nil && ctx.Err() == nil {
			s.log.Warn("oauth cleanup", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Server) cleanupOnce(ctx context.Context) error {
	for _, q := range []string{
		`DELETE FROM sessions WHERE expires_at < now()`, // of the web app
		`DELETE FROM oauth_codes WHERE expires_at < now()`,
		`DELETE FROM oauth_pkce_challenges WHERE expires_at < now()`,
		`DELETE FROM oauth_tokens WHERE expires_at < now()`,
		`DELETE FROM oauth_grants WHERE revoked_at < now() - interval '30 days'`,
		`DELETE FROM oauth_clients c WHERE c.created_at < now() - interval '24 hours' AND ` + unusedClient,
	} {
		if _, err := s.pool.Exec(ctx, q); err != nil {
			return err
		}
	}
	return nil
}
