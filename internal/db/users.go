package db

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Settings are the per-user settings, stored as JSON.
type Settings struct {
	HistoryLine          bool     `json:"historyLine"`
	PreferredStatsPeriod string   `json:"preferredStatsPeriod"`
	NbElements           int      `json:"nbElements"`
	MetricUsed           string   `json:"metricUsed"` // "number" or "duration"
	DarkMode             string   `json:"darkMode"`   // "follow", "dark", "light"
	BlacklistedArtists   []string `json:"blacklistedArtists"`
	Timezone             *string  `json:"timezone,omitempty"`
	DateFormat           string   `json:"dateFormat"`
	SkipTracking         *bool    `json:"skipTracking,omitempty"` // nil = enabled
	// ReleasesTracking: nil = new releases of followed artists are looked up.
	ReleasesTracking *bool `json:"releasesTracking,omitempty"`
	// Language of the account ("de", "en"), for texts the server writes.
	Language *string `json:"language,omitempty"`
	// AffinitySharing: other accounts may compare themselves with this one.
	// Off unless the account turned it on (nil = off).
	AffinitySharing *bool `json:"affinitySharing,omitempty"`
}

// SharesAffinity reports whether the account opted in to affinity.
func (s Settings) SharesAffinity() bool { return s.AffinitySharing != nil && *s.AffinitySharing }

// DefaultSettings are the settings of a new user.
func DefaultSettings() Settings {
	return Settings{
		HistoryLine:          false,
		PreferredStatsPeriod: "month",
		NbElements:           10,
		MetricUsed:           "number",
		DarkMode:             "follow",
		BlacklistedArtists:   []string{},
		DateFormat:           "default",
	}
}

// User is one account.
type User struct {
	ID             string
	SpotifyID      string
	Username       string
	Admin          bool
	Settings       Settings
	AccessToken    string
	RefreshToken   string
	TokenExpiresAt *time.Time
	Scopes         string
	// AuthorizedAt is the last Spotify login; nil when unknown.
	AuthorizedAt    *time.Time
	LastTimestamp   *time.Time
	FirstListenedAt *time.Time
	PublicToken     *string
	CreatedAt       time.Time
}

// Timezone returns the user's timezone or def.
func (u *User) Timezone(def string) string {
	if u.Settings.Timezone != nil && *u.Settings.Timezone != "" {
		return *u.Settings.Timezone
	}
	return def
}

// IsBlacklisted reports whether the artist is on the user's blacklist.
func (u *User) IsBlacklisted(artistID string) bool {
	for _, a := range u.Settings.BlacklistedArtists {
		if a == artistID {
			return true
		}
	}
	return false
}

const userColumns = `id, spotify_id, username, admin, settings, coalesce(access_token, ''),
	coalesce(refresh_token, ''), token_expires_at, scopes, last_timestamp, first_listened_at,
	public_token, created_at, authorized_at`

func scanUser(row pgx.Row) (*User, error) {
	var u User
	var settings []byte
	err := row.Scan(&u.ID, &u.SpotifyID, &u.Username, &u.Admin, &settings, &u.AccessToken,
		&u.RefreshToken, &u.TokenExpiresAt, &u.Scopes, &u.LastTimestamp, &u.FirstListenedAt,
		&u.PublicToken, &u.CreatedAt, &u.AuthorizedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	// tokens that cannot be read are absent: the account logs in again
	u.AccessToken, u.RefreshToken, _ = OpenTokens(u.ID, u.AccessToken, u.RefreshToken)
	u.Settings = DefaultSettings()
	if err := json.Unmarshal(settings, &u.Settings); err != nil {
		return nil, err
	}
	if u.Settings.BlacklistedArtists == nil {
		u.Settings.BlacklistedArtists = []string{}
	}
	if u.Settings.NbElements == 0 {
		u.Settings.NbElements = 10
	}
	return &u, nil
}

// GetUser returns the user with the given id.
func GetUser(ctx context.Context, q Querier, id string) (*User, error) {
	return scanUser(q.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id))
}

// GetUserBySpotifyID returns the user with the given Spotify id.
func GetUserBySpotifyID(ctx context.Context, q Querier, spotifyID string) (*User, error) {
	return scanUser(q.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE spotify_id = $1`, spotifyID))
}

// GetUserByPublicToken returns the user that shares its stats with this token.
func GetUserByPublicToken(ctx context.Context, q Querier, token string) (*User, error) {
	return scanUser(q.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE public_token = $1`, token))
}

