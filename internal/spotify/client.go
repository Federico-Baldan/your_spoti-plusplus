// Package spotify is a small Spotify Web API client: OAuth (authorization
// code flow), per-user token refresh and the endpoints the app needs.
//
// Endpoints follow the Development Mode rules since 2026-03-09: playlist routes
// use /items, library writes use /me/library with URIs, search returns at most
// 10 results per page. Tracks, albums and artists are read one by one: the
// batch routes, back since December 2026, cost one unit of quota per item.
package spotify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/time/rate"
)

const (
	accountsURL = "https://accounts.spotify.com"
	apiURL      = "https://api.spotify.com/v1"
)

// Scopes requested at login: statistics, playback and playlists, plus what
// the MCP tools and the skip tracker need.
var Scopes = []string{
	"user-read-private",
	"user-read-email",
	"user-read-recently-played",
	"user-modify-playback-state",
	"playlist-modify-private",
	"playlist-modify-public",
	"playlist-read-private",
	"playlist-read-collaborative",
	"user-library-read",
	"user-library-modify",
	"user-read-playback-state",
	"user-read-currently-playing",
	"user-top-read",
	"user-follow-read", // new releases of followed artists
}

// HasScopes reports whether the space separated granted scopes contain all wanted scopes.
func HasScopes(granted string, wanted ...string) bool {
	set := map[string]bool{}
	for _, s := range strings.Fields(granted) {
		set[s] = true
	}
	for _, w := range wanted {
		if !set[w] {
			return false
		}
	}
	return true
}

// RefreshTokenLifetime is how long a login lasts; refreshing does not extend it
// (https://developer.spotify.com/documentation/web-api/concepts/refresh-tokens).
const RefreshTokenLifetime = 180 * 24 * time.Hour

// MissingScopes returns the scopes of Scopes that are not in granted. The two
// profile scopes are not reported: Development Mode apps get no profile data,
// and nothing here depends on them.
func MissingScopes(granted string) []string {
	var out []string
	for _, s := range Scopes {
		if s != "user-read-private" && s != "user-read-email" && !HasScopes(granted, s) {
			out = append(out, s)
		}
	}
	return out
}

// Token is the result of a code exchange or refresh.
type Token struct {
	AccessToken  string
	RefreshToken string // empty when not rotated
	Scope        string
	ExpiresAt    time.Time
}

// TokenStore loads and saves the tokens of a user.
type TokenStore interface {
	// LoadToken returns the current tokens of the user.
	LoadToken(ctx context.Context, userID string) (access, refresh string, expiresAt time.Time, err error)
	// SaveToken stores refreshed tokens (refresh may be empty = unchanged).
	SaveToken(ctx context.Context, userID string, t Token) error
	// TokenRevoked is called when Spotify rejects refreshToken. A newer one
	// stored meanwhile must stay.
	TokenRevoked(ctx context.Context, userID, refreshToken string) error
}

// Observer receives one call per HTTP request (for metrics).
type Observer func(endpoint string, status int, d time.Duration)

// Client talks to Spotify. Safe for concurrent use.
type Client struct {
	clientID, clientSecret string
	http                   *http.Client
	store                  TokenStore
	observe                Observer

	// pace spaces out the requests of jobs: Spotify also limits bursts
	pace   *rate.Limiter
	now    func() time.Time // the clock of the budgets (replaced by tests)
	saveMu sync.Mutex

	mu      sync.Mutex
	counts  map[string]map[int64]int // endpoint family → hour → requests
	limits  LimitStore
	userMu  map[string]*sync.Mutex // serializes token refresh per user
	blocked map[string]block       // endpoint family → pause demanded by Spotify
	apiBase string
	accBase string
}

