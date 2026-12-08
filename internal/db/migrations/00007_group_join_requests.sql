-- Consent-based group join requests: adding an existing user by username
-- creates a pending request that the target user must accept before joining
-- the group. See docs/decisions.md (D8) and docs/architecture.md.

-- +goose Up
CREATE TABLE group_join_requests (
    id             INTEGER PRIMARY KEY,
    group_id       INTEGER NOT NULL REFERENCES groups (id) ON DELETE CASCADE,
    target_user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    invited_by     INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at     INTEGER NOT NULL,
    UNIQUE (group_id, target_user_id)
);

CREATE INDEX group_join_requests_target_created ON group_join_requests (target_user_id, created_at DESC, id DESC);
CREATE INDEX group_join_requests_group_id ON group_join_requests (group_id);
CREATE INDEX group_join_requests_invited_by ON group_join_requests (invited_by);

-- +goose Down
DROP INDEX group_join_requests_invited_by;
DROP INDEX group_join_requests_group_id;
DROP INDEX group_join_requests_target_created;
DROP TABLE group_join_requests;
