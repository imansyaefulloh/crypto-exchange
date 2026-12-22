-- +goose Up
CREATE TABLE users (
    -- UUIDv7 values increase over time, which keeps the index compact.
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    -- Always stored in lower case, so one address can't register twice.
    email         text NOT NULL UNIQUE CHECK (email = lower(email)),
    password_hash text NOT NULL,
    verified_at   timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now()
);

-- Emails waiting to be sent. A job is saved in the same transaction as the
-- change that caused it, so one can't exist without the other.
CREATE TABLE email_jobs (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id         uuid NOT NULL REFERENCES users (id),
    kind            text NOT NULL CHECK (kind IN ('verify', 'already_registered', 'reset')),
    attempts        int NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    sent_at         timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX email_jobs_waiting ON email_jobs (next_attempt_at) WHERE sent_at IS NULL;

-- +goose Down
DROP TABLE email_jobs;
DROP TABLE users;