// New creates a client.
func New(clientID, clientSecret string, store TokenStore, observe Observer) *Client {
	if observe == nil {
		observe = func(string, int, time.Duration) {}
	}
	return &Client{
		clientID: clientID, clientSecret: clientSecret, store: store, observe: observe,
		http:    &http.Client{Timeout: 30 * time.Second},
		userMu:  map[string]*sync.Mutex{},
		blocked: map[string]block{},
		counts:  map[string]map[int64]int{}, now: time.Now,
		pace:    rate.NewLimiter(rate.Every(time.Second), 20),
		apiBase: apiURL, accBase: accountsURL,
	}
}

// SetBaseURLs points the client to a test server.
func (c *Client) SetBaseURLs(api, accounts string) { c.apiBase, c.accBase = api, accounts }

// Error is a non-2xx answer of the Spotify API.
type Error struct {
	Status  int
	Message string
	Reason  string // e.g. NO_ACTIVE_DEVICE, PREMIUM_REQUIRED, QUOTA_EXCEEDED
	// RetryAfter is how long Spotify wants no further request (429 only,
	// 0 when not told).
	RetryAfter time.Duration
}

// Quota reports that the request quota of the developer account is used up.
func (e *Error) Quota() bool { return e.Reason == "QUOTA_EXCEEDED" }

func (e *Error) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("spotify: %d %s (%s)", e.Status, e.Message, e.Reason)
	}
	return fmt.Sprintf("spotify: %d %s", e.Status, e.Message)
}

// quotaPause is the pause after a quota error without Retry-After. Asking again
// during a quota pause may prolong it.
const quotaPause = time.Hour

// maxWait is the longest rate limit pause a request waits out itself.
const maxWait = 2 * time.Minute

// Short reports a rate limit that may be waited out: neither a used up quota
// nor a long pause.
func (e *Error) Short() bool {
	return e.Status == http.StatusTooManyRequests && !e.Quota() && e.RetryAfter <= maxWait
}

// block is a pause of one endpoint family. long: quota or longer than
// maxWait, so no request waits for its end.
type block struct {
	until  time.Time
	reason string
	long   bool
}

// family groups the endpoints that are paused together. The quota belongs to
// the developer account, so a pause holds for all users; the other families
// keep working.
func family(path string) string {
	switch {
	case path == "/me/player/recently-played":
		return "recently-played"
	case strings.HasPrefix(path, "/me/player"):
		return "player"
	case strings.HasPrefix(path, "/me/playlists"), strings.HasPrefix(path, "/playlists/"):
		return "playlists"
	case strings.HasPrefix(path, "/me/library"), path == "/me/tracks":
		return "library"
	case strings.HasPrefix(path, "/artists/") && strings.HasSuffix(path, "/albums"):
		// Polled for new releases: a pause there must not stop the catalog
		// lookups of the tracker.
		return "artist-albums"
	case strings.HasPrefix(path, "/tracks/"), strings.HasPrefix(path, "/albums/"), strings.HasPrefix(path, "/artists/"):
		return "catalog"
	}
	return path
}

// blockedError is the answer for a request that must not be sent yet, else nil;
// long: the pause is not one to wait out.
func (c *Client) blockedError(path string) (e *Error, long bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, ok := c.blocked[family(path)]
	if !ok || !time.Now().Before(b.until) {
		return nil, false
	}
	return &Error{Status: http.StatusTooManyRequests, Message: "not sent: Spotify asked to wait until " +
		b.until.UTC().Format(time.RFC3339), Reason: b.reason, RetryAfter: time.Until(b.until)}, b.long
}

// block remembers a pause; a running one that ends later stays.
func (c *Client) block(path, reason string, d time.Duration, long bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	until := time.Now().Add(d)
	if b := c.blocked[family(path)]; b.until.After(until) {
		return
	}
	c.blocked[family(path)] = block{until: until, reason: reason, long: long}
}

// canWait reports whether ctx leaves time to wait d and then go on.
func canWait(ctx context.Context, d time.Duration) bool {
	deadline, ok := ctx.Deadline()
	return !ok || time.Until(deadline) > d
}

