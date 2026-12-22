-- +goose Up
-- Bots are normal accounts, but nobody can log in to them: the password hash
-- matches nothing, and the API refuses addresses that end in ".invalid".
ALTER TABLE users ADD COLUMN is_bot boolean NOT NULL DEFAULT false;

-- The simulator uses the same ids.
INSERT INTO users (id, email, password_hash, verified_at, is_bot) VALUES
    ('00000000-0000-7000-8000-000000000001', 'market-maker@bots.invalid', '!', now(), true),
    ('00000000-0000-7000-8000-000000000002', 'noise-trader@bots.invalid', '!', now(), true);

-- +goose Down
DELETE FROM users WHERE is_bot;
ALTER TABLE users DROP COLUMN is_bot;
