-- +goose Up
-- The redirect URI that received the approval, shown in the list of
-- connections. Empty for connections approved before.
ALTER TABLE oauth_grants ADD COLUMN redirect_uri text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE oauth_grants DROP COLUMN redirect_uri;
