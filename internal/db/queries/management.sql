-- name: ListTags :many
SELECT id, name, created_at
FROM tags
ORDER BY name;

-- name: GetTagByID :one
SELECT id, name, created_at
FROM tags
WHERE id = $1;

-- name: CreateTag :one
INSERT INTO tags (name)
VALUES ($1)
RETURNING id, name, created_at;

-- name: UpdateTag :one
UPDATE tags
SET name = $2
WHERE id = $1
RETURNING id, name, created_at;

-- name: DeleteTag :execrows
DELETE FROM tags
WHERE id = $1;

-- name: ListAllTagAttributes :many
SELECT id, tag_id, attribute, value
FROM tag_attributes
ORDER BY tag_id, attribute;

-- name: ListTagAttributesByTagID :many
SELECT id, tag_id, attribute, value
FROM tag_attributes
WHERE tag_id = $1
ORDER BY attribute;

-- name: DeleteTagAttributes :exec
DELETE FROM tag_attributes
WHERE tag_id = $1;

-- name: CreateTagAttribute :exec
INSERT INTO tag_attributes (tag_id, attribute, value)
VALUES ($1, $2, $3);

-- name: EnsureTagAttribute :exec
INSERT INTO tag_attributes (tag_id, attribute, value)
VALUES ($1, $2, $3)
ON CONFLICT (tag_id, attribute) DO UPDATE SET value = EXCLUDED.value;

-- name: ListQueues :many
SELECT id, name, created_at
FROM queues
ORDER BY name;

-- name: GetQueueByID :one
SELECT id, name, created_at
FROM queues
WHERE id = $1;

-- name: CreateQueue :one
INSERT INTO queues (name)
VALUES ($1)
RETURNING id, name, created_at;

-- name: UpdateQueue :one
UPDATE queues
SET name = $2
WHERE id = $1
RETURNING id, name, created_at;

-- name: DeleteQueue :execrows
DELETE FROM queues
WHERE id = $1;

-- name: AddTagToQueue :exec
INSERT INTO queue_tags (queue_id, tag_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: AssignAgentToQueue :exec
INSERT INTO queue_agents (queue_id, agent_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: ListQueueTagRelations :many
SELECT queue_id, tag_id
FROM queue_tags
ORDER BY queue_id, tag_id;

-- name: ListQueueAgentRelations :many
SELECT queue_id, agent_id
FROM queue_agents
ORDER BY queue_id, agent_id;

-- name: ListQueueTagIDs :many
SELECT tag_id
FROM queue_tags
WHERE queue_id = $1
ORDER BY tag_id;

-- name: ListQueueAgentIDs :many
SELECT agent_id
FROM queue_agents
WHERE queue_id = $1
ORDER BY agent_id;

-- name: DeleteQueueTags :exec
DELETE FROM queue_tags
WHERE queue_id = $1;

-- name: DeleteQueueAgents :exec
DELETE FROM queue_agents
WHERE queue_id = $1;
