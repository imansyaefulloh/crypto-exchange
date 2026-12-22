-- name: SaveFundingRate :exec
INSERT INTO funding_rates (symbol, settled_at, rate, mark_price) VALUES (@symbol, @settled_at, @rate, @mark_price);

-- name: SaveFundingPayment :exec
INSERT INTO funding_payments (user_id, symbol, amount, size, rate, mark_price, created_at)
VALUES (@user_id, @symbol, @amount, @size, @rate, @mark_price, @created_at);

-- name: ListFundingRates :many
SELECT * FROM funding_rates WHERE symbol = @symbol ORDER BY settled_at DESC LIMIT @page_size;

-- name: ListFundingPayments :many
SELECT * FROM funding_payments
WHERE user_id = @user_id AND (@symbol::text = '' OR symbol = @symbol) AND id < @before
ORDER BY id DESC LIMIT @page_size;
