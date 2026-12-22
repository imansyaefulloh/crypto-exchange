-- name: LockNextEmailJob :one
-- SKIP LOCKED lets several workers share the queue without waiting for each
-- other or sending the same email twice.
SELECT j.id, j.user_id, j.kind, j.attempts, u.email
FROM email_jobs j JOIN users u ON u.id = j.user_id
WHERE j.sent_at IS NULL AND j.next_attempt_at <= now()
ORDER BY j.next_attempt_at
LIMIT 1
FOR UPDATE OF j SKIP LOCKED;

-- name: MarkEmailSent :exec
UPDATE email_jobs SET sent_at = now(), attempts = attempts + 1 WHERE id = @id;

-- name: RetryEmailLater :exec
UPDATE email_jobs
SET attempts = attempts + 1, next_attempt_at = now() + @delay::interval
WHERE id = @id;
