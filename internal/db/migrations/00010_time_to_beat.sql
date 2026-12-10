-- Cache IGDB completion estimates in seconds (D33).

-- +goose Up
ALTER TABLE games ADD COLUMN ttb_hastily_s INTEGER;
ALTER TABLE games ADD COLUMN ttb_normally_s INTEGER;
ALTER TABLE games ADD COLUMN ttb_completely_s INTEGER;
ALTER TABLE games ADD COLUMN ttb_count INTEGER; -- NULL: not fetched yet; 0: no submissions
ALTER TABLE games ADD COLUMN ttb_checked_at INTEGER;

-- +goose Down
ALTER TABLE games DROP COLUMN ttb_checked_at;
ALTER TABLE games DROP COLUMN ttb_count;
ALTER TABLE games DROP COLUMN ttb_completely_s;
ALTER TABLE games DROP COLUMN ttb_normally_s;
ALTER TABLE games DROP COLUMN ttb_hastily_s;
