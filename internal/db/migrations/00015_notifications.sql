-- +goose Up

-- Notifications through the owner's Apprise API (see internal/notify). The
-- address of Apprise is not stored: it comes from the environment only.

-- Events for the whole server and the delivery options (admins).
CREATE TABLE notify_settings (
    id          integer PRIMARY KEY CHECK (id = 1),
    events      jsonb NOT NULL DEFAULT '{}'::jsonb, -- event -> on
    tags        jsonb NOT NULL DEFAULT '{}'::jsonb, -- category -> Apprise tag
    quiet_start text NOT NULL DEFAULT '',           -- HH:MM, '' = no quiet hours
    quiet_end   text NOT NULL DEFAULT '',
    digest_time text NOT NULL DEFAULT '09:00',
    max_per_day integer NOT NULL DEFAULT 20         -- 0 = no limit
);

-- Events about an account's own music, switched by the account itself.
CREATE TABLE notify_user_settings (
    user_id text PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    events  jsonb NOT NULL DEFAULT '{}'::jsonb
);

-- How far an enabled event was looked at (user_id '' = the server). A row is
-- created when the event is switched on, so older things are not announced.
CREATE TABLE notify_watermarks (
    event   text NOT NULL,
    user_id text NOT NULL DEFAULT '',
    since   timestamptz NOT NULL,
    cursor  bigint NOT NULL DEFAULT 0, -- playlist version or top snapshot id
    PRIMARY KEY (event, user_id)
);

-- Problems that are going on: one message at the start, one when solved.
CREATE TABLE notify_problems (
    key     text PRIMARY KEY,
    event   text NOT NULL,
    user_id text REFERENCES users (id) ON DELETE CASCADE,
    since   timestamptz NOT NULL
);

-- Messages to deliver. dedupe_key makes every message happen once, so rows
-- stay (one per thing that happened); title and body are emptied when the
-- message is done.
CREATE TABLE notify_outbox (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    dedupe_key text NOT NULL UNIQUE,
    event      text NOT NULL,
    category   text NOT NULL,
    user_id    text REFERENCES users (id) ON DELETE CASCADE,
    title      text NOT NULL DEFAULT '',
    body       text NOT NULL DEFAULT '',
    type       text NOT NULL DEFAULT 'info',
    status     text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sending', 'sent', 'failed', 'skipped')),
    attempts   integer NOT NULL DEFAULT 0,
    error      text NOT NULL DEFAULT '', -- code, never an address
    counted    boolean NOT NULL DEFAULT false, -- one message of the daily maximum
    created_at timestamptz NOT NULL,
    not_before timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    done_at    timestamptz
);
CREATE INDEX notify_outbox_pending ON notify_outbox (not_before, id) WHERE status = 'pending';
CREATE INDEX notify_outbox_done ON notify_outbox (done_at);

-- Small values of the server: last announced version, end of a Spotify pause.
CREATE TABLE app_state (
    key   text PRIMARY KEY,
    value text NOT NULL
);

-- Background jobs of an account that fail at the moment.
CREATE TABLE job_failures (
    job       text NOT NULL, -- backup, skips
    user_id   text NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    failed_at timestamptz NOT NULL, -- first failure in a row
    PRIMARY KEY (job, user_id)
);

-- +goose Down
DROP TABLE job_failures, app_state, notify_outbox, notify_problems, notify_watermarks, notify_user_settings, notify_settings;
