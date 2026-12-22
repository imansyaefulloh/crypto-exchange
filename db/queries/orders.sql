-- name: SaveOrder :exec
INSERT INTO orders (id, user_id, symbol, side, type, price, qty, filled, status, reason, command_offset, reduce_only, created_at, updated_at)
VALUES (@id, @user_id, @symbol, @side, @type, @price, @qty, @filled, @status, @reason, @command_offset, @reduce_only, @at, @at)
ON CONFLICT (id) DO UPDATE
SET qty = excluded.qty, filled = excluded.filled, status = excluded.status, reason = excluded.reason,
    command_offset = excluded.command_offset, updated_at = excluded.updated_at
WHERE orders.command_offset <= excluded.command_offset;

-- name: ListOpenOrders :many
SELECT * FROM orders
WHERE user_id = @user_id AND status IN ('open', 'partially_filled')
  AND (@symbol::text = '' OR symbol = @symbol) AND id < @before
ORDER BY id DESC LIMIT @page_size;

-- name: ListOrders :many
SELECT * FROM orders
WHERE user_id = @user_id AND (@symbol::text = '' OR symbol = @symbol) AND id < @before
ORDER BY id DESC LIMIT @page_size;
