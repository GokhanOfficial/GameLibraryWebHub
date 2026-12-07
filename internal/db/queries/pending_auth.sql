-- name: DeleteExpiredPendingAuth :execrows
DELETE FROM pending_auth WHERE expires_at <= ?;
