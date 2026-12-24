package oauth

// The PostgreSQL storage of the library. What it expects of each method is in
// the interfaces of handler/oauth2, handler/pkce and handler/rfc7591; the
// reference implementation is its storage.MemoryStore.
//
// Only signatures of codes and tokens are stored (the library's HMAC part), so
// nothing in the database can be presented as a credential. One approval of a
// client by a user is a grant, its ID is the request ID the library carries from
// the code to every token; revoking the grant deletes all its tokens.

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"authelia.com/provider/oauth2"
	hoauth2 "authelia.com/provider/oauth2/handler/oauth2"
	"authelia.com/provider/oauth2/handler/pkce"
	"authelia.com/provider/oauth2/handler/rfc7591"
	"authelia.com/provider/oauth2/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	_ hoauth2.CoreStorage            = (*store)(nil)
	_ hoauth2.TokenRevocationStorage = (*store)(nil)
	_ pkce.Storage                   = (*store)(nil)
	_ rfc7591.Storage                = (*store)(nil)
	_ storage.Transactional          = (*store)(nil)
)

type store struct {
	pool        *pgxpool.Pool
	secretKey   string // key of the client secret hashes
	resourceURL string
}

// ---------- transactions ----------

type txKey struct{}

type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Begin(ctx context.Context) (pgx.Tx, error)
}

// q is the transaction of the context, else the pool. Every query goes through
// it, so that nothing is written outside a transaction of the library.
func (s *store) q(ctx context.Context) querier {
	if tx, ok := ctx.Value(txKey{}).(pgx.Tx); ok {
		return tx
	}
	return s.pool
}

// BeginTX implements storage.Transactional. Inside a transaction it starts a
// savepoint.
func (s *store) BeginTX(ctx context.Context) (context.Context, error) {
	tx, err := s.q(ctx).Begin(ctx)
	if err != nil {
		return ctx, storageError(err)
	}
	return context.WithValue(ctx, txKey{}, tx), nil
}

// Commit implements storage.Transactional.
func (s *store) Commit(ctx context.Context) error {
	tx, ok := ctx.Value(txKey{}).(pgx.Tx)
	if !ok {
		return errors.New("oauth: no transaction to commit")
	}
	return storageError(tx.Commit(ctx))
}

// Rollback implements storage.Transactional.
func (s *store) Rollback(ctx context.Context) error {
	tx, ok := ctx.Value(txKey{}).(pgx.Tx)
	if !ok {
		return errors.New("oauth: no transaction to roll back")
	}
	if err := tx.Rollback(context.WithoutCancel(ctx)); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		return err
	}
	return nil
}

// inTx runs fn in a transaction, or a savepoint of the running one.
func (s *store) inTx(ctx context.Context, fn func(ctx context.Context) error) error {
	ctx, err := s.BeginTX(ctx)
	if err != nil {
		return err
	}
	defer s.Rollback(ctx) //nolint:errcheck // no-op after commit
	if err := fn(ctx); err != nil {
		return storageError(err)
	}
	return s.Commit(ctx)
}

// storageError turns database errors into the ones the library acts on.
func storageError(err error) error {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return oauth2.ErrNotFound
	case errors.As(err, &pgErr) && (pgErr.Code == "40001" || pgErr.Code == "40P01"): // serialization failure, deadlock
		return fmt.Errorf("%w: %w", oauth2.ErrSerializationFailure, err)
	}
	return err
}

// ---------- stored requests ----------

// keptParameters are the only request parameters stored: what the library reads
// again. Secrets, codes, verifiers and tokens of a request never reach the
// database.
var keptParameters = []string{"scope", "redirect_uri", "code_challenge", "code_challenge_method"}

type storedRequest struct {
	ID                string          `json:"id"`
	ClientID          string          `json:"client_id"`
	RequestedAt       time.Time       `json:"requested_at"`
	RequestedScope    []string        `json:"requested_scope"`
	GrantedScope      []string        `json:"granted_scope"`
	RequestedResource []string        `json:"requested_resource"`
	GrantedResource   []string        `json:"granted_resource"`
	Form              url.Values      `json:"form"`
	Session           json.RawMessage `json:"session"`
}

