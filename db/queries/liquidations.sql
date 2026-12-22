-- name: SaveLiquidation :exec
-- Every event describes the whole liquidation, so the newest one wins.
INSERT INTO liquidations (id, user_id, symbol, size, entry_cost, margin, mark_price, closed_qty, closed_value, realized_pnl, insured, fee, returned, finished, command_offset, created_at)
VALUES (@id, @user_id, @symbol, @size, @entry_cost, @margin, @mark_price, @closed_qty, @closed_value, @realized_pnl, @insured, @fee, @returned, @finished, @command_offset, @created_at)
ON CONFLICT (id) DO UPDATE
SET closed_qty = excluded.closed_qty, closed_value = excluded.closed_value, realized_pnl = excluded.realized_pnl, insured = excluded.insured,
    fee = excluded.fee, returned = excluded.returned, finished = excluded.finished, command_offset = excluded.command_offset
WHERE liquidations.command_offset <= excluded.command_offset;

-- name: ListLiquidations :many
SELECT * FROM liquidations
WHERE user_id = @user_id AND (@symbol::text = '' OR symbol = @symbol) AND id < @before
ORDER BY id DESC LIMIT @page_size;
