-- name: SaveOrder :exec
-- Bots replace their orders every second. Saving only those with a fill keeps
-- the table small.
INSERT INTO orders (id, user_id, symbol, side, type, price, qty, filled, status, reason, command_offset, reduce_only, take_profit, stop_loss, created_at, updated_at)
SELECT @id, @user_id, @symbol, @side, @type, @price, @qty, @filled::bigint, @status, @reason, @command_offset, @reduce_only, @take_profit, @stop_loss, @at, @at
WHERE @filled::bigint > 0 OR NOT EXISTS (SELECT FROM users WHERE users.id = @user_id AND is_bot)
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
