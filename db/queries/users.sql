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

-- name: CreateEmailJob :exec
INSERT INTO email_jobs (user_id, kind) VALUES (@user_id, @kind);
