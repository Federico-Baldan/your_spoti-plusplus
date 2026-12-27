package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SpotifyLimits keeps the Spotify request counters and pauses in app_state.
type SpotifyLimits struct{ Pool *pgxpool.Pool }

const spotifyLimitsKey = "spotify_limits"

// LoadLimits returns the stored value, "" when there is none.
func (s SpotifyLimits) LoadLimits(ctx context.Context) (string, error) {
	var v string
	err := s.Pool.QueryRow(ctx, `SELECT value FROM app_state WHERE key = $1`, spotifyLimitsKey).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SaveLimits replaces the stored value.
func (s SpotifyLimits) SaveLimits(ctx context.Context, v string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO app_state (key, value) VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET value = $2`, spotifyLimitsKey, v)
	return err
}
