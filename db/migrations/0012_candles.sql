-- +goose Up
-- A continuous aggregate remembers the result of a query and refreshes only
-- what has changed. With materialized_only = false, it adds the newest trades
-- by itself, so a candle is right even before the next refresh.
--
-- The refresh looks back 29 days. It must never look at the trades that the
-- retention policy has deleted, because it would delete their candles too.

CREATE MATERIALIZED VIEW candles_1m WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT symbol, time_bucket(INTERVAL '1 minute', created_at) AS start,
    first(price, trade_id) AS open, max(price) AS high, min(price) AS low, last(price, trade_id) AS close, sum(qty)::bigint AS volume
FROM trades GROUP BY 1, 2 WITH NO DATA;
SELECT add_continuous_aggregate_policy('candles_1m', start_offset => INTERVAL '29 days', end_offset => INTERVAL '1 minute', schedule_interval => INTERVAL '1 minute');
SELECT add_retention_policy('candles_1m', INTERVAL '1 year');

CREATE MATERIALIZED VIEW candles_5m WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT symbol, time_bucket(INTERVAL '5 minutes', created_at) AS start,
    first(price, trade_id) AS open, max(price) AS high, min(price) AS low, last(price, trade_id) AS close, sum(qty)::bigint AS volume
FROM trades GROUP BY 1, 2 WITH NO DATA;
SELECT add_continuous_aggregate_policy('candles_5m', start_offset => INTERVAL '29 days', end_offset => INTERVAL '5 minutes', schedule_interval => INTERVAL '5 minutes');
SELECT add_retention_policy('candles_5m', INTERVAL '1 year');

CREATE MATERIALIZED VIEW candles_15m WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT symbol, time_bucket(INTERVAL '15 minutes', created_at) AS start,
    first(price, trade_id) AS open, max(price) AS high, min(price) AS low, last(price, trade_id) AS close, sum(qty)::bigint AS volume
FROM trades GROUP BY 1, 2 WITH NO DATA;
SELECT add_continuous_aggregate_policy('candles_15m', start_offset => INTERVAL '29 days', end_offset => INTERVAL '15 minutes', schedule_interval => INTERVAL '15 minutes');
SELECT add_retention_policy('candles_15m', INTERVAL '1 year');

CREATE MATERIALIZED VIEW candles_1h WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT symbol, time_bucket(INTERVAL '1 hour', created_at) AS start,
    first(price, trade_id) AS open, max(price) AS high, min(price) AS low, last(price, trade_id) AS close, sum(qty)::bigint AS volume
FROM trades GROUP BY 1, 2 WITH NO DATA;
SELECT add_continuous_aggregate_policy('candles_1h', start_offset => INTERVAL '29 days', end_offset => INTERVAL '1 hour', schedule_interval => INTERVAL '30 minutes');
SELECT add_retention_policy('candles_1h', INTERVAL '1 year');

CREATE MATERIALIZED VIEW candles_4h WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT symbol, time_bucket(INTERVAL '4 hours', created_at) AS start,
    first(price, trade_id) AS open, max(price) AS high, min(price) AS low, last(price, trade_id) AS close, sum(qty)::bigint AS volume
FROM trades GROUP BY 1, 2 WITH NO DATA;
SELECT add_continuous_aggregate_policy('candles_4h', start_offset => INTERVAL '29 days', end_offset => INTERVAL '4 hours', schedule_interval => INTERVAL '1 hour');
SELECT add_retention_policy('candles_4h', INTERVAL '1 year');

CREATE MATERIALIZED VIEW candles_1d WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT symbol, time_bucket(INTERVAL '1 day', created_at) AS start,
    first(price, trade_id) AS open, max(price) AS high, min(price) AS low, last(price, trade_id) AS close, sum(qty)::bigint AS volume
FROM trades GROUP BY 1, 2 WITH NO DATA;
SELECT add_continuous_aggregate_policy('candles_1d', start_offset => INTERVAL '29 days', end_offset => INTERVAL '1 day', schedule_interval => INTERVAL '1 hour');
SELECT add_retention_policy('candles_1d', INTERVAL '1 year');

-- One name for all of them. A query with a fixed interval reads only one part.
CREATE VIEW candles AS
SELECT '1m' AS interval, * FROM candles_1m
UNION ALL
SELECT '5m' AS interval, * FROM candles_5m
UNION ALL
SELECT '15m' AS interval, * FROM candles_15m
UNION ALL
SELECT '1h' AS interval, * FROM candles_1h
UNION ALL
SELECT '4h' AS interval, * FROM candles_4h
UNION ALL
SELECT '1d' AS interval, * FROM candles_1d;

-- +goose Down
DROP VIEW candles;
DROP MATERIALIZED VIEW candles_1m;
DROP MATERIALIZED VIEW candles_5m;
DROP MATERIALIZED VIEW candles_15m;
DROP MATERIALIZED VIEW candles_1h;
DROP MATERIALIZED VIEW candles_4h;
DROP MATERIALIZED VIEW candles_1d;
