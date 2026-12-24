-- +goose Up

-- The tables of the listening reports get the name of the feature. Only names
-- change; rows, files and share links stay.
ALTER TABLE wrapped RENAME TO reports;
ALTER TABLE wrapped_files RENAME TO report_files;
ALTER TABLE report_files RENAME COLUMN wrapped_id TO report_id;
ALTER INDEX wrapped_user RENAME TO reports_user;

-- Keys and, from PostgreSQL 18 on, NOT NULL constraints carry the table name.
-- +goose StatementBegin
DO $$
DECLARE c record;
BEGIN
    FOR c IN SELECT conname::text AS name, conrelid::regclass::text AS tbl FROM pg_constraint
        WHERE conrelid IN ('reports'::regclass, 'report_files'::regclass)
    LOOP
        EXECUTE format('ALTER TABLE %s RENAME CONSTRAINT %I TO %I', c.tbl, c.name,
            replace(regexp_replace(regexp_replace(c.name, '^wrapped_files_', 'report_files_'),
                '^wrapped_', 'reports_'), '_wrapped_id', '_report_id'));
    END LOOP;
END $$;
-- +goose StatementEnd

-- An index keeps the column names it was built with.
ALTER TABLE report_files_pkey RENAME COLUMN wrapped_id TO report_id;

-- +goose Down
ALTER TABLE report_files_pkey RENAME COLUMN report_id TO wrapped_id;
-- +goose StatementBegin
DO $$
DECLARE c record;
BEGIN
    FOR c IN SELECT conname::text AS name, conrelid::regclass::text AS tbl FROM pg_constraint
        WHERE conrelid IN ('reports'::regclass, 'report_files'::regclass)
    LOOP
        EXECUTE format('ALTER TABLE %s RENAME CONSTRAINT %I TO %I', c.tbl, c.name,
            replace(regexp_replace(regexp_replace(c.name, '^report_files_', 'wrapped_files_'),
                '^reports_', 'wrapped_'), '_report_id', '_wrapped_id'));
    END LOOP;
END $$;
-- +goose StatementEnd
ALTER INDEX reports_user RENAME TO wrapped_user;
ALTER TABLE report_files RENAME COLUMN report_id TO wrapped_id;
ALTER TABLE report_files RENAME TO wrapped_files;
ALTER TABLE reports RENAME TO wrapped;