// BlockedUntil is the end of the latest long pause (quota, long rate limit)
// Spotify demanded that is still running, else the zero time.
func (c *Client) BlockedUntil() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out time.Time
	for _, b := range c.blocked {
		if b.long && b.until.After(time.Now()) && b.until.After(out) {
			out = b.until
		}
	}
	return out
}

// QuotaBlockedUntil is like BlockedUntil, for a used up request quota only.
func (c *Client) QuotaBlockedUntil() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out time.Time
	for _, b := range c.blocked {
		if b.reason == "QUOTA_EXCEEDED" && b.until.After(time.Now()) && b.until.After(out) {
			out = b.until
		}
	}
	return out
}

// ErrNoToken means the user has no Spotify tokens (must log in again).
var ErrNoToken = errors.New("spotify: user has no token, login with Spotify required")

// ErrRefreshFailed marks a failed token refresh: an *Error in it is the answer
// of the token endpoint, not of the requested one.
var ErrRefreshFailed = errors.New("refresh " + "token")

// ErrRevoked means Spotify rejected the refresh token.
var ErrRevoked = errors.New("spotify: refresh token revoked, login with Spotify required")

// IsStatus reports whether err is a Spotify error with the given status.
func IsStatus(err error, status int) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == status
}

// AuthURL returns the Spotify authorize URL.
func (c *Client) AuthURL(state, redirectURI string) string {
	q := url.Values{
		"response_type": {"code"},
		"client_id":     {c.clientID},
		"scope":         {strings.Join(Scopes, " ")},
		"redirect_uri":  {redirectURI},
		"state":         {state},
	}
	return c.accBase + "/authorize?" + q.Encode()
}

// oauthConfig is this app as a client of accounts.spotify.com.
func (c *Client) oauthConfig(redirectURI string) *oauth2.Config {
	return &oauth2.Config{ClientID: c.clientID, ClientSecret: c.clientSecret, RedirectURL: redirectURI,
		Endpoint: oauth2.Endpoint{TokenURL: c.accBase + "/api/token", AuthStyle: oauth2.AuthStyleInHeader}}
}

// Exchange trades an authorization code for tokens.
func (c *Client) Exchange(ctx context.Context, code, redirectURI string) (Token, error) {
	return c.tokenRequest(ctx, func(ctx context.Context) (*oauth2.Token, error) {
		return c.oauthConfig(redirectURI).Exchange(ctx, code)
	})
}

func (c *Client) refresh(ctx context.Context, current string) (Token, error) {
	t, err := c.tokenRequest(ctx, func(ctx context.Context) (*oauth2.Token, error) {
		// Without an access token the token is not valid, so this always refreshes.
		return c.oauthConfig("").TokenSource(ctx, &oauth2.Token{RefreshToken: current}).Token()
	})
	// x/oauth2 fills in the old refresh token when Spotify sends none. It must
	// not be stored again: a login meanwhile may have saved a newer one.
	if t.RefreshToken == current {
		t.RefreshToken = ""
	}
	return t, err
}

// tokenRequest runs one request to the token endpoint and reports it.
func (c *Client) tokenRequest(ctx context.Context, request func(context.Context) (*oauth2.Token, error)) (Token, error) {
	start := time.Now()
	t, err := request(context.WithValue(ctx, oauth2.HTTPClient, c.http))
	var refused *oauth2.RetrieveError
	switch {
	case errors.As(err, &refused):
		status := refused.Response.StatusCode
		c.observe("token", status, time.Since(start))
		if refused.ErrorCode == "invalid_grant" {
			return Token{}, ErrRevoked
		}
		return Token{}, &Error{Status: status, Message: strings.TrimSpace(refused.ErrorCode + " " + refused.ErrorDescription)}
	case err != nil:
		c.observe("token", 0, time.Since(start))
		return Token{}, err
	}
	c.observe("token", http.StatusOK, time.Since(start))
	scope, _ := t.Extra("scope").(string)
	expiresAt := t.Expiry
	if expiresAt.IsZero() { // no expires_in: refresh before the next use
		expiresAt = time.Now()
	}
	return Token{AccessToken: t.AccessToken, RefreshToken: t.RefreshToken, Scope: scope, ExpiresAt: expiresAt}, nil
}

