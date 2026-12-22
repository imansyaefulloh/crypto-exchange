-- name: SaveTrade :exec
INSERT INTO trades (symbol, trade_id, price, qty, taker_side, created_at)
VALUES (@symbol, @trade_id, @price, @qty, @taker_side, @created_at);

-- name: ListTrades :many
SELECT * FROM trades WHERE symbol = @symbol ORDER BY created_at DESC, trade_id DESC LIMIT @page_size;

-- name: LastTradeTime :one
SELECT created_at FROM trades WHERE symbol = @symbol ORDER BY created_at DESC LIMIT 1;

-- name: ListCandles :many
-- The casts are for sqlc, which doesn't know TimescaleDB's functions.
SELECT start::timestamptz AS start, open::bigint AS open, high::bigint AS high, low::bigint AS low, close::bigint AS close, volume FROM candles
WHERE symbol = @symbol AND interval = @interval AND start >= @from_time AND start < @before_time
ORDER BY candles.start;
