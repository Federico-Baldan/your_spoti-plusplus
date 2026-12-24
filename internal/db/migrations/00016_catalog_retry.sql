-- +goose Up

-- A placeholder Spotify cannot answer for is pushed back, so that it does not
-- keep the others from being fetched.
ALTER TABLE catalog_pending ADD COLUMN failures integer NOT NULL DEFAULT 0;
ALTER TABLE catalog_pending ADD COLUMN retry_at timestamptz NOT NULL DEFAULT now();

-- +goose Down
ALTER TABLE catalog_pending DROP COLUMN retry_at;
ALTER TABLE catalog_pending DROP COLUMN failures;
