-- +goose Up

-- New releases of followed artists. releases, artist_releases and
-- release_checks cache public Spotify data and are shared by all users;
-- what a user sees is selected by followed_artists.
CREATE TABLE releases (
    id                     text PRIMARY KEY,
    name                   text NOT NULL,
    album_type             text NOT NULL DEFAULT '',
    artists                jsonb NOT NULL DEFAULT '[]'::jsonb,
    images                 jsonb NOT NULL DEFAULT '[]'::jsonb,
    release_date           text NOT NULL DEFAULT '',
    release_date_precision text NOT NULL DEFAULT '',
    sort_date              date, -- NULL when release_date cannot be read
    discovered_at          timestamptz NOT NULL
);
CREATE INDEX releases_sort_date_idx ON releases (sort_date DESC, id);

CREATE TABLE artist_releases (
    artist_id   text NOT NULL,
    release_id  text NOT NULL REFERENCES releases (id) ON DELETE CASCADE,
    album_group text NOT NULL, -- album or single
    PRIMARY KEY (artist_id, release_id)
);
CREATE INDEX artist_releases_release_idx ON artist_releases (release_id);

CREATE TABLE release_checks (
    artist_id     text PRIMARY KEY,
    next_check_at timestamptz NOT NULL,
    checked_at    timestamptz,
    album_total   integer,
    single_total  integer
);

CREATE TABLE followed_artists (
    user_id   text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    artist_id text NOT NULL,
    name      text NOT NULL DEFAULT '',
    PRIMARY KEY (user_id, artist_id)
);
CREATE INDEX followed_artists_artist_idx ON followed_artists (artist_id);

CREATE TABLE release_state (
    user_id      text PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    sync_next_at timestamptz NOT NULL DEFAULT 'epoch', -- follow list is due
    synced_at    timestamptz, -- last listing
    capped       boolean NOT NULL DEFAULT false, -- list longer than read
    refreshed_at timestamptz, -- last manual refresh
    seen_at      timestamptz  -- last visit of the page
);

-- +goose Down
DROP TABLE release_state;
DROP TABLE followed_artists;
DROP TABLE release_checks;
DROP TABLE artist_releases;
DROP TABLE releases;
