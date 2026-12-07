-- IGDB matching: connector external ids per product, what IGDB resolved them
-- to, and when a product was last checked. See docs/architecture.md (Matching).

-- +goose Up
ALTER TABLE store_products ADD COLUMN external_ids TEXT;       -- JSON object from the connector, e.g. {"steam":"620"}
ALTER TABLE store_products ADD COLUMN igdb_id INTEGER;         -- IGDB game the external ids resolved to (NULL: none or not checked)
ALTER TABLE store_products ADD COLUMN igdb_checked_at INTEGER; -- NULL: never looked up

-- Backfill queue: unlocked products nobody has looked up yet.
CREATE INDEX store_products_igdb_pending ON store_products (id) WHERE igdb_checked_at IS NULL AND match_locked = 0;
-- Re-check of products IGDB did not know at the time.
CREATE INDEX store_products_igdb_stale ON store_products (igdb_checked_at) WHERE igdb_id IS NULL AND match_locked = 0;
-- Metadata refresh queue: IGDB-backed games ordered by age.
CREATE INDEX games_igdb_refresh ON games (metadata_updated_at) WHERE igdb_id IS NOT NULL;

-- +goose Down
DROP INDEX games_igdb_refresh;
DROP INDEX store_products_igdb_stale;
DROP INDEX store_products_igdb_pending;
ALTER TABLE store_products DROP COLUMN igdb_checked_at;
ALTER TABLE store_products DROP COLUMN igdb_id;
ALTER TABLE store_products DROP COLUMN external_ids;
