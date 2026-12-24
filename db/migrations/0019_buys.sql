-- +goose Up
-- How much of the volume was bought by takers, who decided to trade now. The
-- rest was sold by them. A continuous aggregate can't get another column, and
-- making the candles again would lose the ones whose trades are deleted.
--
-- So the buys are counted on their own, only for these four lengths. All others
-- are sums of them. That is less work than thirteen more aggregates.

CREATE MATERIALIZED VIEW buys_1m WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT symbol, time_bucket(INTERVAL '1 minute', created_at) AS start, coalesce(sum(qty) FILTER (WHERE taker_side = 'buy'), 0)::bigint AS bought
FROM trades GROUP BY 1, 2 WITH NO DATA;
SELECT add_continuous_aggregate_policy('buys_1m', start_offset => INTERVAL '29 days', end_offset => INTERVAL '1 minute', schedule_interval => INTERVAL '1 minute');
SELECT add_retention_policy('buys_1m', INTERVAL '1 year');

CREATE MATERIALIZED VIEW buys_15m WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT symbol, time_bucket(INTERVAL '15 minutes', created_at) AS start, coalesce(sum(qty) FILTER (WHERE taker_side = 'buy'), 0)::bigint AS bought
FROM trades GROUP BY 1, 2 WITH NO DATA;
SELECT add_continuous_aggregate_policy('buys_15m', start_offset => INTERVAL '29 days', end_offset => INTERVAL '15 minutes', schedule_interval => INTERVAL '15 minutes');
SELECT add_retention_policy('buys_15m', INTERVAL '1 year');

CREATE MATERIALIZED VIEW buys_1h WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT symbol, time_bucket(INTERVAL '1 hour', created_at) AS start, coalesce(sum(qty) FILTER (WHERE taker_side = 'buy'), 0)::bigint AS bought
FROM trades GROUP BY 1, 2 WITH NO DATA;
SELECT add_continuous_aggregate_policy('buys_1h', start_offset => INTERVAL '29 days', end_offset => INTERVAL '1 hour', schedule_interval => INTERVAL '30 minutes');
SELECT add_retention_policy('buys_1h', INTERVAL '1 year');

CREATE MATERIALIZED VIEW buys_1d WITH (timescaledb.continuous, timescaledb.materialized_only = false) AS
SELECT symbol, time_bucket(INTERVAL '1 day', created_at) AS start, coalesce(sum(qty) FILTER (WHERE taker_side = 'buy'), 0)::bigint AS bought
FROM trades GROUP BY 1, 2 WITH NO DATA;
SELECT add_continuous_aggregate_policy('buys_1d', start_offset => INTERVAL '29 days', end_offset => INTERVAL '1 day', schedule_interval => INTERVAL '1 hour');
SELECT add_retention_policy('buys_1d', INTERVAL '1 year');

CREATE VIEW buys AS
SELECT '1m' AS part, * FROM buys_1m
UNION ALL
SELECT '15m' AS part, * FROM buys_15m
UNION ALL
SELECT '1h' AS part, * FROM buys_1h
UNION ALL
SELECT '1d' AS part, * FROM buys_1d;

-- +goose Down
DROP VIEW buys;
DROP MATERIALIZED VIEW buys_1m;
DROP MATERIALIZED VIEW buys_15m;
DROP MATERIALIZED VIEW buys_1h;
DROP MATERIALIZED VIEW buys_1d;
