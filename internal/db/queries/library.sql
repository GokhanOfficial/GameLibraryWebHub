-- Library reads. Visibility rules live here and nowhere else: only
-- ownerships that are not missing count, products must be matched to a game,
-- and group scopes exclude disabled members. Group rows carry a `hidden`
-- flag instead of dropping hidden rows so the caller can still tell a viewer
-- that they own a game they hid.

-- name: LibPersonalRows :many
SELECT p.game_id, a.user_id, p.store, o.account_id, o.first_seen_at,
       o.playtime_minutes, o.last_played_at, CAST(0 AS INTEGER) AS hidden
FROM store_accounts a
JOIN ownerships o ON o.account_id = a.id AND o.missing_since IS NULL
JOIN store_products p ON p.id = o.product_id AND p.game_id IS NOT NULL
WHERE a.user_id = ?;

-- name: LibGroupRows :many
SELECT p.game_id, a.user_id, p.store, o.account_id, o.first_seen_at,
       o.playtime_minutes, o.last_played_at,
       CAST(h.user_id IS NOT NULL AS INTEGER) AS hidden
FROM group_members gm
JOIN users u ON u.id = gm.user_id AND u.disabled_at IS NULL
JOIN store_accounts a ON a.user_id = gm.user_id
JOIN ownerships o ON o.account_id = a.id AND o.missing_since IS NULL
JOIN store_products p ON p.id = o.product_id AND p.game_id IS NOT NULL
LEFT JOIN hidden_games h ON h.user_id = gm.user_id AND h.game_id = p.game_id
WHERE gm.group_id = ?;

-- name: LibPersonalGames :many
SELECT g.* FROM games g
WHERE g.id IN (
    SELECT p.game_id
    FROM store_accounts a
    JOIN ownerships o ON o.account_id = a.id AND o.missing_since IS NULL
    JOIN store_products p ON p.id = o.product_id AND p.game_id IS NOT NULL
    WHERE a.user_id = ?
);

-- name: LibGroupGames :many
SELECT g.* FROM games g
WHERE g.id IN (
    SELECT p.game_id
    FROM group_members gm
    JOIN users u ON u.id = gm.user_id AND u.disabled_at IS NULL
    JOIN store_accounts a ON a.user_id = gm.user_id
    JOIN ownerships o ON o.account_id = a.id AND o.missing_since IS NULL
    JOIN store_products p ON p.id = o.product_id AND p.game_id IS NOT NULL
    WHERE gm.group_id = ?
);

-- name: LibGamesByIDs :many
SELECT * FROM games WHERE id IN (sqlc.slice('ids'));

-- name: LibGroupName :one
SELECT g.id, g.name
FROM groups g
JOIN group_members gm ON gm.group_id = g.id
WHERE g.id = ? AND gm.user_id = ?;

-- name: LibGroupMembers :many
SELECT u.id, u.display_name, u.avatar_hue
FROM group_members gm
JOIN users u ON u.id = gm.user_id AND u.disabled_at IS NULL
WHERE gm.group_id = ?
ORDER BY gm.joined_at, u.id;

-- name: LibUserBrief :one
SELECT id, display_name, avatar_hue FROM users WHERE id = ?;

-- name: LibMyGroups :many
SELECT g.id, g.name
FROM group_members gm
JOIN groups g ON g.id = gm.group_id
WHERE gm.user_id = ?
ORDER BY gm.joined_at, g.id;

-- name: LibMembersOfMyGroups :many
SELECT gm.group_id, u.id AS user_id, u.display_name, u.avatar_hue
FROM group_members me
JOIN group_members gm ON gm.group_id = me.group_id
JOIN users u ON u.id = gm.user_id AND u.disabled_at IS NULL
WHERE me.user_id = ?
ORDER BY gm.group_id, gm.joined_at, u.id;

