-- +goose Up
CREATE TABLE giveaways (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    source       TEXT    NOT NULL,
    external_id  TEXT    NOT NULL,
    title        TEXT    NOT NULL,
    shop_id      INTEGER,
    shop_name    TEXT    NOT NULL,
    shop_store   TEXT,
    redeem_store TEXT,
    requires     TEXT,
    url          TEXT    NOT NULL,
    details_url  TEXT    NOT NULL,
    is_mature    INTEGER NOT NULL CHECK (is_mature IN (0, 1)),
    published_at INTEGER NOT NULL,
    expires_at   INTEGER,
    note         TEXT,
    last_seen_at INTEGER NOT NULL,
    missing_since INTEGER,
    UNIQUE (source, external_id)
);

CREATE TABLE giveaway_games (
    giveaway_id  INTEGER NOT NULL REFERENCES giveaways (id) ON DELETE CASCADE,
    position     INTEGER NOT NULL,
    itad_game_id TEXT,
    store_ids    TEXT    NOT NULL DEFAULT '{}',
    title        TEXT    NOT NULL,
    game_type    TEXT,
    drm_free     INTEGER NOT NULL CHECK (drm_free IN (0, 1)),
    boxart_url   TEXT    NOT NULL,
    banner_url   TEXT    NOT NULL,
    game_id      INTEGER REFERENCES games (id) ON DELETE SET NULL,
    PRIMARY KEY (giveaway_id, position)
);
CREATE INDEX giveaway_games_game_id ON giveaway_games (game_id) WHERE game_id IS NOT NULL;

-- Cache the upstream identifiers, including negative lookups. Local mappings
-- are resolved again each refresh so store syncs and manual corrections apply.
CREATE TABLE itad_games (
    itad_id    TEXT    PRIMARY KEY NOT NULL,
    shop_ids   TEXT    NOT NULL,
    checked_at INTEGER NOT NULL
);

CREATE TABLE giveaway_sync (
    source     TEXT PRIMARY KEY NOT NULL,
    updated_at INTEGER,
    last_error TEXT
);

-- +goose Down
DROP TABLE giveaway_sync;
DROP TABLE itad_games;
DROP TABLE giveaway_games;
DROP TABLE giveaways;
