package oauth

// The registered client as the library sees it, and the policy of dynamic
// client registration.

import (
	"context"
	"crypto/hmac"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"authelia.com/provider/jose"
	"authelia.com/provider/oauth2"
	"golang.org/x/net/idna"

	"github.com/Federico-Baldan/your_spoti-plusplus/internal/auth"
)

const (
	authNone  = "none"
	authPost  = "client_secret_post"
	authBasic = "client_secret_basic"
)

var (
	clientAuthMethods = []string{authNone, authPost, authBasic}
	grantTypes        = []string{"authorization_code", "refresh_token"}
)

type client struct {
	id, name, authMethod string
	redirectURIs         []string
	secretHash           string // auth.HashToken of the secret; "" for a public client

	secretKey, resourceURL string
}

var (
	_ oauth2.AuthenticationMethodClient = (*client)(nil)
	_ oauth2.ResponseModeClient         = (*client)(nil)
	_ oauth2.ClientSecret               = hashedSecret{}
)

// GetResponseModes is what the metadata offers. Without it the library also
// refuses a client that names "query".
func (c *client) GetResponseModes() []oauth2.ResponseModeType {
	return []oauth2.ResponseModeType{oauth2.ResponseModeQuery}
}

func (c *client) GetID() string                          { return c.id }
func (c *client) GetRedirectURIs() []string              { return c.redirectURIs }
func (c *client) GetGrantTypes() oauth2.Arguments        { return grantTypes }
func (c *client) GetResponseTypes() oauth2.Arguments     { return oauth2.Arguments{"code"} }
func (c *client) GetScopes() oauth2.Arguments            { return oauth2.Arguments{ScopeMCP} }
func (c *client) GetAudience() oauth2.Arguments          { return nil }
func (c *client) GetResource() oauth2.Arguments          { return oauth2.Arguments{c.resourceURL} }
func (c *client) IsPublic() bool                         { return c.authMethod == authNone }
func (c *client) GetTokenEndpointAuthMethod() string     { return c.authMethod }
func (c *client) GetTokenEndpointAuthSigningAlg() string { return "" }

// The other endpoints use the method of the token endpoint.
func (c *client) GetIntrospectionEndpointAuthMethod() string     { return "" }
func (c *client) GetIntrospectionEndpointAuthSigningAlg() string { return "" }
func (c *client) GetRevocationEndpointAuthMethod() string        { return "" }
func (c *client) GetRevocationEndpointAuthSigningAlg() string    { return "" }
func (c *client) GetJSONWebKeys() *jose.JSONWebKeySet            { return nil }
func (c *client) GetJSONWebKeysURI() string                      { return "" }

func (c *client) GetClientSecret() oauth2.ClientSecret {
	if c.secretHash == "" {
		return nil
	}
	return hashedSecret{c.secretKey, c.secretHash}
}

func (c *client) GetClientSecretPlainText() ([]byte, bool, error) { return nil, false, nil }

// hashedSecret is a stored client secret: only its keyed hash, compared in
// constant time.
type hashedSecret struct{ key, hash string }

func (s hashedSecret) Compare(_ context.Context, secret []byte) error {
	if !hmac.Equal([]byte(auth.HashToken(s.key, string(secret))), []byte(s.hash)) {
		return errors.New("client secret does not match")
	}
	return nil
}

func (s hashedSecret) IsPlainText() bool { return false }
func (s hashedSecret) GetPlainTextValue() ([]byte, error) {
	return nil, errors.New("the client secret is only stored as a hash")
}
func (s hashedSecret) Valid() bool { return s.hash != "" }

// ---------- dynamic client registration (RFC 7591) ----------

// openRegistration lets anybody register: only an admin can authorize a client
// afterwards. The requester is nil, as the library defines an open endpoint.
type openRegistration struct{}

func (openRegistration) AuthenticateClientRegistrationRequest(_ context.Context, _ *http.Request, id string) (oauth2.Requester, error) {
	if id != "" { // client configuration (RFC 7592)
		return nil, oauth2.ErrRequestUnauthorized
	}
	return nil, nil
}

// reduceMetadata keeps of a registration only what this server uses. The rest
// (URLs, keys, software statements, scopes, resources) is dropped before the
// library sees it, so that none of it is fetched or granted.
func reduceMetadata(m *oauth2.ClientRegistrationMetadata) {
	method := m.TokenEndpointAuthMethod
	if method == "" {
		method = authNone
	}
	*m = oauth2.ClientRegistrationMetadata{
		RedirectURIs: m.RedirectURIs, TokenEndpointAuthMethod: method, ClientName: strings.TrimSpace(m.ClientName),
		GrantTypes: m.GrantTypes, ResponseTypes: m.ResponseTypes,
	}
}

// registrationPolicy validates a registration. It replaces the library's
// default validator, which refuses http://localhost (used by Claude Code and
// the MCP Inspector).
type registrationPolicy struct{}

