-- OIDC identity links and short-lived authorization / first-run setup flows.
-- Timestamps are UTC Unix seconds.

-- +goose Up
CREATE TABLE user_oidc_identities (
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    issuer     TEXT    NOT NULL,
    subject    TEXT    NOT NULL,
    email      TEXT    NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    PRIMARY KEY (issuer, subject)
) WITHOUT ROWID;
CREATE INDEX user_oidc_identities_user_id ON user_oidc_identities (user_id);

CREATE TABLE oidc_flows (
    token_hash BLOB    PRIMARY KEY,                             -- SHA-256 of the flow cookie token
    kind       TEXT    NOT NULL CHECK (kind IN ('auth', 'setup')),
    ciphertext BLOB    NOT NULL,                                -- AES-256-GCM sealed JSON state
    expires_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL
) WITHOUT ROWID;
CREATE INDEX oidc_flows_expires_at ON oidc_flows (expires_at);

-- +goose Down
DROP TABLE oidc_flows;
DROP TABLE user_oidc_identities;
