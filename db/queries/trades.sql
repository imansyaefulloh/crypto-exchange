-- name: SaveTrade :exec
INSERT INTO trades (symbol, trade_id, price, qty, taker_side, created_at)
VALUES (@symbol, @trade_id, @price, @qty, @taker_side, @created_at);

-- name: ListTrades :many
SELECT * FROM trades WHERE symbol = @symbol ORDER BY created_at DESC, trade_id DESC LIMIT @page_size;

-- name: LastTradeTime :one
SELECT created_at FROM trades WHERE symbol = @symbol ORDER BY created_at DESC LIMIT 1;

-- name: ListCandles :many
-- The casts are for sqlc, which doesn't know TimescaleDB's functions. The buys
-- of a candle are the sum of its parts. If they are unknown, half of the volume
-- is neutral.
WITH bought AS (
    SELECT time_bucket(@length::interval, p.start) AS bucket, sum(p.bought) AS qty FROM buys p
    WHERE p.symbol = @symbol AND p.part = @part AND p.start >= @from_time::timestamptz AND p.start < @parts_before::timestamptz
    GROUP BY 1
)
SELECT c.start::timestamptz AS start, open::bigint AS open, high::bigint AS high, low::bigint AS low, close::bigint AS close, volume,
    coalesce(qty, volume / 2)::bigint AS bought
FROM candles c LEFT JOIN bought b ON b.bucket = c.start
WHERE c.symbol = @symbol AND interval = @interval AND c.start >= @from_time::timestamptz AND c.start < @before_time::timestamptz
ORDER BY c.start;
