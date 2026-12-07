-- name: CreateInvite :one
INSERT INTO invites (token_hash, kind, group_id, created_by, max_uses, expires_at, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: GetInviteByTokenHash :one
SELECT i.id, i.kind, i.group_id, i.created_by, i.max_uses, i.use_count, i.expires_at, i.revoked_at,
       g.name AS group_name
FROM invites i
LEFT JOIN groups g ON g.id = i.group_id
WHERE i.token_hash = ?;

-- Atomic single-use accounting: zero rows affected means the invite is used
-- up, revoked or expired (or raced by another consumer).
-- name: ConsumeInvite :execrows
UPDATE invites SET use_count = use_count + 1
WHERE id = ? AND use_count < max_uses AND revoked_at IS NULL AND expires_at > ?;

-- name: ListGroupInvites :many
SELECT i.id, i.max_uses, i.use_count, i.expires_at, i.revoked_at, i.created_at,
       u.display_name AS creator_name
FROM invites i
LEFT JOIN users u ON u.id = i.created_by
WHERE i.group_id = ?
ORDER BY i.created_at DESC, i.id DESC;

-- name: ListInstanceInvites :many
SELECT i.id, i.max_uses, i.use_count, i.expires_at, i.revoked_at, i.created_at,
       u.display_name AS creator_name
FROM invites i
LEFT JOIN users u ON u.id = i.created_by
WHERE i.kind = 'instance'
ORDER BY i.created_at DESC, i.id DESC;

-- name: RevokeGroupInvite :execrows
UPDATE invites SET revoked_at = COALESCE(revoked_at, ?) WHERE id = ? AND group_id = ?;

-- name: RevokeInstanceInvite :execrows
UPDATE invites SET revoked_at = COALESCE(revoked_at, ?) WHERE id = ? AND kind = 'instance';
