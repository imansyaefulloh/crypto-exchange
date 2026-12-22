-- +goose Up
-- One row for each side of a trade.
CREATE TABLE fills (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id     uuid NOT NULL,
    user_id      uuid NOT NULL REFERENCES users (id),
    symbol       text NOT NULL,
    trade_id     bigint NOT NULL,
    side         text NOT NULL CHECK (side IN ('buy', 'sell')),
    -- The maker's order was waiting in the book. The taker's order met it.
    role         text NOT NULL CHECK (role IN ('maker', 'taker')),
    price        bigint NOT NULL, -- in ticks
    qty          bigint NOT NULL, -- in lots
    fee          bigint NOT NULL, -- in millionths of a USDT, like the next one
    realized_pnl bigint NOT NULL,
    created_at   timestamptz NOT NULL,
    UNIQUE (symbol, trade_id, role)
);

CREATE INDEX fills_history ON fills (user_id, id DESC);

REVOKE UPDATE, DELETE, TRUNCATE ON fills FROM exchange_app;

-- +goose Down
DROP TABLE fills;
