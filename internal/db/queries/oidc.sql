-- name: GetUserByOIDCIdentity :one
SELECT u.*
FROM users u
JOIN user_oidc_identities oi ON oi.user_id = u.id
WHERE oi.issuer = ? AND oi.subject = ?;

-- name: CreateOIDCIdentity :exec
INSERT INTO user_oidc_identities (user_id, issuer, subject, email, created_at)
VALUES (?, ?, ?, ?, ?);

-- name: CountUserOIDCIdentities :one
SELECT COUNT(*) FROM user_oidc_identities WHERE user_id = ?;

-- name: CreateOIDCFlow :exec
INSERT INTO oidc_flows (token_hash, kind, ciphertext, expires_at, created_at)
VALUES (?, ?, ?, ?, ?);

-- name: GetOIDCFlow :one
SELECT * FROM oidc_flows WHERE token_hash = ? AND kind = ?;

-- name: DeleteOIDCFlow :exec
DELETE FROM oidc_flows WHERE token_hash = ?;

-- name: DeleteExpiredOIDCFlows :execrows
DELETE FROM oidc_flows WHERE expires_at <= ?;
