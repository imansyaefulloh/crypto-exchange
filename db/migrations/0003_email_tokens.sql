-- +goose Up
CREATE TABLE email_tokens (
    -- Only a hash is stored, so a stolen copy of this table opens nothing.
    token_hash bytea PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users (id),
    kind       text NOT NULL CHECK (kind IN ('verify', 'reset')),
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX email_tokens_user ON email_tokens (user_id, kind);

-- +goose Down
DROP TABLE email_tokens;
