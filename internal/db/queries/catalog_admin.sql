-- Admin catalog: search canonical games with their products, merge and split.

-- q matches game titles, product titles and a numeric game id; an empty q
-- lists everything. instr() is used instead of LIKE so user input never
-- needs escaping.
-- name: AdminSearchGames :many
SELECT g.* FROM games g
WHERE sqlc.arg(q) = ''
   OR instr(lower(g.title), lower(sqlc.arg(q))) > 0
   OR CAST(g.id AS TEXT) = sqlc.arg(q)
   OR EXISTS (SELECT 1 FROM store_products p WHERE p.game_id = g.id AND instr(lower(p.title), lower(sqlc.arg(q))) > 0)
ORDER BY g.sort_title COLLATE NOCASE, g.id
LIMIT sqlc.arg(max_rows);

-- name: AdminGamesByID :many
SELECT * FROM games WHERE id IN (sqlc.slice('ids'));

-- name: AdminProductsOfGames :many
SELECT id, game_id, store, store_product_id, title, match_source, match_locked
FROM store_products
WHERE game_id IN (sqlc.slice('game_ids'))
ORDER BY game_id, id;

-- name: AdminMoveProducts :execrows
UPDATE store_products
SET game_id = ?, match_source = 'manual', match_locked = 1, matched_at = ?
WHERE game_id = ?;

-- name: AdminLockProduct :exec
UPDATE store_products
SET game_id = ?, match_source = 'manual', match_locked = 1, matched_at = ?
WHERE id = ?;

-- name: AdminInsertGame :one
INSERT INTO games (title, sort_title, normalized_title, cover_url, hero_url, created_at)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING id;
