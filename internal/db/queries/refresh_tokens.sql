-- name: CreateRefreshToken :exec
INSERT INTO refresh_tokens (token, user_id, expires_at)
VALUES ($1, $2, $3);

-- name: ConsumeRefreshToken :one
DELETE FROM refresh_tokens
WHERE token = $1 AND expires_at > now()
RETURNING user_id;

-- name: RevokeRefreshToken :exec
DELETE FROM refresh_tokens
WHERE token = $1;