func encodeRequest(r oauth2.Requester) ([]byte, error) {
	session, err := json.Marshal(r.GetSession())
	if err != nil {
		return nil, err
	}
	form := url.Values{}
	for _, k := range keptParameters {
		if v, ok := r.GetRequestForm()[k]; ok {
			form[k] = v
		}
	}
	return json.Marshal(storedRequest{
		ID: r.GetID(), ClientID: r.GetClient().GetID(), RequestedAt: r.GetRequestedAt(),
		RequestedScope: r.GetRequestedScopes(), GrantedScope: r.GetGrantedScopes(),
		RequestedResource: r.GetRequestedResource(), GrantedResource: r.GetGrantedResource(),
		Form: form, Session: session,
	})
}

// decodeRequest rebuilds a request into session (a new one when nil). The
// expiry column decides when what was found expires.
func (s *store) decodeRequest(ctx context.Context, data []byte, session oauth2.Session, kind oauth2.TokenType, expiresAt time.Time) (oauth2.Requester, error) {
	var stored storedRequest
	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, fmt.Errorf("oauth: stored request: %w", err)
	}
	if session == nil {
		session = &oauth2.DefaultSession{}
	}
	if err := json.Unmarshal(stored.Session, session); err != nil {
		return nil, fmt.Errorf("oauth: stored session: %w", err)
	}
	session.SetExpiresAt(kind, expiresAt.UTC())
	c, err := s.GetClient(ctx, stored.ClientID)
	if err != nil {
		return nil, err
	}
	r := oauth2.NewRequest()
	r.ID, r.RequestedAt, r.Client, r.Session = stored.ID, stored.RequestedAt, c, session
	r.Form = stored.Form
	r.SetRequestedScopes(stored.RequestedScope)
	for _, v := range stored.GrantedScope {
		r.GrantScope(v)
	}
	r.SetRequestedResource(stored.RequestedResource)
	for _, v := range stored.GrantedResource {
		r.GrantResource(v)
	}
	return r, nil
}

// ---------- authorization codes ----------

func (s *store) CreateAuthorizeCodeSession(ctx context.Context, signature string, r oauth2.Requester) error {
	data, err := encodeRequest(r)
	if err != nil {
		return err
	}
	_, err = s.q(ctx).Exec(ctx, `INSERT INTO oauth_codes (code_hash, client_id, user_id, request, expires_at) VALUES ($1, $2, $3, $4, $5)`,
		signature, r.GetClient().GetID(), r.GetSession().GetSubject(), data, r.GetSession().GetExpiresAt(oauth2.AuthorizeCode))
	return storageError(err)
}

func (s *store) GetAuthorizeCodeSession(ctx context.Context, signature string, session oauth2.Session) (oauth2.Requester, error) {
	var data []byte
	var expiresAt time.Time
	var used bool
	err := s.q(ctx).QueryRow(ctx, `SELECT request, expires_at, used_at IS NOT NULL FROM oauth_codes WHERE code_hash = $1`,
		signature).Scan(&data, &expiresAt, &used)
	if err != nil {
		return nil, storageError(err)
	}
	r, err := s.decodeRequest(ctx, data, session, oauth2.AuthorizeCode, expiresAt)
	if err != nil {
		return nil, err
	}
	if used {
		return r, oauth2.ErrInvalidatedAuthorizeCode
	}
	return r, nil
}

// InvalidateAuthorizeCodeSession marks the code as used; of two requests with
// the same code the second one gets ErrInvalidatedAuthorizeCode.
func (s *store) InvalidateAuthorizeCodeSession(ctx context.Context, signature string) error {
	tag, err := s.q(ctx).Exec(ctx, `UPDATE oauth_codes SET used_at = now() WHERE code_hash = $1 AND used_at IS NULL`, signature)
	if err != nil {
		return storageError(err)
	}
	if tag.RowsAffected() == 0 {
		return oauth2.ErrInvalidatedAuthorizeCode
	}
	return nil
}

// ---------- PKCE ----------

