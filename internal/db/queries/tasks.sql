-- Все пользовательские запросы скоуплены по user_id — пользователь физически
-- не может достучаться до чужих задач, даже угадав id.

-- name: ListTasksByUserID :many
SELECT id, user_id, title, done, created_at, description, image_url, priority,
       assigned_agent_id, assigned_at
FROM tasks
WHERE user_id = $1
ORDER BY id DESC;

-- name: GetTask :one
SELECT id, user_id, title, done, created_at, description, image_url, priority,
       assigned_agent_id, assigned_at
FROM tasks
WHERE id = $1 AND user_id = $2;

-- name: CreateTask :one
INSERT INTO tasks (user_id, title, description, image_url, priority)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, user_id, title, done, created_at, description, image_url, priority,
          assigned_agent_id, assigned_at;

-- name: UpdateTask :one
UPDATE tasks
SET title = $3, description = $4, image_url = $5, priority = $6
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, title, done, created_at, description, image_url, priority,
          assigned_agent_id, assigned_at;

-- name: DeleteTask :execrows
DELETE FROM tasks
WHERE id = $1 AND user_id = $2;

-- name: ListAllTasks :many
SELECT id, user_id, title, done, created_at, description, image_url, priority,
       assigned_agent_id, assigned_at
FROM tasks
ORDER BY done, assigned_agent_id IS NOT NULL, created_at DESC, id DESC;

-- name: ClaimNextTask :one
WITH next_task AS (
    SELECT tasks.id
    FROM tasks
    WHERE tasks.done = FALSE
      AND tasks.assigned_agent_id IS NULL
      AND EXISTS (
          SELECT 1
          FROM task_queues
          JOIN queue_agents ON queue_agents.queue_id = task_queues.queue_id
          WHERE task_queues.task_id = tasks.id
            AND queue_agents.agent_id = $1
      )
    ORDER BY CASE tasks.priority
        WHEN 'high' THEN 1
        WHEN 'medium' THEN 2
        WHEN 'low' THEN 3
    END, tasks.created_at, tasks.id
    FOR UPDATE SKIP LOCKED
    LIMIT 1
)
UPDATE tasks
SET assigned_agent_id = $1, assigned_at = now()
FROM next_task
WHERE tasks.id = next_task.id
RETURNING tasks.id, tasks.user_id, tasks.title, tasks.done, tasks.created_at,
          tasks.description, tasks.image_url, tasks.priority, tasks.assigned_agent_id, tasks.assigned_at;

-- name: CompleteTask :one
UPDATE tasks
SET done = TRUE
WHERE id = $1 AND assigned_agent_id = $2 AND done = FALSE
RETURNING id, user_id, title, done, created_at, description, image_url, priority,
          assigned_agent_id, assigned_at;

-- name: GetTaskByID :one
SELECT id, user_id, title, done, created_at, description, image_url, priority,
       assigned_agent_id, assigned_at
FROM tasks
WHERE id = $1;

-- name: UpsertTaskPDF :one
INSERT INTO task_pdfs (task_id, pdf_url)
VALUES ($1, $2)
ON CONFLICT (task_id) DO UPDATE SET pdf_url = EXCLUDED.pdf_url
RETURNING id, task_id, pdf_url, created_at;

-- name: GetTaskPDF :one
SELECT id, task_id, pdf_url, created_at
FROM task_pdfs
WHERE task_id = $1;

-- name: ListTaskPDFsByUserID :many
SELECT task_pdfs.task_id, task_pdfs.pdf_url
FROM task_pdfs
JOIN tasks ON tasks.id = task_pdfs.task_id
WHERE tasks.user_id = $1;
