-- name: LockUser :one
-- Makes other requests for the same user wait until this transaction ends.
SELECT id FROM users WHERE id = @id FOR UPDATE;

-- name: GetDepositByKey :one
SELECT * FROM deposits WHERE user_id = @user_id AND idempotency_key = @idempotency_key;

-- name: DepositedSince :one
SELECT coalesce(sum(amount), 0)::bigint FROM deposits
WHERE user_id = @user_id AND created_at >= @since AND status <> 'rejected';

-- name: CreateDeposit :one
INSERT INTO deposits (user_id, idempotency_key, amount)
VALUES (@user_id, @idempotency_key, @amount)
RETURNING *;

-- name: FinishDeposit :exec
UPDATE deposits SET status = @status, completed_at = @at WHERE id = @id;

-- name: ListDeposits :many
SELECT * FROM deposits WHERE user_id = @user_id AND id < @before ORDER BY id DESC LIMIT @page_size;