func (s *store) CreatePKCERequestSession(ctx context.Context, signature string, r oauth2.Requester) error {
	data, err := encodeRequest(r)
	if err != nil {
		return err
	}
	tag, err := s.q(ctx).Exec(ctx, `UPDATE oauth_codes SET pkce = $2 WHERE code_hash = $1`, signature, data)
	if err != nil {
		return storageError(err)
	}
	if tag.RowsAffected() == 0 {
		return oauth2.ErrNotFound
	}
	return nil
}

func (s *store) GetPKCERequestSession(ctx context.Context, signature string, session oauth2.Session) (oauth2.Requester, error) {
	var data []byte
	var expiresAt time.Time
	err := s.q(ctx).QueryRow(ctx, `SELECT pkce, expires_at FROM oauth_codes WHERE code_hash = $1 AND pkce IS NOT NULL`,
		signature).Scan(&data, &expiresAt)
	if err != nil {
		return nil, storageError(err)
	}
	return s.decodeRequest(ctx, data, session, oauth2.AuthorizeCode, expiresAt)
}

// DeletePKCERequestSession does nothing: the challenge lives and dies with the
// code's row. A second use of a code is then still recognized as a replay, not
// as a request without a challenge.
func (s *store) DeletePKCERequestSession(context.Context, string) error { return nil }

func (s *store) SetPKCEChallengeUsed(ctx context.Context, clientID, challenge string, expiresAt time.Time) error {
	hash := sha256.Sum256([]byte(challenge))
	tag, err := s.q(ctx).Exec(ctx, `INSERT INTO oauth_pkce_challenges AS c (client_id, challenge_hash, expires_at) VALUES ($1, $2, $3)
		ON CONFLICT (client_id, challenge_hash) DO UPDATE SET expires_at = EXCLUDED.expires_at WHERE c.expires_at < now()`,
		clientID, hash[:], expiresAt)
	if err != nil {
		return storageError(err)
	}
	if tag.RowsAffected() == 0 {
		return oauth2.ErrPKCEChallengeReused
	}
	return nil
}

// ---------- tokens ----------

// lockGrant locks the grant until the transaction ends. ErrNotFound when it is
// revoked or gone: no token may be added to such a grant.
func (s *store) lockGrant(ctx context.Context, id string) error {
	var one int
	return storageError(s.q(ctx).QueryRow(ctx, `SELECT 1 FROM oauth_grants WHERE id = $1 AND revoked_at IS NULL FOR UPDATE`, id).Scan(&one))
}

// createToken stores a token of the grant of r, which the first token creates.
func (s *store) createToken(ctx context.Context, kind oauth2.TokenType, signature string, r oauth2.Requester, expiresAt time.Time) error {
	data, err := encodeRequest(r)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(ctx context.Context) error {
		// The token request does not carry the redirect URI: it is read from
		// the approved authorization request, which has the same id.
		if _, err := s.q(ctx).Exec(ctx, `INSERT INTO oauth_grants (id, client_id, user_id, scope, resource, redirect_uri)
			VALUES ($1, $2, $3, $4, $5, COALESCE((SELECT request->'form'->'redirect_uri'->>0 FROM oauth_codes
				WHERE request->>'id' = $1 LIMIT 1), '')) ON CONFLICT (id) DO NOTHING`, r.GetID(), r.GetClient().GetID(), r.GetSession().GetSubject(),
			strings.Join(r.GetGrantedScopes(), " "), strings.Join(r.GetGrantedResource(), " ")); err != nil {
			return err
		}
		if err := s.lockGrant(ctx, r.GetID()); err != nil {
			return err
		}
		column := "access"
		if kind == oauth2.RefreshToken {
			column = "refresh"
		}
		_, err := s.q(ctx).Exec(ctx, `INSERT INTO oauth_tokens (token_hash, grant_id, kind, expires_at, request) VALUES ($1, $2, $3, $4, $5)`,
			signature, r.GetID(), column, expiresAt, data)
		return err
	})
}

func (s *store) CreateAccessTokenSession(ctx context.Context, signature string, r oauth2.Requester) error {
	return s.createToken(ctx, oauth2.AccessToken, signature, r, r.GetSession().GetExpiresAt(oauth2.AccessToken))
}

