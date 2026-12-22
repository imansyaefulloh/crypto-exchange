-- +goose Up
-- The rate of every settlement. Anyone may see it.
CREATE TABLE funding_rates (
    symbol     text NOT NULL,
    settled_at timestamptz NOT NULL,
    rate       bigint NOT NULL, -- in millionths, positive when longs pay
    mark_price bigint NOT NULL, -- in ticks
    PRIMARY KEY (symbol, settled_at)
);

-- What each user received or paid.
CREATE TABLE funding_payments (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users (id),
    symbol     text NOT NULL,
    amount     bigint NOT NULL, -- in millionths of a USDT, negative when paid
    size       bigint NOT NULL, -- in lots, negative for a short position
    rate       bigint NOT NULL,
    mark_price bigint NOT NULL,
    created_at timestamptz NOT NULL,
    UNIQUE (symbol, created_at, user_id)
);

CREATE INDEX funding_payments_history ON funding_payments (user_id, id DESC);

REVOKE UPDATE, DELETE, TRUNCATE ON funding_rates, funding_payments FROM exchange_app;

-- +goose Down
DROP TABLE funding_payments, funding_rates;