-- Distinct visible games per group member, for the library switcher.
-- name: LibMemberGameCounts :many
SELECT gm.group_id, a.user_id, COUNT(DISTINCT p.game_id) AS games
FROM group_members me
JOIN group_members gm ON gm.group_id = me.group_id
JOIN users u ON u.id = gm.user_id AND u.disabled_at IS NULL
JOIN store_accounts a ON a.user_id = gm.user_id
JOIN ownerships o ON o.account_id = a.id AND o.missing_since IS NULL
JOIN store_products p ON p.id = o.product_id AND p.game_id IS NOT NULL
LEFT JOIN hidden_games h ON h.user_id = gm.user_id AND h.game_id = p.game_id
WHERE me.user_id = ? AND h.user_id IS NULL
GROUP BY gm.group_id, a.user_id;

-- Distinct visible games in each of the caller's groups.
-- name: LibGroupGameCounts :many
SELECT gm.group_id, COUNT(DISTINCT p.game_id) AS games
FROM group_members me
JOIN group_members gm ON gm.group_id = me.group_id
JOIN users u ON u.id = gm.user_id AND u.disabled_at IS NULL
JOIN store_accounts a ON a.user_id = gm.user_id
JOIN ownerships o ON o.account_id = a.id AND o.missing_since IS NULL
JOIN store_products p ON p.id = o.product_id AND p.game_id IS NOT NULL
LEFT JOIN hidden_games h ON h.user_id = gm.user_id AND h.game_id = p.game_id
WHERE me.user_id = ? AND h.user_id IS NULL
GROUP BY gm.group_id;

-- name: LibPersonalGameCount :one
SELECT COUNT(DISTINCT p.game_id)
FROM store_accounts a
JOIN ownerships o ON o.account_id = a.id AND o.missing_since IS NULL
JOIN store_products p ON p.id = o.product_id AND p.game_id IS NOT NULL
WHERE a.user_id = ?;

-- Per-entry rows of one game for the detail view.
-- name: LibPersonalEntries :many
SELECT a.user_id, a.display_name AS account_name, p.store, p.launch_ref, p.store_url,
       o.playtime_minutes, o.last_played_at, CAST(0 AS INTEGER) AS hidden
FROM store_accounts a
JOIN ownerships o ON o.account_id = a.id AND o.missing_since IS NULL
JOIN store_products p ON p.id = o.product_id
WHERE a.user_id = ? AND p.game_id = ?
ORDER BY a.id, p.id;

-- name: LibGroupEntries :many
SELECT a.user_id, a.display_name AS account_name, p.store, p.launch_ref, p.store_url,
       o.playtime_minutes, o.last_played_at,
       CAST(h.user_id IS NOT NULL AS INTEGER) AS hidden
FROM group_members gm
JOIN users u ON u.id = gm.user_id AND u.disabled_at IS NULL
JOIN store_accounts a ON a.user_id = gm.user_id
JOIN ownerships o ON o.account_id = a.id AND o.missing_since IS NULL
JOIN store_products p ON p.id = o.product_id
LEFT JOIN hidden_games h ON h.user_id = gm.user_id AND h.game_id = p.game_id
WHERE gm.group_id = ? AND p.game_id = ?
ORDER BY a.id, p.id;

-- name: LibGetGame :one
SELECT * FROM games WHERE id = ?;

-- name: LibIsHidden :one
SELECT COUNT(*) FROM hidden_games WHERE user_id = ? AND game_id = ?;

-- Hiding requires owning the game (a non-missing ownership).
-- name: LibOwnsGame :one
SELECT COUNT(*)
FROM store_accounts a
JOIN ownerships o ON o.account_id = a.id AND o.missing_since IS NULL
JOIN store_products p ON p.id = o.product_id
WHERE a.user_id = ? AND p.game_id = ?;

-- name: LibHideGame :exec
INSERT OR IGNORE INTO hidden_games (user_id, game_id, created_at) VALUES (?, ?, ?);

-- name: LibUnhideGame :exec
DELETE FROM hidden_games WHERE user_id = ? AND game_id = ?;