func (s *store) GetAccessTokenSession(ctx context.Context, signature string, session oauth2.Session) (oauth2.Requester, error) {
	var data []byte
	var expiresAt time.Time
	err := s.q(ctx).QueryRow(ctx, `SELECT t.request, t.expires_at FROM oauth_tokens t JOIN oauth_grants g ON g.id = t.grant_id
		WHERE t.token_hash = $1 AND t.kind = 'access' AND g.revoked_at IS NULL`, signature).Scan(&data, &expiresAt)
	if err != nil {
		return nil, storageError(err)
	}
	return s.decodeRequest(ctx, data, session, oauth2.AccessToken, expiresAt)
}

func (s *store) DeleteAccessTokenSession(ctx context.Context, signature string) error {
	_, err := s.q(ctx).Exec(ctx, `DELETE FROM oauth_tokens WHERE token_hash = $1 AND kind = 'access'`, signature)
	return storageError(err)
}

func (s *store) CreateRefreshTokenSession(ctx context.Context, signature, _ string, r oauth2.Requester) error {
	return s.createToken(ctx, oauth2.RefreshToken, signature, r, r.GetSession().GetExpiresAt(oauth2.RefreshToken))
}

// GetRefreshTokenSession returns a rotated token together with
// ErrInactiveToken, so that its reuse revokes the grant.
func (s *store) GetRefreshTokenSession(ctx context.Context, signature string, session oauth2.Session) (oauth2.Requester, error) {
	var data []byte
	var expiresAt time.Time
	var inactive bool
	err := s.q(ctx).QueryRow(ctx, `SELECT t.request, t.expires_at, t.used_at IS NOT NULL OR g.revoked_at IS NOT NULL
		FROM oauth_tokens t JOIN oauth_grants g ON g.id = t.grant_id
		WHERE t.token_hash = $1 AND t.kind = 'refresh'`, signature).Scan(&data, &expiresAt, &inactive)
	if err != nil {
		return nil, storageError(err)
	}
	r, err := s.decodeRequest(ctx, data, session, oauth2.RefreshToken, expiresAt)
	if err != nil {
		return nil, err
	}
	if inactive {
		return r, oauth2.ErrInactiveToken
	}
	return r, nil
}

func (s *store) DeleteRefreshTokenSession(ctx context.Context, signature string) error {
	_, err := s.q(ctx).Exec(ctx, `DELETE FROM oauth_tokens WHERE token_hash = $1 AND kind = 'refresh'`, signature)
	return storageError(err)
}

func (s *store) UpdateRefreshTokenSession(ctx context.Context, signature string, r oauth2.Requester) error {
	data, err := encodeRequest(r)
	if err != nil {
		return err
	}
	_, err = s.q(ctx).Exec(ctx, `UPDATE oauth_tokens SET request = $2 WHERE token_hash = $1 AND kind = 'refresh'`, signature, data)
	return storageError(err)
}

// RotateRefreshToken marks the token as used and drops the access tokens of
// the grant. The grant is locked first, as everywhere, so that concurrent
// refreshes and revocations wait for each other.
func (s *store) RotateRefreshToken(ctx context.Context, grantID, signature string) error {
	return s.inTx(ctx, func(ctx context.Context) error {
		if err := s.lockGrant(ctx, grantID); err != nil {
			return err
		}
		tag, err := s.q(ctx).Exec(ctx, `UPDATE oauth_tokens SET used_at = now()
			WHERE token_hash = $1 AND grant_id = $2 AND kind = 'refresh' AND used_at IS NULL`, signature, grantID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return oauth2.ErrInactiveToken
		}
		return s.RevokeAccessToken(ctx, grantID)
	})
}

// RevokeRefreshToken revokes the whole grant.
func (s *store) RevokeRefreshToken(ctx context.Context, grantID string) error {
	_, err := s.revokeGrant(ctx, grantID, "")
	return err
}

// RevokeAccessToken deletes the access tokens of the grant.
func (s *store) RevokeAccessToken(ctx context.Context, grantID string) error {
	_, err := s.q(ctx).Exec(ctx, `DELETE FROM oauth_tokens WHERE grant_id = $1 AND kind = 'access'`, grantID)
	return storageError(err)
}

