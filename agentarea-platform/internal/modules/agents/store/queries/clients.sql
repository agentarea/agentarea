-- name: InsertClient :exec
INSERT INTO clients (id, created_at, updated_at, workspace_id, created_by, name, description, kind, allow_domains, sandbox)
VALUES (@id, @now, @now, @workspace_id, @created_by, @name, @description, @kind, '[]'::jsonb, true);

-- name: GetClient :one
SELECT id, workspace_id, created_by, name, description, kind, models, default_model, allow_domains, sandbox, dataplane_id, dataplane_bound_by, plan_usage
FROM clients WHERE workspace_id = @workspace_id AND id = @id;

-- name: LockedClient :one
SELECT id, workspace_id, created_by, name, description, kind, models, default_model, allow_domains, sandbox, dataplane_id, dataplane_bound_by, plan_usage
FROM clients WHERE workspace_id = @workspace_id AND id = @id
FOR UPDATE;

-- name: ListClients :many
SELECT id, workspace_id, created_by, name, description, kind, models, default_model, allow_domains, sandbox, dataplane_id, dataplane_bound_by, plan_usage
FROM clients
WHERE workspace_id = @workspace_id AND id = ANY(@ids::uuid[])
ORDER BY created_at DESC, id
OFFSET @row_offset LIMIT @row_limit;

-- name: ListClientIDs :many
SELECT id FROM clients WHERE workspace_id = @workspace_id;

-- name: UpdateClient :exec
UPDATE clients SET name = @name, description = @description, kind = sqlc.arg(kind)::varchar, default_model = @default_model,
    allow_domains = @allow_domains, sandbox = @sandbox, updated_at = @now,
    plan_usage = CASE WHEN kind = sqlc.arg(kind)::varchar THEN plan_usage END
WHERE workspace_id = @workspace_id AND id = @id;

-- name: SetClientDataplane :execrows
UPDATE clients SET dataplane_id = sqlc.narg(dataplane_id)::uuid, dataplane_bound_by = sqlc.narg(bound_by)::text, updated_at = @now,
    plan_usage = CASE WHEN dataplane_id IS NOT DISTINCT FROM sqlc.narg(dataplane_id)::uuid THEN plan_usage END
WHERE workspace_id = @workspace_id AND id = @id;

-- name: ListClientsOnDataplane :many
SELECT id, workspace_id, created_by, name, description, kind, models, default_model, allow_domains, sandbox, dataplane_id, dataplane_bound_by, plan_usage
FROM clients
WHERE workspace_id = @workspace_id AND dataplane_id = @dataplane_id
ORDER BY created_at, id;

-- name: UnbindDataplane :many
UPDATE clients SET dataplane_id = NULL, dataplane_bound_by = NULL, plan_usage = NULL, updated_at = @now
WHERE workspace_id = @workspace_id AND dataplane_id = @dataplane_id
RETURNING id;

-- name: DeleteClient :execrows
DELETE FROM clients WHERE workspace_id = @workspace_id AND id = @id;

-- name: CountClientAgents :one
SELECT count(*)::bigint FROM agents WHERE workspace_id = @workspace_id AND client_id = @client_id;

-- name: ClientSkillLinks :many
SELECT cs.client_id, s.id, s.name
FROM client_skills cs
JOIN clients c ON c.id = cs.client_id
JOIN skills s ON s.id = cs.skill_id
WHERE c.workspace_id = @workspace_id AND s.workspace_id = @workspace_id AND cs.client_id = ANY(@ids::uuid[]);

-- name: ClientConnectionLinks :many
SELECT l.client_id, l.connection_id, l.namespace_prefix, l.allowed_tools
FROM client_connections l
JOIN clients c ON c.id = l.client_id
WHERE c.workspace_id = @workspace_id AND l.client_id = ANY(@ids::uuid[]);

-- name: ClientPlatformToolsetLinks :many
SELECT l.client_id, l.toolset, l.disabled_methods
FROM client_platform_toolsets l
JOIN clients c ON c.id = l.client_id
WHERE c.workspace_id = @workspace_id AND l.client_id = ANY(@ids::uuid[])
ORDER BY l.toolset;

-- name: AddClientSkill :exec
INSERT INTO client_skills (client_id, skill_id) VALUES (@client_id, @skill_id) ON CONFLICT DO NOTHING;

-- name: RemoveClientSkill :exec
DELETE FROM client_skills WHERE client_id = @client_id AND skill_id = @skill_id;

-- name: SetClientConnection :exec
INSERT INTO client_connections (client_id, connection_id, namespace_prefix, allowed_tools)
VALUES (@client_id, @connection_id, @namespace_prefix, @allowed_tools)
ON CONFLICT (client_id, connection_id) DO UPDATE
SET namespace_prefix = EXCLUDED.namespace_prefix, allowed_tools = EXCLUDED.allowed_tools;

-- name: RemoveClientConnection :exec
DELETE FROM client_connections WHERE client_id = @client_id AND connection_id = @connection_id;

-- name: SetClientPlatformToolset :exec
INSERT INTO client_platform_toolsets (client_id, toolset, disabled_methods)
VALUES (@client_id, @toolset, @disabled_methods)
ON CONFLICT (client_id, toolset) DO UPDATE SET disabled_methods = EXCLUDED.disabled_methods;

-- name: RemoveClientPlatformToolset :exec
DELETE FROM client_platform_toolsets WHERE client_id = @client_id AND toolset = @toolset;
