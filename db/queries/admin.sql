-- name: GrantAdmin :execrows
UPDATE users SET is_admin = true WHERE email = @email AND verified_at IS NOT NULL AND NOT is_bot;

-- name: SaveAdminAction :exec
INSERT INTO admin_actions (admin_id, action) VALUES (@admin_id, @action);

-- name: ListAdminActions :many
SELECT * FROM admin_actions ORDER BY id DESC LIMIT 20;