func (c *Client) lockUser(userID string) func() {
	c.mu.Lock()
	m := c.userMu[userID]
	if m == nil {
		m = &sync.Mutex{}
		c.userMu[userID] = m
	}
	c.mu.Unlock()
	m.Lock()
	return m.Unlock
}

// accessToken returns a valid access token, refreshing it 2 minutes before expiry.
func (c *Client) accessToken(ctx context.Context, userID string, force bool) (string, error) {
	unlock := c.lockUser(userID)
	defer unlock()
	access, refresh, exp, err := c.store.LoadToken(ctx, userID)
	if err != nil {
		return "", err
	}
	if refresh == "" && access == "" {
		return "", ErrNoToken
	}
	if !force && access != "" && time.Now().Before(exp.Add(-2*time.Minute)) {
		return access, nil
	}
	if refresh == "" {
		return "", ErrNoToken
	}
	t, err := c.refresh(ctx, refresh)
	if errors.Is(err, ErrRevoked) {
		_ = c.store.TokenRevoked(ctx, userID, refresh)
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrRefreshFailed, err)
	}
	if err := c.store.SaveToken(ctx, userID, t); err != nil {
		return "", err
	}
	return t.AccessToken, nil
}

// Do calls the API for the user. path starts with "/" (e.g. "/me"); body is
// marshalled as JSON when not nil; out is filled from the JSON answer when
// not nil. Retries on 429 (Retry-After) and once on 401 with a fresh token;
// after 5xx or a transport error only requests that are safe to send twice are
// repeated (every method but POST).
func (c *Client) Do(ctx context.Context, userID, method, path string, query url.Values, body, out any) error {
	return c.do(ctx, userID, method, path, query, body, out, method != http.MethodPost)
}

