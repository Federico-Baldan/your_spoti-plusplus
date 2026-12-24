-- +goose Up
-- The authorization server for MCP clients is now built on
-- authelia.com/provider/oauth2. Codes and tokens have another format, so every
-- connection has to be approved once more; registered clients keep working.
DELETE FROM oauth_grants; -- takes the tokens with it

DROP TABLE oauth_codes;
CREATE TABLE oauth_codes (
    code_hash  text PRIMARY KEY, -- signature of the code, not the code
    client_id  text NOT NULL REFERENCES oauth_clients (id) ON DELETE CASCADE,
    user_id    text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    request    jsonb NOT NULL, -- the approved authorization request
    pkce       jsonb,          -- the request with its code challenge
    expires_at timestamptz NOT NULL,
    used_at    timestamptz
);

ALTER TABLE oauth_tokens ADD COLUMN request jsonb NOT NULL DEFAULT '{}';

-- A client must use a new PKCE code challenge for every authorization.
CREATE TABLE oauth_pkce_challenges (
    client_id      text NOT NULL REFERENCES oauth_clients (id) ON DELETE CASCADE,
    challenge_hash bytea NOT NULL,
    expires_at     timestamptz NOT NULL,
    PRIMARY KEY (client_id, challenge_hash)
);

-- +goose Down
DELETE FROM oauth_grants;
DROP TABLE oauth_pkce_challenges;
ALTER TABLE oauth_tokens DROP COLUMN request;
DROP TABLE oauth_codes;
CREATE TABLE oauth_codes (
    code_hash      text PRIMARY KEY,
    client_id      text NOT NULL REFERENCES oauth_clients (id) ON DELETE CASCADE,
    user_id        text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    redirect_uri   text NOT NULL,
    code_challenge text NOT NULL,
    scope          text NOT NULL DEFAULT '',
    resource       text NOT NULL DEFAULT '',
    expires_at     timestamptz NOT NULL,
    used_at        timestamptz
);
