-- name: EnsureTag :one
INSERT INTO tags (name)
VALUES ($1)
ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
RETURNING id, name, created_at;

-- name: EnsureQueue :one
INSERT INTO queues (name)
VALUES ($1)
ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
RETURNING id, name, created_at;

-- name: DeleteTaskTags :exec
DELETE FROM task_tags
WHERE task_id = $1;

-- name: MatchTaskTags :exec
WITH attributes AS (
    SELECT
        tag_id,
        MAX(value) FILTER (WHERE attribute = 'title') AS title,
        MAX(value) FILTER (WHERE attribute = 'description') AS description,
        MAX(value) FILTER (WHERE attribute = 'priority') AS priority
    FROM tag_attributes
    GROUP BY tag_id
)
INSERT INTO task_tags (task_id, tag_id)
SELECT sqlc.arg(task_id)::BIGINT, tag_id
FROM attributes
WHERE (title IS NULL OR title = sqlc.arg(task_title)::TEXT)
  AND (description IS NULL OR description = sqlc.arg(task_description)::TEXT)
  AND (priority IS NULL OR priority = sqlc.arg(task_priority)::TEXT)
ON CONFLICT DO NOTHING;

-- name: DeleteTaskQueues :exec
DELETE FROM task_queues
WHERE task_id = $1;

-- name: MatchTaskQueues :exec
INSERT INTO task_queues (task_id, queue_id)
SELECT DISTINCT sqlc.arg(task_id)::BIGINT, queue_tags.queue_id
FROM task_tags
JOIN queue_tags ON queue_tags.tag_id = task_tags.tag_id
WHERE task_tags.task_id = sqlc.arg(task_id)::BIGINT
ON CONFLICT DO NOTHING;

-- name: RebuildTaskTags :exec
WITH attributes AS (
    SELECT
        tag_id,
        MAX(value) FILTER (WHERE attribute = 'title') AS title,
        MAX(value) FILTER (WHERE attribute = 'description') AS description,
        MAX(value) FILTER (WHERE attribute = 'priority') AS priority
    FROM tag_attributes
    GROUP BY tag_id
), deleted AS (
    DELETE FROM task_tags
)
INSERT INTO task_tags (task_id, tag_id)
SELECT tasks.id, attributes.tag_id
FROM tasks
JOIN attributes ON
    (attributes.title IS NULL OR attributes.title = tasks.title)
    AND (attributes.description IS NULL OR attributes.description = tasks.description)
    AND (attributes.priority IS NULL OR attributes.priority = tasks.priority::TEXT)
ON CONFLICT DO NOTHING;

-- name: RebuildTaskQueues :exec
WITH deleted AS (
    DELETE FROM task_queues
)
INSERT INTO task_queues (task_id, queue_id)
SELECT DISTINCT task_tags.task_id, queue_tags.queue_id
FROM task_tags
JOIN queue_tags ON queue_tags.tag_id = task_tags.tag_id
ON CONFLICT DO NOTHING;
