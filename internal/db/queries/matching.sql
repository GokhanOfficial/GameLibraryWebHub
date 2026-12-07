-- Title matching of store products onto canonical games.

-- name: MatchListUnmatched :many
SELECT * FROM store_products
WHERE game_id IS NULL AND match_locked = 0
ORDER BY id
LIMIT ?;

-- Oldest game wins so the result is stable; IGDB-backed games come first.
-- name: MatchFindGameByTitle :one
SELECT id FROM games WHERE normalized_title = ?
ORDER BY igdb_id IS NULL, id
LIMIT 1;

-- name: MatchInsertGame :one
INSERT INTO games (title, sort_title, normalized_title, cover_url, hero_url, created_at)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING id;

-- Fill artwork a game does not have yet; never replaces existing values.
-- name: MatchFillGameArtwork :exec
UPDATE games
SET cover_url = COALESCE(cover_url, sqlc.narg(cover_url)),
    hero_url  = COALESCE(hero_url, sqlc.narg(hero_url))
WHERE id = sqlc.arg(id);

-- Locked products are never touched by automation.
-- name: MatchSetProduct :execrows
UPDATE store_products
SET game_id = ?, match_source = ?, matched_at = ?
WHERE id = ? AND match_locked = 0;
