-- name: SaveFill :exec
INSERT INTO fills (order_id, user_id, symbol, trade_id, side, role, price, qty, fee, realized_pnl, created_at)
VALUES (@order_id, @user_id, @symbol, @trade_id, @side, @role, @price, @qty, @fee, @realized_pnl, @created_at);

-- name: ListFills :many
SELECT * FROM fills
WHERE user_id = @user_id AND (@symbol::text = '' OR symbol = @symbol) AND id < @before
ORDER BY id DESC LIMIT @page_size;
