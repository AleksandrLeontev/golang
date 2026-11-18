-- Все запросы скоуплены по user_id — пользователь физически не может
-- достучаться до чужих задач, даже угадав id.

-- name: ListTasksByUserID :many
SELECT id, user_id, title, done, created_at
FROM tasks
WHERE user_id = $1
ORDER BY id;

-- name: GetTask :one
SELECT id, user_id, title, done, created_at
FROM tasks
WHERE id = $1 AND user_id = $2;

-- name: CreateTask :one
INSERT INTO tasks (user_id, title)
VALUES ($1, $2)
RETURNING id, user_id, title, done, created_at;

-- name: UpdateTask :one
UPDATE tasks
SET title = $3, done = $4
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, title, done, created_at;

-- name: DeleteTask :execrows
DELETE FROM tasks
WHERE id = $1 AND user_id = $2;
