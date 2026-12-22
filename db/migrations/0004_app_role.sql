-- +goose Up
-- The services log in as members of this role. It can use the tables but
-- can't change their structure, and it can't rewrite the ledger. Roles belong
-- to the whole server, so another database may have created it already.
-- +goose StatementBegin
DO $$
BEGIN
    CREATE ROLE exchange_app NOLOGIN;
EXCEPTION WHEN duplicate_object OR unique_violation THEN
    NULL;
END $$;
-- +goose StatementEnd

GRANT USAGE ON SCHEMA public TO exchange_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON users, email_jobs, email_tokens TO exchange_app;
-- The same for every table that a later migration adds.
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO exchange_app;

-- +goose Down
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE ALL ON TABLES FROM exchange_app;
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM exchange_app;
REVOKE USAGE ON SCHEMA public FROM exchange_app;
