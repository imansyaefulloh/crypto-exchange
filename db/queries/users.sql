-- name: CreateUser :one
-- Returns no row when the email is already registered.
INSERT INTO users (email, password_hash)
VALUES (@email, @password_hash)
ON CONFLICT (email) DO NOTHING
RETURNING id;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = @email;

-- name: GetUser :one
SELECT * FROM users WHERE id = @id;

-- name: IsBot :one
SELECT EXISTS (SELECT FROM users WHERE id = @id AND is_bot);

-- name: CreateEmailJob :exec
INSERT INTO email_jobs (user_id, kind) VALUES (@user_id, @kind);

-- name: SetPassword :exec
UPDATE users SET password_hash = @password_hash WHERE id = @id;