func (registrationPolicy) ValidateClientRegistrationMetadata(_ context.Context, _ oauth2.Client, m *oauth2.ClientRegistrationMetadata) error {
	if len(m.RedirectURIs) == 0 {
		return oauth2.ErrInvalidRedirectURI.WithHint("redirect_uris is required")
	}
	if len(m.RedirectURIs) > maxRedirectURIs {
		return oauth2.ErrInvalidRedirectURI.WithHintf("at most %d redirect_uris allowed", maxRedirectURIs)
	}
	for _, u := range m.RedirectURIs {
		if err := validateRedirectURI(u); err != nil {
			return oauth2.ErrInvalidRedirectURI.WithHint(err.Error())
		}
	}
	// Controls of the text direction could reorder the consent page's text.
	hidden := func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) }
	if utf8.RuneCountInString(m.ClientName) > 200 || strings.IndexFunc(m.ClientName, hidden) >= 0 {
		return oauth2.ErrInvalidClientMetadata.WithHint("client_name must have at most 200 characters and no control characters")
	}
	switch m.TokenEndpointAuthMethod {
	case authNone, authPost, authBasic:
	default:
		return oauth2.ErrInvalidClientMetadata.WithHint("token_endpoint_auth_method must be none, client_secret_post or client_secret_basic")
	}
	for _, g := range m.GrantTypes {
		if g != "authorization_code" && g != "refresh_token" {
			return oauth2.ErrInvalidClientMetadata.WithHintf("unsupported grant type %q", g)
		}
	}
	for _, rt := range m.ResponseTypes {
		if rt != "code" {
			return oauth2.ErrInvalidClientMetadata.WithHintf("unsupported response type %q", rt)
		}
	}
	return nil
}

// registrationStrategy builds the client the library stores.
type registrationStrategy struct{ secretKey, resourceURL string }

func (s registrationStrategy) NewClient(_ context.Context, id string, secret oauth2.ClientSecret, m *oauth2.ClientRegistrationMetadata) (oauth2.Client, error) {
	c := &client{id: id, name: m.ClientName, redirectURIs: m.RedirectURIs, authMethod: m.TokenEndpointAuthMethod,
		secretKey: s.secretKey, resourceURL: s.resourceURL}
	if !c.IsPublic() {
		if secret == nil {
			return nil, errors.New("oauth: no secret for a confidential client")
		}
		plain, err := secret.GetPlainTextValue()
		if err != nil {
			return nil, fmt.Errorf("oauth: client secret: %w", err)
		}
		c.secretHash = auth.HashToken(s.secretKey, string(plain))
	}
	return c, nil
}

func (s registrationStrategy) PatchClient(context.Context, oauth2.Client, oauth2.ClientSecret, *oauth2.ClientRegistrationMetadata) (oauth2.Client, error) {
	return nil, errors.New("oauth: clients cannot be changed")
}

func (s registrationStrategy) MetadataFromClient(_ context.Context, registered oauth2.Client) (*oauth2.ClientRegistrationMetadata, error) {
	c, ok := registered.(*client)
	if !ok {
		return nil, fmt.Errorf("oauth: unknown client type %T", registered)
	}
	return &oauth2.ClientRegistrationMetadata{
		ClientName: c.name, RedirectURIs: c.redirectURIs, TokenEndpointAuthMethod: c.authMethod,
		GrantTypes: grantTypes, ResponseTypes: []string{"code"}, Scope: ScopeMCP,
	}, nil
}

// ---------- redirect URIs ----------

// maxRedirectURILen is far above what clients use and keeps a stored client small.
const maxRedirectURILen = 1000

// validateRedirectURI allows https URIs and http URIs on loopback hosts
// (native clients such as Claude Code), without fragment.
func validateRedirectURI(raw string) error {
	if raw == "" || len(raw) > maxRedirectURILen {
		return errors.New("redirect URI empty or too long")
	}
	if strings.Contains(raw, "#") {
		return fmt.Errorf("redirect URI %q must not contain a fragment", raw)
	}
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() || u.Host == "" {
		return fmt.Errorf("redirect URI %q is not an absolute URL", raw)
	}
	if u.User != nil {
		return fmt.Errorf("redirect URI %q must not contain user info", raw)
	}
	if secureRedirect(context.Background(), u) {
		return nil
	}
	if u.Scheme == "http" {
		return fmt.Errorf("redirect URI %q: http is only allowed for localhost, 127.0.0.1 and [::1]", raw)
	}
	return fmt.Errorf("redirect URI %q: scheme must be https (or http for localhost)", raw)
}

// secureRedirect reports whether an authorization response may be sent to u.
func secureRedirect(_ context.Context, u *url.URL) bool {
	switch u.Scheme {
	case "https":
		return true
	case "http":
		host := u.Hostname()
		if host == "localhost" {
			return true
		}
		ip := net.ParseIP(host)
		return ip != nil && (ip.Equal(net.IPv4(127, 0, 0, 1)) || ip.Equal(net.IPv6loopback))
	}
	return false
}

// redirectHost returns the host of a redirect URI for display, in its ASCII
// form: letters of other alphabets that look like Latin ones show as xn--….
// lookalike reports such a host.
func redirectHost(raw string) (host string, lookalike bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	host, err = idna.ToASCII(u.Host)
	if err != nil {
		host = strconv.QuoteToASCII(u.Host)
	}
	return host, host != u.Host || strings.Contains(strings.ToLower(host), "xn--")
}
