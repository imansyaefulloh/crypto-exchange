-- name: CreateEmailToken :exec
INSERT INTO email_tokens (token_hash, user_id, kind, expires_at)
VALUES (@token_hash, @user_id, @kind, @expires_at);

-- name: DeleteUnusedEmailTokens :exec
DELETE FROM email_tokens WHERE user_id = @user_id AND kind = @kind AND used_at IS NULL;

-- name: UseEmailToken :one
-- Marks the token as used and checks it in one step, so two requests can't
-- both use it. Returns no row when it is unknown, used, or expired.
UPDATE email_tokens SET used_at = now()
WHERE token_hash = @token_hash AND kind = @kind AND used_at IS NULL AND expires_at > now()
RETURNING user_id;

-- name: VerifyUser :exec
UPDATE users SET verified_at = coalesce(verified_at, now()) WHERE id = @id;
