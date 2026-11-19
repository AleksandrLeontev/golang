-- name: CreateAgent :one
INSERT INTO agents (email, password_hash, role)
VALUES ($1, $2, $3)
RETURNING id, email, password_hash, created_at, role;

-- name: GetAgentByEmail :one
SELECT id, email, password_hash, created_at, role
FROM agents
WHERE email = $1;

-- name: GetAgentByID :one
SELECT id, email, password_hash, created_at, role
FROM agents
WHERE id = $1;

-- name: ListAgents :many
SELECT id, email, password_hash, created_at, role
FROM agents
ORDER BY email;

-- name: UpdateAgentRole :one
UPDATE agents
SET role = $2
WHERE id = $1
RETURNING id, email, password_hash, created_at, role;

-- name: CountAgents :one
SELECT count(*) FROM agents;

-- name: CountAdministrators :one
SELECT count(*) FROM agents
WHERE role = 'admin';
