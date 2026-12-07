-- Sync runs: due accounts, status transitions and the catalog/ownership upserts.

-- name: SyncListDue :many
SELECT id FROM store_accounts
WHERE next_sync_at <= ? AND status != 'needs_reauth'
ORDER BY next_sync_at
LIMIT ?;

-- Records a failed or non-applied run. Data rows are untouched.
-- name: SyncSetStatus :exec
UPDATE store_accounts
SET status = ?, status_code = ?, last_error = ?, last_sync_at = ?, next_sync_at = ?
WHERE id = ?;

-- Rate limiting changes nothing but the retry time.
-- name: SyncSetNext :exec
UPDATE store_accounts SET next_sync_at = ? WHERE id = ?;

-- name: SyncSetSuccess :exec
UPDATE store_accounts
SET status = 'ok', status_code = NULL, last_error = NULL, item_count = sqlc.arg(item_count),
    last_sync_at = sqlc.arg(at), last_success_at = sqlc.arg(at), next_sync_at = sqlc.arg(next_sync_at)
WHERE id = sqlc.arg(id);

-- Artwork and link fields keep their stored value when the new one is NULL.
-- name: SyncUpsertProduct :one
INSERT INTO store_products (store, store_product_id, title, cover_url, hero_url, launch_ref, store_url, raw, external_ids, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (store, store_product_id) DO UPDATE SET
    title      = excluded.title,
    cover_url  = COALESCE(excluded.cover_url, store_products.cover_url),
    hero_url   = COALESCE(excluded.hero_url, store_products.hero_url),
    launch_ref = COALESCE(excluded.launch_ref, store_products.launch_ref),
    store_url  = COALESCE(excluded.store_url, store_products.store_url),
    raw        = COALESCE(excluded.raw, store_products.raw),
    external_ids = COALESCE(excluded.external_ids, store_products.external_ids),
    -- New or changed external ids queue the product for another IGDB lookup.
    -- SET expressions see the row as it was before this update.
    igdb_checked_at = CASE
        WHEN excluded.external_ids IS NOT NULL AND excluded.external_ids IS NOT store_products.external_ids THEN NULL
        ELSE store_products.igdb_checked_at END,
    updated_at = excluded.updated_at
RETURNING id;

-- A returning item clears missing_since. Playtime keeps its last known value
-- when the store stops reporting it.
-- name: SyncUpsertOwnership :exec
INSERT INTO ownerships (account_id, product_id, playtime_minutes, last_played_at, first_seen_at, last_seen_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (account_id, product_id) DO UPDATE SET
    playtime_minutes = COALESCE(excluded.playtime_minutes, ownerships.playtime_minutes),
    last_played_at   = COALESCE(excluded.last_played_at, ownerships.last_played_at),
    last_seen_at     = excluded.last_seen_at,
    missing_since    = NULL;

-- name: SyncListOwnedProductIDs :many
SELECT product_id FROM ownerships WHERE account_id = ? AND missing_since IS NULL;

-- name: SyncMarkMissing :exec
UPDATE ownerships SET missing_since = COALESCE(missing_since, ?)
WHERE account_id = ? AND product_id = ?;

-- name: SyncPurgeMissing :execrows
DELETE FROM ownerships
WHERE account_id = ? AND missing_since IS NOT NULL AND missing_since < ?;

-- Products nobody owns any more, then games without products.
-- name: SyncDeleteOrphanProducts :execrows
DELETE FROM store_products
WHERE NOT EXISTS (SELECT 1 FROM ownerships o WHERE o.product_id = store_products.id);

-- name: SyncDeleteOrphanGames :execrows
DELETE FROM games
WHERE NOT EXISTS (SELECT 1 FROM store_products p WHERE p.game_id = games.id);
