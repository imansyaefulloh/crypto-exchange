-- +goose Up
ALTER TABLE users ADD COLUMN is_admin boolean NOT NULL DEFAULT false;

-- What admins have done. The services can only add rows.
CREATE TABLE admin_actions (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    admin_id   uuid NOT NULL REFERENCES users (id),
    action     text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
REVOKE UPDATE, DELETE, TRUNCATE ON admin_actions FROM exchange_app;

-- The services may write only these columns of a user. Even a bug in the API
-- can't make somebody an admin or a bot.
REVOKE INSERT, UPDATE ON users FROM exchange_app;
GRANT INSERT (email, password_hash, verified_at), UPDATE (password_hash, verified_at) ON users TO exchange_app;

-- +goose Down
REVOKE INSERT (email, password_hash, verified_at), UPDATE (password_hash, verified_at) ON users FROM exchange_app;
GRANT INSERT, UPDATE ON users TO exchange_app;
DROP TABLE admin_actions;
ALTER TABLE users DROP COLUMN is_admin;
