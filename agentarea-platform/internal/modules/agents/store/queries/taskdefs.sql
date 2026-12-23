-- name: InsertTaskDef :exec
INSERT INTO task_definitions (id, created_at, updated_at, workspace_id, created_by, name, description, agent_id, parameters, acceptance, steps)
VALUES (@id, @now, @now, @workspace_id, @created_by, @name, @description, @agent_id, @parameters, @acceptance, @steps);

-- name: GetTaskDef :one
SELECT id, created_at, updated_at, workspace_id, created_by, name, description, agent_id, parameters, acceptance, steps
FROM task_definitions WHERE workspace_id = @workspace_id AND id = @id;

-- name: ListTaskDefs :many
SELECT id, created_at, updated_at, workspace_id, created_by, name, description, agent_id, parameters, acceptance, steps
FROM task_definitions
WHERE workspace_id = @workspace_id AND (sqlc.narg(agent_id)::uuid IS NULL OR agent_id = sqlc.narg(agent_id)::uuid)
ORDER BY created_at DESC
LIMIT @row_limit;

-- name: UpdateTaskDef :exec
UPDATE task_definitions SET name = @name, description = @description, agent_id = @agent_id, parameters = @parameters, acceptance = @acceptance,
    steps = @steps, updated_at = @now
WHERE workspace_id = @workspace_id AND id = @id;

-- name: DeleteTaskDef :execrows
DELETE FROM task_definitions WHERE workspace_id = @workspace_id AND id = @id;

-- name: TaskDefAgentStatus :one
SELECT status FROM agents WHERE workspace_id = @workspace_id AND id = @id;

-- name: TaskDefsWithAgents :many
SELECT d.id, d.name, d.description, d.agent_id, d.parameters, d.acceptance, d.steps, a.name AS agent_name, a.status AS agent_status
FROM task_definitions d JOIN agents a ON a.id = d.agent_id AND a.workspace_id = d.workspace_id
WHERE d.workspace_id = @workspace_id AND d.id = ANY(@ids::uuid[]);

-- name: TaskStepAgents :many
SELECT id, name, status FROM agents WHERE workspace_id = @workspace_id AND id = ANY(@ids::uuid[]);

-- name: TaskDefsUsingStep :many
SELECT id, name FROM task_definitions
WHERE workspace_id = @workspace_id AND steps @> jsonb_build_array(jsonb_build_object('task_definition_id', @step_id::text))
ORDER BY name;

-- name: LockTaskDef :many
SELECT id FROM task_definitions WHERE workspace_id = @workspace_id AND id = @id FOR UPDATE;

-- name: ShareTaskDefs :many
SELECT id FROM task_definitions WHERE workspace_id = @workspace_id AND id = ANY(@ids::uuid[]) ORDER BY id FOR SHARE;

-- name: AgentsWithTaskTool :many
SELECT name FROM agents
WHERE workspace_id = @workspace_id AND (@archived::boolean OR status <> 'archived')
  AND tools::jsonb @> jsonb_build_array(jsonb_build_object('type', 'task', 'settings', jsonb_build_object('task_definition_id', @definition_id::text)))
ORDER BY name;
