-- +goose Up
-- Zero means that the order has none, like in the engine.
ALTER TABLE orders
    ADD COLUMN take_profit bigint NOT NULL DEFAULT 0,
    ADD COLUMN stop_loss   bigint NOT NULL DEFAULT 0;

-- Every take-profit and stop-loss that a position has had.
CREATE TABLE triggers (
    id             uuid PRIMARY KEY,
    user_id        uuid NOT NULL REFERENCES users (id),
    symbol         text NOT NULL,
    kind           text NOT NULL CHECK (kind IN ('take_profit', 'stop_loss')),
    price          bigint NOT NULL, -- in ticks
    status         text NOT NULL CHECK (status IN ('active', 'triggered', 'cancelled')),
    reason         text NOT NULL,
    command_offset bigint NOT NULL,
    created_at     timestamptz NOT NULL,
    updated_at     timestamptz NOT NULL
);

CREATE INDEX triggers_history ON triggers (user_id, id DESC);

REVOKE DELETE, TRUNCATE ON triggers FROM exchange_app;

-- +goose Down
DROP TABLE triggers;
ALTER TABLE orders DROP COLUMN take_profit, DROP COLUMN stop_loss;
