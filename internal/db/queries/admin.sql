-- name: ListUsers :many
SELECT u.id, u.username, u.display_name, u.role, u.avatar_hue, u.invited_by, u.created_at, u.disabled_at,
       (SELECT COUNT(*) FROM group_members gm WHERE gm.user_id = u.id) AS group_count
FROM users u
ORDER BY u.id;

-- name: CountEnabledAdmins :one
SELECT COUNT(*) FROM users WHERE role = 'admin' AND disabled_at IS NULL;

-- name: UpdateUserRole :exec
UPDATE users SET role = ? WHERE id = ?;

-- name: SetUserDisabledAt :exec
UPDATE users SET disabled_at = ? WHERE id = ?;

-- name: DeleteUser :execrows
DELETE FROM users WHERE id = ?;

-- name: GetAdminUser :one
SELECT u.id, u.username, u.display_name, u.role, u.avatar_hue, u.invited_by, u.created_at, u.disabled_at,
       (SELECT COUNT(*) FROM group_members gm WHERE gm.user_id = u.id) AS group_count
FROM users u
WHERE u.id = ?;