// do is Do with repeatable saying whether Spotify may receive the request a
// second time although it may already have applied it.
func (c *Client) do(ctx context.Context, userID, method, path string, query url.Values, body, out any, repeatable bool) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	// Play, pause and skip are a person's wish, also when the MCP server sends
	// them for one: the player's polls must not use up their room.
	if method != http.MethodGet && family(path) == "player" {
		ctx = context.WithValue(ctx, priorityKey{}, interactive)
	}
	endpoint := endpointLabel(method, path)
	forceRefresh, refreshed := false, false
	waits := 0
	for attempt := 0; ; attempt++ {
		// Before the pauses are checked: one may start while a job waits.
		if priorityOf(ctx) != interactive {
			if err := c.pace.Wait(ctx); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				// the turn would come after the caller's deadline
				return fmt.Errorf("spotify %s: %w", endpoint, context.DeadlineExceeded)
			}
		}
		// A short pause another request ran into is waited out, when there is
		// time: it must not fail a long running job.
		for e, long := c.blockedError(path); e != nil; e, long = c.blockedError(path) {
			if long || waits >= 5 || !canWait(ctx, e.RetryAfter) {
				return e
			}
			waits++
			if err := sleep(ctx, e.RetryAfter); err != nil {
				return err
			}
		}
		token, err := c.accessToken(ctx, userID, forceRefresh)
		if err != nil {
			return err
		}
		forceRefresh = false
		u := c.apiBase + path
		if len(query) > 0 {
			u += "?" + query.Encode()
		}
		var rd io.Reader
		if payload != nil {
			rd = bytes.NewReader(payload)
		}
		req, err := http.NewRequestWithContext(ctx, method, u, rd)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if e := c.reserve(ctx, userID, family(path)); e != nil {
			return e
		}
		start := time.Now()
		resp, err := c.http.Do(req)
		if err != nil {
			c.observe(endpoint, 0, time.Since(start))
			if repeatable && attempt < 2 && ctx.Err() == nil {
				if err := sleep(ctx, time.Second); err != nil {
					return err
				}
				continue
			}
			return err
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		resp.Body.Close()
		c.observe(endpoint, resp.StatusCode, time.Since(start))
		// A cut off answer must not pass for an empty list. A write is judged
		// by its status: Spotify has applied it.
		if readErr != nil && method == http.MethodGet && resp.StatusCode < 300 {
			if attempt < 2 && ctx.Err() == nil {
				if err := sleep(ctx, time.Second); err != nil {
					return err
				}
				continue
			}
			return fmt.Errorf("spotify %s: read answer: %w", endpoint, readErr)
		}

		switch {
		case resp.StatusCode == http.StatusUnauthorized && !refreshed:
			// Token rejected before its expiry: refresh once and retry.
			forceRefresh, refreshed = true, true
			continue
		case resp.StatusCode == http.StatusTooManyRequests:
			e := parseError(resp.StatusCode, data)
			// A quota error and a long pause are never waited out here.
			if c.refused(ctx, path, e, resp.Header) {
				return e
			}
			wait := max(e.RetryAfter, time.Second)
			// Remembered also while this request waits itself, so that nothing
			// else is sent to these endpoints before the pause ends.
			c.block(path, e.Reason, wait, false)
			if attempt >= 5 || !canWait(ctx, wait) {
				return e
			}
			if err := sleep(ctx, wait); err != nil {
				return err
			}
			continue
		case resp.StatusCode >= 500 && repeatable && attempt < 3:
			if err := sleep(ctx, time.Duration(attempt+1)*time.Second); err != nil {
				return err
			}
			continue
		case resp.StatusCode >= 300:
			return parseError(resp.StatusCode, data)
		}
		if out != nil && len(bytes.TrimSpace(data)) > 0 {
			if err := json.Unmarshal(data, out); err != nil {
				return fmt.Errorf("spotify %s: decode answer: %w", endpoint, err)
			}
		}
		return nil
	}
}

// refused reads Retry-After of a 429 into e. It reports a used up quota or a
// long pause, which it remembers: that one is not waited out.
func (c *Client) refused(ctx context.Context, path string, e *Error, h http.Header) bool {
	if s, err := strconv.Atoi(h.Get("Retry-After")); err == nil && s > 0 {
		e.RetryAfter = time.Duration(s) * time.Second
	}
	if !e.Quota() && e.RetryAfter <= maxWait {
		return false
	}
	if e.RetryAfter == 0 {
		e.RetryAfter = quotaPause
	}
	c.block(path, e.Reason, e.RetryAfter, true)
	c.save(ctx)
	return true
}

func parseError(status int, data []byte) *Error {
	var e struct {
		Error struct {
			Status  int    `json:"status"`
			Message string `json:"message"`
			Reason  string `json:"reason"`
		} `json:"error"`
	}
	_ = json.Unmarshal(data, &e)
	msg := e.Error.Message
	if msg == "" {
		msg = http.StatusText(status)
	}
	return &Error{Status: status, Message: msg, Reason: e.Error.Reason}
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// endpointLabel replaces ids in the path so metrics labels stay small,
// e.g. "GET /playlists/{id}/items". It goes by the position, not by the look of
// the id: ids come from URLs that users type.
func endpointLabel(method, path string) string {
	parts := strings.Split(path, "/")
	if len(parts) > 2 && parts[2] != "" {
		switch parts[1] {
		case "tracks", "albums", "artists", "playlists", "users", "shows", "episodes", "audiobooks":
			parts[2] = "{id}"
		}
	}
	return method + " " + strings.Join(parts, "/")
}
