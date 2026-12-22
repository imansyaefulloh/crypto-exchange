-- +goose Up
-- Public trades, without the names of the traders. A hypertable is split into
-- one piece per day, so deleting an old day is as easy as deleting a file.
CREATE TABLE trades (
    symbol     text NOT NULL,
    trade_id   bigint NOT NULL,
    price      bigint NOT NULL, -- in ticks
    qty        bigint NOT NULL, -- in lots
    taker_side text NOT NULL CHECK (taker_side IN ('buy', 'sell')),
    created_at timestamptz NOT NULL,
    PRIMARY KEY (symbol, trade_id, created_at)
) WITH (
    timescaledb.hypertable, timescaledb.partition_column = 'created_at',
    timescaledb.chunk_interval = '1 day', timescaledb.columnstore = false
);

-- Fills from before this table existed. Every trade has exactly one taker.
INSERT INTO trades (symbol, trade_id, price, qty, taker_side, created_at)
SELECT symbol, trade_id, price, qty, side, created_at FROM fills WHERE role = 'taker';

SELECT add_retention_policy('trades', INTERVAL '30 days');

REVOKE UPDATE, DELETE, TRUNCATE ON trades FROM exchange_app;

-- +goose Down
DROP TABLE trades;
