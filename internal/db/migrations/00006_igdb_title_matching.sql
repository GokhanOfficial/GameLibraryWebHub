-- IGDB title matching: remember the normalized IGDB name of a game so store
-- titles can be reconciled against it, and queue every product IGDB has not
-- matched for another lookup with the title/slug fallback. See
-- docs/architecture.md (Matching).

-- +goose Up
ALTER TABLE games ADD COLUMN igdb_normalized_title TEXT; -- NULL: not fetched yet; '': IGDB has no comparable name

CREATE INDEX idx_games_igdb_normalized_title ON games (igdb_normalized_title) WHERE igdb_normalized_title IS NOT NULL;

UPDATE store_products SET igdb_checked_at = NULL WHERE igdb_id IS NULL AND match_locked = 0;

-- +goose Down
DROP INDEX idx_games_igdb_normalized_title;
ALTER TABLE games DROP COLUMN igdb_normalized_title;
