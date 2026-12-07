-- name: CreateGroup :one
INSERT INTO groups (name, created_by, created_at) VALUES (?, ?, ?)
RETURNING id;

-- name: GetGroup :one
SELECT * FROM groups WHERE id = ?;

-- name: RenameGroup :exec
UPDATE groups SET name = ? WHERE id = ?;

-- name: DeleteGroup :exec
DELETE FROM groups WHERE id = ?;

-- A user's groups in join order, with their role and the member count.
-- name: ListUserGroups :many
SELECT g.id, g.name, g.created_at, gm.role, gm.joined_at,
       (SELECT COUNT(*) FROM group_members m WHERE m.group_id = g.id) AS member_count
FROM group_members gm
JOIN groups g ON g.id = gm.group_id
WHERE gm.user_id = ?
ORDER BY gm.joined_at, g.id;

-- name: GetMembership :one
SELECT role, joined_at FROM group_members WHERE group_id = ? AND user_id = ?;

-- Owner first, then by seniority.
-- name: ListGroupMembers :many
SELECT gm.user_id, gm.role, gm.joined_at, u.display_name, u.avatar_hue
FROM group_members gm
JOIN users u ON u.id = gm.user_id
WHERE gm.group_id = ?
ORDER BY (gm.role = 'owner') DESC, gm.joined_at, gm.user_id;

-- name: CountGroupMembers :one
SELECT COUNT(*) FROM group_members WHERE group_id = ?;

-- name: AddGroupMember :exec
INSERT INTO group_members (group_id, user_id, role, joined_at) VALUES (?, ?, ?, ?);

-- name: RemoveGroupMember :execrows
DELETE FROM group_members WHERE group_id = ? AND user_id = ?;

-- name: SetMemberRole :execrows
UPDATE group_members SET role = ? WHERE group_id = ? AND user_id = ?;

-- name: ListOwnedGroupIDs :many
SELECT group_id FROM group_members WHERE user_id = ? AND role = 'owner' ORDER BY group_id;

-- The longest-standing member other than the given user; enabled users first.
-- name: PickSuccessor :one
SELECT gm.user_id
FROM group_members gm
JOIN users u ON u.id = gm.user_id
WHERE gm.group_id = sqlc.arg(group_id) AND gm.user_id != sqlc.arg(user_id)
ORDER BY (u.disabled_at IS NOT NULL), gm.joined_at, gm.user_id
LIMIT 1;

-- First joined group becomes the default (D4).
-- name: SetDefaultGroupIfNull :exec
UPDATE users SET default_group_id = sqlc.arg(group_id)
WHERE id = sqlc.arg(user_id) AND default_group_id IS NULL;

-- After the user's membership row is gone: when it was their default group,
-- fall back to their earliest-joined remaining group, or NULL.
-- name: ReassignDefaultAfterLeave :exec
UPDATE users SET default_group_id = (
    SELECT gm.group_id FROM group_members gm
    WHERE gm.user_id = users.id
    ORDER BY gm.joined_at, gm.group_id
    LIMIT 1
)
WHERE id = sqlc.arg(user_id) AND default_group_id = sqlc.arg(group_id);

-- Before a group row is deleted: everyone whose default it is moves to their
-- earliest-joined other group, or NULL.
-- name: ReassignDefaultForDeletedGroup :exec
UPDATE users SET default_group_id = (
    SELECT gm.group_id FROM group_members gm
    WHERE gm.user_id = users.id AND gm.group_id != sqlc.arg(group_id)
    ORDER BY gm.joined_at, gm.group_id
    LIMIT 1
)
WHERE default_group_id = sqlc.arg(group_id);

-- name: SetUserDefaultGroup :exec
UPDATE users SET default_group_id = ? WHERE id = ?;