// ListUsers returns all users ordered by id (= creation order for ObjectIds).
func ListUsers(ctx context.Context, q Querier) ([]*User, error) {
	rows, err := q.Query(ctx, `SELECT `+userColumns+` FROM users ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// CountUsers returns the number of users.
func CountUsers(ctx context.Context, q Querier) (int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n)
	return n, err
}

// InsertUser stores a new user (all fields of u).
func InsertUser(ctx context.Context, q Querier, u *User) error {
	settings, err := json.Marshal(u.Settings)
	if err != nil {
		return err
	}
	access, refresh, err := sealTokens(u.ID, u.AccessToken, u.RefreshToken)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `INSERT INTO users (id, spotify_id, username, admin, settings, access_token,
		refresh_token, token_expires_at, scopes, last_timestamp, first_listened_at, public_token, authorized_at)
		VALUES ($1, $2, $3, $4, $5, nullif($6, ''), nullif($7, ''), $8, $9, $10, $11, $12, $13)`,
		u.ID, u.SpotifyID, u.Username, u.Admin, settings, access, refresh,
		u.TokenExpiresAt, u.Scopes, u.LastTimestamp, u.FirstListenedAt, u.PublicToken, u.AuthorizedAt)
	return err
}

// SetAuthorizedNow records a Spotify login of the user.
func SetAuthorizedNow(ctx context.Context, q Querier, userID string) error {
	_, err := q.Exec(ctx, `UPDATE users SET authorized_at = now() WHERE id = $1`, userID)
	return err
}

// UpdateSpotifyTokens stores new Spotify tokens. An empty refreshToken keeps
// the old one (Spotify does not always rotate it). An empty scopes keeps the
// old scopes.
func UpdateSpotifyTokens(ctx context.Context, q Querier, userID, accessToken, refreshToken string, expiresAt time.Time, scopes string) error {
	accessToken, refreshToken, err := sealTokens(userID, accessToken, refreshToken)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `UPDATE users SET access_token = $2,
		refresh_token = coalesce(nullif($3, ''), refresh_token), token_expires_at = $4,
		scopes = coalesce(nullif($5, ''), scopes) WHERE id = $1`,
		userID, accessToken, refreshToken, expiresAt, scopes)
	return err
}

// ClearSpotifyTokens removes the tokens (refresh token revoked by the user).
func ClearSpotifyTokens(ctx context.Context, q Querier, userID string) error {
	_, err := q.Exec(ctx, `UPDATE users SET access_token = NULL, refresh_token = NULL,
		token_expires_at = NULL WHERE id = $1`, userID)
	return err
}

// MergeSettings writes only the named settings (JSON names) of s, so that an
// overlapping save of other ones is kept. A named setting that s leaves unset
// is removed.
func MergeSettings(ctx context.Context, q Querier, userID string, s Settings, names ...string) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(b, &all); err != nil {
		return err
	}
	set := map[string]json.RawMessage{}
	unset := []string{}
	for _, n := range names {
		if v, ok := all[n]; ok {
			set[n] = v
		} else {
			unset = append(unset, n)
		}
	}
	if b, err = json.Marshal(set); err != nil {
		return err
	}
	_, err = q.Exec(ctx, `UPDATE users SET settings = (settings - $3::text[]) || $2 WHERE id = $1`, userID, b, unset)
	return err
}

// SetLastTimestamp stores the time of the last recently-played fetch.
func SetLastTimestamp(ctx context.Context, q Querier, userID string, t time.Time) error {
	_, err := q.Exec(ctx, `UPDATE users SET last_timestamp = $2 WHERE id = $1`, userID, t)
	return err
}

// UpdateFirstListenedAt sets first_listened_at to t if t is earlier.
func UpdateFirstListenedAt(ctx context.Context, q Querier, userID string, t time.Time) error {
	_, err := q.Exec(ctx, `UPDATE users SET first_listened_at = $2
		WHERE id = $1 AND (first_listened_at IS NULL OR first_listened_at > $2)`, userID, t)
	return err
}

// GlobalPreferences are the instance-wide settings.
type GlobalPreferences struct {
	AllowRegistrations bool `json:"allowRegistrations"`
	AllowAffinity      bool `json:"allowAffinity"`
}

// GetGlobalPreferences returns the instance-wide settings.
func GetGlobalPreferences(ctx context.Context, q Querier) (GlobalPreferences, error) {
	var p GlobalPreferences
	err := q.QueryRow(ctx, `SELECT allow_registrations, allow_affinity FROM global_preferences WHERE id = 1`).
		Scan(&p.AllowRegistrations, &p.AllowAffinity)
	return p, err
}

// MergeGlobalPreferences changes only the given settings, in one statement, so
// that an overlapping change of the other one is kept, and returns the result.
func MergeGlobalPreferences(ctx context.Context, q Querier, allowRegistrations, allowAffinity *bool) (GlobalPreferences, error) {
	var p GlobalPreferences
	err := q.QueryRow(ctx, `UPDATE global_preferences SET allow_registrations = coalesce($1, allow_registrations),
		allow_affinity = coalesce($2, allow_affinity) WHERE id = 1 RETURNING allow_registrations, allow_affinity`,
		allowRegistrations, allowAffinity).Scan(&p.AllowRegistrations, &p.AllowAffinity)
	return p, err
}

// SaveGlobalPreferences stores the instance-wide settings.
func SaveGlobalPreferences(ctx context.Context, q Querier, p GlobalPreferences) error {
	_, err := q.Exec(ctx, `UPDATE global_preferences SET allow_registrations = $1, allow_affinity = $2 WHERE id = 1`,
		p.AllowRegistrations, p.AllowAffinity)
	return err
}
