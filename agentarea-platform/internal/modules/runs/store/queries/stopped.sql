-- name: EndUnfinishedTask :execrows
UPDATE tasks SET status = sqlc.arg(status)::text, error = sqlc.narg(error)::text,
    updated_at = sqlc.arg(now)::timestamp, completed_at = sqlc.arg(now)::timestamp
WHERE id = @id AND workspace_id = @workspace_id AND status = sqlc.arg(expected)::text
  AND status NOT IN ('blocked', 'completed', 'failed', 'cancelled');

-- name: LastEntry :one
SELECT seq, event_id, name, COALESCE(meta::text, '{}')::text AS meta FROM task_conversation_entries
WHERE task_id = @task_id AND workspace_id = @workspace_id
ORDER BY seq DESC LIMIT 1;

-- name: ReopenDelegatedTask :execrows
UPDATE tasks SET status = 'running', execution_id = sqlc.arg(execution_id)::text, error = NULL, completed_at = NULL,
    updated_at = sqlc.arg(now)::timestamp, started_at = COALESCE(started_at, sqlc.arg(now)::timestamp)
WHERE id = @id AND workspace_id = @workspace_id;
