-- +goose Up

-- Genres from MusicBrainz (optional, GENRE_LOOKUP=musicbrainz) for artists
-- Spotify gives no genres for. Shared by all users, like the catalog;
-- artists.genres stays as Spotify sent it.
CREATE TABLE artist_genre_lookups (
    artist_id  text PRIMARY KEY, -- Spotify id
    mbid       text,             -- MusicBrainz artist, NULL when unknown there
    status     text NOT NULL CHECK (status IN ('mapped', 'done', 'miss')),
    checked_at timestamptz NOT NULL
);
CREATE INDEX artist_genre_lookups_pending ON artist_genre_lookups (checked_at) WHERE status = 'mapped';

CREATE TABLE artist_genres (
    artist_id text NOT NULL,
    genre     text NOT NULL,
    weight    integer NOT NULL, -- votes at MusicBrainz
    PRIMARY KEY (artist_id, genre)
);

-- +goose Down
DROP TABLE artist_genres;
DROP TABLE artist_genre_lookups;
