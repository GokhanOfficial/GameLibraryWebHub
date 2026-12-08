-- Obscure / shovelware game filtering: store IGDB recognition counts on games
-- (populated during the regular IGDB metadata pass with zero extra requests)
-- and a per-user opt-in preference to hide obscure games by default (D30).

-- +goose Up
ALTER TABLE games ADD COLUMN igdb_rating_count INTEGER;      -- NULL: not fetched yet; -1: IGDB missing; >= 0: total_rating_count
ALTER TABLE games ADD COLUMN igdb_critic_count INTEGER;      -- NULL: not fetched yet; >= 0: aggregated_rating_count
ALTER TABLE games ADD COLUMN igdb_hypes INTEGER;             -- NULL: not fetched yet; >= 0: hypes
ALTER TABLE games ADD COLUMN igdb_age_ratings_count INTEGER; -- NULL: not fetched yet; >= 0: len(age_ratings)

ALTER TABLE users ADD COLUMN hide_obscure INTEGER NOT NULL DEFAULT 0 CHECK (hide_obscure IN (0, 1));

-- +goose Down
ALTER TABLE users DROP COLUMN hide_obscure;
ALTER TABLE games DROP COLUMN igdb_age_ratings_count;
ALTER TABLE games DROP COLUMN igdb_hypes;
ALTER TABLE games DROP COLUMN igdb_critic_count;
ALTER TABLE games DROP COLUMN igdb_rating_count;