// revokeGrant revokes a grant of the user and deletes its tokens. userID ""
// means any user. Returns false when there is no such active grant.
func (s *store) revokeGrant(ctx context.Context, grantID, userID string) (revoked bool, err error) {
	err = s.inTx(ctx, func(ctx context.Context) error {
		tag, err := s.q(ctx).Exec(ctx, `UPDATE oauth_grants SET revoked_at = now()
			WHERE id = $1 AND ($2 = '' OR user_id = $2) AND revoked_at IS NULL`, grantID, userID)
		if err != nil {
			return err
		}
		if revoked = tag.RowsAffected() > 0; !revoked {
			return nil // not this user's grant: its tokens stay
		}
		_, err = s.q(ctx).Exec(ctx, `DELETE FROM oauth_tokens WHERE grant_id = $1`, grantID)
		return err
	})
	return revoked, err
}

// ---------- clients ----------

func (s *store) GetClient(ctx context.Context, id string) (oauth2.Client, error) {
	c := &client{secretKey: s.secretKey, resourceURL: s.resourceURL}
	var secretHash *string
	err := s.q(ctx).QueryRow(ctx, `SELECT id, secret_hash, name, redirect_uris, token_endpoint_auth_method
		FROM oauth_clients WHERE id = $1`, id).Scan(&c.id, &secretHash, &c.name, &c.redirectURIs, &c.authMethod)
	if err != nil {
		return nil, storageError(err)
	}
	if secretHash != nil {
		c.secretHash = *secretHash
	}
	return c, nil
}

// CreateClient inserts a new client and, over the cap, removes the oldest
// unused ones: a flood of registrations cannot keep a real client out.
func (s *store) CreateClient(ctx context.Context, registered oauth2.Client) error {
	c, ok := registered.(*client)
	if !ok {
		return fmt.Errorf("oauth: cannot store a client of type %T", registered)
	}
	var secretHash *string
	if c.secretHash != "" {
		secretHash = &c.secretHash
	}
	return s.inTx(ctx, func(ctx context.Context) error {
		if _, err := s.q(ctx).Exec(ctx, `INSERT INTO oauth_clients (id, secret_hash, name, redirect_uris, token_endpoint_auth_method)
			VALUES ($1, $2, $3, $4, $5)`, c.id, secretHash, c.name, c.redirectURIs, c.authMethod); err != nil {
			return err
		}
		_, err := s.q(ctx).Exec(ctx, `DELETE FROM oauth_clients WHERE id IN (
			SELECT c.id FROM oauth_clients c WHERE c.id <> $1 AND `+unusedClient+`
			ORDER BY c.created_at DESC, c.id OFFSET $2)`, c.id, maxUnusedClients-1)
		return err
	})
}

// DeleteClient is used by the library to undo a failed registration.
func (s *store) DeleteClient(ctx context.Context, id string) error {
	_, err := s.q(ctx).Exec(ctx, `DELETE FROM oauth_clients WHERE id = $1`, id)
	return storageError(err)
}

// UpdateClient is only used by the client configuration endpoint (RFC 7592),
// which this server does not offer.
func (s *store) UpdateClient(context.Context, string, oauth2.Client) error {
	return errors.New("oauth: clients cannot be changed")
}

// No client authenticates with a signed assertion, so none is accepted.
func (s *store) ClientAssertionJWTValid(context.Context, string, string) error {
	return oauth2.ErrJTIKnown
}

func (s *store) SetClientAssertionJWT(context.Context, string, string, time.Time) error {
	return errors.New("oauth: client assertions are not supported")
}

// The library issues a token to manage a registration (RFC 7592). The endpoint
// for it does not exist and the token is not returned, so it is not kept.
func (s *store) CreateClientRegistrationTokenSession(context.Context, string, oauth2.Requester) error {
	return nil
}

func (s *store) GetClientRegistrationTokenSession(context.Context, string, oauth2.Session) (oauth2.Requester, error) {
	return nil, oauth2.ErrNotFound
}

func (s *store) DeleteClientRegistrationTokenSession(context.Context, string) error { return nil }
