-- name: CreateAgentRefreshToken :exec
INSERT INTO agent_refresh_tokens (token, agent_id, expires_at)
VALUES ($1, $2, $3);

-- name: ConsumeAgentRefreshToken :one
DELETE FROM agent_refresh_tokens
WHERE token = $1 AND expires_at > now()
RETURNING agent_id;

-- name: RevokeAgentRefreshToken :exec
DELETE FROM agent_refresh_tokens
WHERE token = $1;
