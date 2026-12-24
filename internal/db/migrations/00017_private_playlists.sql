-- +goose Up
-- Names of played playlists were kept in one table for everybody, so one
-- account (or a share link) could read the name of another account's private
-- playlist. They are now per account, with whether Spotify reports the
-- playlist as public. The stored names are dropped and fetched again, except
-- the generated "Liked Songs" playlists, which the statistics need to group.
ALTER TABLE playlist_backups ADD COLUMN public boolean NOT NULL DEFAULT false;

ALTER TABLE context_names RENAME TO context_names_shared;
ALTER TABLE context_names_shared RENAME CONSTRAINT context_names_pkey TO context_names_shared_pkey;
CREATE TABLE context_names (
    user_id    text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    uri        text NOT NULL,
    name       text,
    image      text,
    owner_id   text,
    owner_name text,
    public     boolean NOT NULL DEFAULT false,
    status     integer NOT NULL DEFAULT 200, -- HTTP status of the last fetch (404: not available)
    fetched_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, uri)
);
INSERT INTO context_names (user_id, uri, name, image, status, fetched_at)
SELECT p.user_id, s.uri, s.name, s.image, s.status, s.fetched_at
FROM context_names_shared s
JOIN (SELECT user_id, context_uri FROM plays UNION SELECT user_id, context_uri FROM playback_events) p ON p.context_uri = s.uri
WHERE s.name IN ('Liked Songs', 'Lieblingssongs') AND s.uri LIKE 'spotify:playlist:37i9dQZF%';
DROP TABLE context_names_shared;

-- +goose Down
DROP TABLE context_names;
CREATE TABLE context_names (
    uri        text PRIMARY KEY,
    name       text,
    image      text,
    owner_name text,
    status     integer NOT NULL DEFAULT 200,
    fetched_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE playlist_backups DROP COLUMN public;
