-- +goose Up

-- Last Spotify login of the user: the refresh token ends 180 days after it.
-- NULL for accounts from before this column.
ALTER TABLE users ADD COLUMN authorized_at timestamptz;

-- +goose Down
ALTER TABLE users DROP COLUMN authorized_at;
