-- +goose Up

-- Cleanup actions are written before the first change on Spotify and updated
-- while it runs, so an interrupted apply or dedupe can be undone.
-- incomplete: the operation did not finish. locked_at: an apply, dedupe or
-- undo is working on the row (stale after a crash).
ALTER TABLE cleanup_actions
    ADD COLUMN incomplete boolean NOT NULL DEFAULT false,
    ADD COLUMN locked_at  timestamptz;

-- +goose Down
ALTER TABLE cleanup_actions DROP COLUMN incomplete, DROP COLUMN locked_at;
