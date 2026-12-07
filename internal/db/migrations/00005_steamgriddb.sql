-- SteamGridDB banner tracking: remember where hero_url came from and when a
-- game was last checked at SteamGridDB so the background job backfills every
-- existing game once and refreshes periodically.

-- +goose Up
ALTER TABLE games ADD COLUMN hero_source TEXT NOT NULL DEFAULT 'store' CHECK (hero_source IN ('steamgriddb', 'store', 'igdb'));
ALTER TABLE games ADD COLUMN sgdb_checked_at INTEGER; -- NULL: never looked up at SteamGridDB

CREATE INDEX games_sgdb_refresh ON games (sgdb_checked_at);

-- +goose Down
DROP INDEX games_sgdb_refresh;
ALTER TABLE games DROP COLUMN sgdb_checked_at;
ALTER TABLE games DROP COLUMN hero_source;
