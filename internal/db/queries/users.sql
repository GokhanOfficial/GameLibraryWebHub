-- name: CountUsers :one
SELECT COUNT(*) FROM users;

-- name: CreateUser :one
INSERT INTO users (username, display_name, password_hash, role, invited_by, password_changed_at, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = ?;

-- Case-insensitive: users.username is COLLATE NOCASE.
-- name: GetUserByUsername :one
SELECT * FROM users WHERE username = ?;

-- name: UpdateUserPassword :exec
UPDATE users SET password_hash = ?, password_changed_at = ? WHERE id = ?;

-- Rehash on login with new parameters; the password itself did not change.
-- name: UpdateUserPasswordHash :exec
UPDATE users SET password_hash = ? WHERE id = ?;

-- name: UpdateUserProfile :exec
UPDATE users SET display_name = ?, locale = ?, theme = ?, avatar_hue = ?, hide_obscure = ? WHERE id = ?;
