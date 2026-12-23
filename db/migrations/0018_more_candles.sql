-- +goose Up
-- More lengths for the chart, made like the ones in 0012_candles.sql. They
-- begin with the trades that still exist, which are up to 30 days old.

CREATE MATERIALIZED VIEW candles_3m WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT symbol, time_bucket(INTERVAL '3 minutes', created_at) AS start,
    first(price, trade_id) AS open, max(price) AS high, min(price) AS low, last(price, trade_id) AS close, sum(qty)::bigint AS volume
FROM trades GROUP BY 1, 2 WITH NO DATA;
SELECT add_continuous_aggregate_policy('candles_3m', start_offset => INTERVAL '29 days', end_offset => INTERVAL '3 minutes', schedule_interval => INTERVAL '3 minutes');
SELECT add_retention_policy('candles_3m', INTERVAL '1 year');

CREATE MATERIALIZED VIEW candles_30m WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT symbol, time_bucket(INTERVAL '30 minutes', created_at) AS start,
    first(price, trade_id) AS open, max(price) AS high, min(price) AS low, last(price, trade_id) AS close, sum(qty)::bigint AS volume
FROM trades GROUP BY 1, 2 WITH NO DATA;
SELECT add_continuous_aggregate_policy('candles_30m', start_offset => INTERVAL '29 days', end_offset => INTERVAL '30 minutes', schedule_interval => INTERVAL '30 minutes');
SELECT add_retention_policy('candles_30m', INTERVAL '1 year');

CREATE MATERIALIZED VIEW candles_2h WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT symbol, time_bucket(INTERVAL '2 hours', created_at) AS start,
    first(price, trade_id) AS open, max(price) AS high, min(price) AS low, last(price, trade_id) AS close, sum(qty)::bigint AS volume
FROM trades GROUP BY 1, 2 WITH NO DATA;
SELECT add_continuous_aggregate_policy('candles_2h', start_offset => INTERVAL '29 days', end_offset => INTERVAL '2 hours', schedule_interval => INTERVAL '1 hour');
SELECT add_retention_policy('candles_2h', INTERVAL '1 year');

CREATE MATERIALIZED VIEW candles_6h WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT symbol, time_bucket(INTERVAL '6 hours', created_at) AS start,
    first(price, trade_id) AS open, max(price) AS high, min(price) AS low, last(price, trade_id) AS close, sum(qty)::bigint AS volume
FROM trades GROUP BY 1, 2 WITH NO DATA;
SELECT add_continuous_aggregate_policy('candles_6h', start_offset => INTERVAL '29 days', end_offset => INTERVAL '6 hours', schedule_interval => INTERVAL '1 hour');
SELECT add_retention_policy('candles_6h', INTERVAL '1 year');

CREATE MATERIALIZED VIEW candles_8h WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT symbol, time_bucket(INTERVAL '8 hours', created_at) AS start,
    first(price, trade_id) AS open, max(price) AS high, min(price) AS low, last(price, trade_id) AS close, sum(qty)::bigint AS volume
FROM trades GROUP BY 1, 2 WITH NO DATA;
SELECT add_continuous_aggregate_policy('candles_8h', start_offset => INTERVAL '29 days', end_offset => INTERVAL '8 hours', schedule_interval => INTERVAL '1 hour');
SELECT add_retention_policy('candles_8h', INTERVAL '1 year');

CREATE MATERIALIZED VIEW candles_12h WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT symbol, time_bucket(INTERVAL '12 hours', created_at) AS start,
    first(price, trade_id) AS open, max(price) AS high, min(price) AS low, last(price, trade_id) AS close, sum(qty)::bigint AS volume
FROM trades GROUP BY 1, 2 WITH NO DATA;
SELECT add_continuous_aggregate_policy('candles_12h', start_offset => INTERVAL '29 days', end_offset => INTERVAL '12 hours', schedule_interval => INTERVAL '1 hour');
SELECT add_retention_policy('candles_12h', INTERVAL '1 year');

CREATE MATERIALIZED VIEW candles_1w WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT symbol, time_bucket(INTERVAL '1 week', created_at) AS start,
    first(price, trade_id) AS open, max(price) AS high, min(price) AS low, last(price, trade_id) AS close, sum(qty)::bigint AS volume
FROM trades GROUP BY 1, 2 WITH NO DATA;
SELECT add_continuous_aggregate_policy('candles_1w', start_offset => INTERVAL '29 days', end_offset => INTERVAL '1 week', schedule_interval => INTERVAL '1 day');
SELECT add_retention_policy('candles_1w', INTERVAL '1 year');

CREATE OR REPLACE VIEW candles AS
SELECT '1m' AS interval, * FROM candles_1m
UNION ALL
SELECT '3m' AS interval, * FROM candles_3m
UNION ALL
SELECT '5m' AS interval, * FROM candles_5m
UNION ALL
SELECT '15m' AS interval, * FROM candles_15m
UNION ALL
SELECT '30m' AS interval, * FROM candles_30m
UNION ALL
SELECT '1h' AS interval, * FROM candles_1h
UNION ALL
SELECT '2h' AS interval, * FROM candles_2h
UNION ALL
SELECT '4h' AS interval, * FROM candles_4h
UNION ALL
SELECT '6h' AS interval, * FROM candles_6h
UNION ALL
SELECT '8h' AS interval, * FROM candles_8h
UNION ALL
SELECT '12h' AS interval, * FROM candles_12h
UNION ALL
SELECT '1d' AS interval, * FROM candles_1d
UNION ALL
SELECT '1w' AS interval, * FROM candles_1w;

-- +goose Down
CREATE OR REPLACE VIEW candles AS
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
DROP MATERIALIZED VIEW candles_3m;
DROP MATERIALIZED VIEW candles_30m;
DROP MATERIALIZED VIEW candles_2h;
DROP MATERIALIZED VIEW candles_6h;
DROP MATERIALIZED VIEW candles_8h;
DROP MATERIALIZED VIEW candles_12h;
DROP MATERIALIZED VIEW candles_1w;
