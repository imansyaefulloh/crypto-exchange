-- name: SaveTrigger :exec
INSERT INTO triggers (id, user_id, symbol, kind, price, status, reason, command_offset, created_at, updated_at)
VALUES (@id, @user_id, @symbol, @kind, @price, @status, @reason, @command_offset, @at, @at)
ON CONFLICT (id) DO UPDATE
SET status = excluded.status, reason = excluded.reason, command_offset = excluded.command_offset, updated_at = excluded.updated_at
WHERE triggers.command_offset <= excluded.command_offset;

-- name: ListTriggers :many
SELECT * FROM triggers
WHERE user_id = @user_id AND (@symbol::text = '' OR symbol = @symbol) AND id < @before
ORDER BY id DESC LIMIT @page_size;
