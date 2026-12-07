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

-- IGDB matching. Every write on a product carries match_locked = 0: locked
-- products are never touched by automation.

-- Products nobody has looked up at IGDB yet (the backfill queue).
-- name: MatchListIGDBPending :many
SELECT * FROM store_products
WHERE igdb_checked_at IS NULL AND match_locked = 0
ORDER BY id
LIMIT ?;

-- Products IGDB did not know when they were last checked.
-- name: MatchListIGDBStale :many
SELECT * FROM store_products
WHERE igdb_id IS NULL AND igdb_checked_at IS NOT NULL AND igdb_checked_at < ? AND match_locked = 0
ORDER BY igdb_checked_at, id
LIMIT ?;

-- name: MatchCountIGDBPending :one
SELECT COUNT(*) FROM store_products WHERE igdb_checked_at IS NULL AND match_locked = 0;

-- name: MatchGetProduct :one
SELECT * FROM store_products WHERE id = ?;

-- name: MatchMarkProductChecked :execrows
UPDATE store_products
SET igdb_id = sqlc.narg(igdb_id), igdb_checked_at = sqlc.arg(checked_at)
WHERE id = sqlc.arg(id) AND match_locked = 0;

-- name: MatchGetGame :one
SELECT * FROM games WHERE id = ?;

-- name: MatchGameByIGDB :one
SELECT * FROM games WHERE igdb_id = ?;

-- name: MatchSetGameIGDB :execrows
UPDATE games SET igdb_id = ? WHERE id = ? AND igdb_id IS NULL;

-- Other products of a game that IGDB resolved to a different game.
-- name: MatchSiblingConflicts :one
SELECT COUNT(*) FROM store_products
WHERE game_id = ? AND id != ? AND igdb_id IS NOT NULL AND igdb_id != ?;

-- name: MatchInsertIGDBGame :one
INSERT INTO games (title, sort_title, normalized_title, igdb_id, cover_url, hero_url, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: MatchGameProductCount :one
SELECT COUNT(*) FROM store_products WHERE game_id = ?;

-- Hidden-game rows follow their game when it is absorbed into another.
-- name: MatchCopyHidden :exec
INSERT OR IGNORE INTO hidden_games (user_id, game_id, created_at)
SELECT h.user_id, sqlc.arg(target_id), h.created_at FROM hidden_games h WHERE h.game_id = sqlc.arg(source_id);

-- name: MatchDeleteGame :exec
DELETE FROM games WHERE id = ?;

-- IGDB-backed games whose metadata is missing or stale.
-- name: MatchListGamesNeedingMetadata :many
SELECT id, igdb_id FROM games
WHERE igdb_id IS NOT NULL AND (metadata_updated_at IS NULL OR metadata_updated_at < ?)
ORDER BY metadata_updated_at, id
LIMIT ?;

-- IGDB values replace store values; a value IGDB lacks keeps what is there.
-- name: MatchApplyIGDBMetadata :exec
UPDATE games
SET summary             = COALESCE(sqlc.narg(summary), summary),
    genres              = sqlc.arg(genres),
    release_date        = COALESCE(sqlc.narg(release_date), release_date),
    cover_url           = COALESCE(sqlc.narg(cover_url), cover_url),
    hero_url            = COALESCE(sqlc.narg(hero_url), hero_url),
    metadata_source     = 'igdb',
    metadata_updated_at = sqlc.arg(at)
WHERE id = sqlc.arg(id) AND igdb_id IS NOT NULL;

-- A game IGDB no longer knows is retried later, not in a loop.
-- name: MatchTouchGameMetadata :exec
UPDATE games SET metadata_updated_at = ? WHERE id = ?;
