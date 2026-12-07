-- Core schema: users, sessions, invites, groups, store accounts, catalog and
-- ownership. Timestamps are UTC Unix seconds. See docs/architecture.md.

-- +goose Up
CREATE TABLE users (
    id                  INTEGER PRIMARY KEY,
    username            TEXT    NOT NULL COLLATE NOCASE UNIQUE,
    display_name        TEXT    NOT NULL,
    password_hash       TEXT    NOT NULL,
    role                TEXT    NOT NULL DEFAULT 'user' CHECK (role IN ('admin', 'user')),
    locale              TEXT,                                   -- NULL: follow the browser
    theme               TEXT    NOT NULL DEFAULT 'system' CHECK (theme IN ('light', 'dark', 'system')),
    avatar_hue          INTEGER NOT NULL DEFAULT 0 CHECK (avatar_hue BETWEEN 0 AND 359),
    default_group_id    INTEGER REFERENCES groups (id) ON DELETE SET NULL,
    invited_by          INTEGER REFERENCES users (id) ON DELETE SET NULL,
    password_changed_at INTEGER NOT NULL,
    created_at          INTEGER NOT NULL,
    disabled_at         INTEGER
);

CREATE TABLE sessions (
    id           INTEGER PRIMARY KEY,
    token_hash   BLOB    NOT NULL UNIQUE,                       -- SHA-256 of the cookie value
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at   INTEGER NOT NULL,
    expires_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    user_agent   TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX sessions_user_id ON sessions (user_id);
CREATE INDEX sessions_expires_at ON sessions (expires_at);

CREATE TABLE groups (
    id         INTEGER PRIMARY KEY,
    name       TEXT    NOT NULL,
    created_by INTEGER REFERENCES users (id) ON DELETE SET NULL,
    created_at INTEGER NOT NULL
);

CREATE TABLE group_members (
    group_id  INTEGER NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    user_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role      TEXT    NOT NULL DEFAULT 'member' CHECK (role IN ('owner', 'member')),
    joined_at INTEGER NOT NULL,
    PRIMARY KEY (group_id, user_id)
) WITHOUT ROWID;
CREATE INDEX group_members_user_id ON group_members (user_id);
-- Exactly one owner per group is enforced here (at most one) and in the
-- service layer (at least one: ownership is transferred, never dropped).
CREATE UNIQUE INDEX group_members_one_owner ON group_members (group_id) WHERE role = 'owner';

CREATE TABLE invites (
    id         INTEGER PRIMARY KEY,
    token_hash BLOB    NOT NULL UNIQUE,                         -- SHA-256 of the link token
    kind       TEXT    NOT NULL CHECK (kind IN ('instance', 'group')),
    group_id   INTEGER REFERENCES groups (id) ON DELETE CASCADE,
    created_by INTEGER REFERENCES users (id) ON DELETE SET NULL,
    max_uses   INTEGER NOT NULL DEFAULT 1 CHECK (max_uses >= 1),
    use_count  INTEGER NOT NULL DEFAULT 0 CHECK (use_count >= 0),
    expires_at INTEGER NOT NULL,
    revoked_at INTEGER,
    created_at INTEGER NOT NULL,
    CHECK ((kind = 'group') = (group_id IS NOT NULL))
);
CREATE INDEX invites_group_id ON invites (group_id);

CREATE TABLE store_accounts (
    id                INTEGER PRIMARY KEY,
    user_id           INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    store             TEXT    NOT NULL CHECK (store IN ('steam', 'epic', 'gog', 'amazon')),
    external_id       TEXT    NOT NULL,
    display_name      TEXT    NOT NULL,
    status            TEXT    NOT NULL DEFAULT 'ok' CHECK (status IN ('ok', 'warning', 'needs_reauth', 'error')),
    status_code       TEXT,                                     -- machine-readable reason, e.g. private_profile
    last_error        TEXT,                                     -- sanitized, user-safe text
    last_sync_at      INTEGER,
    last_success_at   INTEGER,
    next_sync_at      INTEGER NOT NULL,
    manual_sync_after INTEGER,                                  -- manual-sync cooldown end
    item_count        INTEGER NOT NULL DEFAULT 0,
    created_at        INTEGER NOT NULL,
    UNIQUE (store, external_id)
);
CREATE INDEX store_accounts_user_id ON store_accounts (user_id);
CREATE INDEX store_accounts_next_sync_at ON store_accounts (next_sync_at);

CREATE TABLE store_credentials (
    account_id INTEGER PRIMARY KEY REFERENCES store_accounts (id) ON DELETE CASCADE,
    ciphertext BLOB    NOT NULL,                                -- AES-256-GCM sealed connector blob
    key_version INTEGER NOT NULL DEFAULT 1,
    expires_at INTEGER,                                         -- refresh-token expiry when known
    updated_at INTEGER NOT NULL
);

CREATE TABLE pending_auth (
    id         INTEGER PRIMARY KEY,
    token_hash BLOB    NOT NULL UNIQUE,                         -- SHA-256 of the flow's state token
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    store      TEXT    NOT NULL CHECK (store IN ('steam', 'epic', 'gog', 'amazon')),
    ciphertext BLOB,                                            -- sealed connector state (PKCE verifier, serial, ...)
    expires_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE INDEX pending_auth_expires_at ON pending_auth (expires_at);

CREATE TABLE games (
    id                  INTEGER PRIMARY KEY,
    title               TEXT    NOT NULL,
    sort_title          TEXT    NOT NULL,
    normalized_title    TEXT    NOT NULL,
    igdb_id             INTEGER UNIQUE,
    summary             TEXT,
    genres              TEXT    NOT NULL DEFAULT '[]',          -- JSON array of strings
    release_date        TEXT,                                   -- YYYY-MM-DD or YYYY
    cover_url           TEXT,
    hero_url            TEXT,
    logo_url            TEXT,
    metadata_source     TEXT    NOT NULL DEFAULT 'store' CHECK (metadata_source IN ('igdb', 'store')),
    metadata_updated_at INTEGER,
    created_at          INTEGER NOT NULL
);
CREATE INDEX games_normalized_title ON games (normalized_title);
CREATE INDEX games_sort_title ON games (sort_title);

CREATE TABLE store_products (
    id               INTEGER PRIMARY KEY,
    store            TEXT    NOT NULL CHECK (store IN ('steam', 'epic', 'gog', 'amazon')),
    store_product_id TEXT    NOT NULL,
    title            TEXT    NOT NULL,
    game_id          INTEGER REFERENCES games (id) ON DELETE SET NULL,
    match_source     TEXT    CHECK (match_source IN ('igdb', 'title', 'new', 'manual')),
    match_locked     INTEGER NOT NULL DEFAULT 0 CHECK (match_locked IN (0, 1)),
    matched_at       INTEGER,
    cover_url        TEXT,
    hero_url         TEXT,
    launch_ref       TEXT,                                      -- store launch URI
    store_url        TEXT,
    raw              TEXT,                                      -- JSON from the connector
    created_at       INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL,
    UNIQUE (store, store_product_id)
);
CREATE INDEX store_products_game_id ON store_products (game_id);
CREATE INDEX store_products_unmatched ON store_products (id) WHERE game_id IS NULL;

CREATE TABLE ownerships (
    account_id       INTEGER NOT NULL REFERENCES store_accounts (id) ON DELETE CASCADE,
    product_id       INTEGER NOT NULL REFERENCES store_products (id) ON DELETE CASCADE,
    playtime_minutes INTEGER,                                   -- NULL: store does not report it
    last_played_at   INTEGER,
    first_seen_at    INTEGER NOT NULL,
    last_seen_at     INTEGER NOT NULL,
    missing_since    INTEGER,                                   -- set when absent from a non-empty fetch
    PRIMARY KEY (account_id, product_id)
) WITHOUT ROWID;
CREATE INDEX ownerships_product_id ON ownerships (product_id);

CREATE TABLE hidden_games (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    game_id    INTEGER NOT NULL REFERENCES games (id) ON DELETE CASCADE,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (user_id, game_id)
) WITHOUT ROWID;

CREATE VIRTUAL TABLE games_fts USING fts5 (
    title,
    content = 'games',
    content_rowid = 'id',
    tokenize = 'unicode61 remove_diacritics 2'
);

-- +goose StatementBegin
CREATE TRIGGER games_fts_insert AFTER INSERT ON games BEGIN
    INSERT INTO games_fts (rowid, title) VALUES (new.id, new.title);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER games_fts_delete AFTER DELETE ON games BEGIN
    INSERT INTO games_fts (games_fts, rowid, title) VALUES ('delete', old.id, old.title);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER games_fts_update AFTER UPDATE OF title ON games BEGIN
    INSERT INTO games_fts (games_fts, rowid, title) VALUES ('delete', old.id, old.title);
    INSERT INTO games_fts (rowid, title) VALUES (new.id, new.title);
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER games_fts_update;
DROP TRIGGER games_fts_delete;
DROP TRIGGER games_fts_insert;
DROP TABLE games_fts;
DROP TABLE hidden_games;
DROP TABLE ownerships;
DROP TABLE store_products;
DROP TABLE games;
DROP TABLE pending_auth;
DROP TABLE store_credentials;
DROP TABLE store_accounts;
DROP TABLE invites;
DROP TABLE group_members;
DROP TABLE groups;
DROP TABLE sessions;
DROP TABLE users;
