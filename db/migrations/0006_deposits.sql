-- +goose Up
CREATE TABLE deposits (
    id              uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id         uuid NOT NULL REFERENCES users (id),
    idempotency_key text NOT NULL,
    amount          bigint NOT NULL CHECK (amount > 0),
    status          text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'completed', 'rejected')),
    created_at      timestamptz NOT NULL DEFAULT now(),
    completed_at    timestamptz,
    -- Pressing the button twice can't create two deposits.
    UNIQUE (user_id, idempotency_key)
);

CREATE INDEX deposits_history ON deposits (user_id, created_at);

-- +goose Down
DROP TABLE deposits;
