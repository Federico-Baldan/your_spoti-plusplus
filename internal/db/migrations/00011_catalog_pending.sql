-- +goose Up

-- Albums and artists stored with only the details of a track (the lookup at
-- Spotify failed). The tracker fetches them later.
CREATE TABLE catalog_pending (
    kind text NOT NULL CHECK (kind IN ('albums', 'artists')),
    id   text NOT NULL,
    PRIMARY KEY (kind, id)
);

-- +goose Down
DROP TABLE catalog_pending;
