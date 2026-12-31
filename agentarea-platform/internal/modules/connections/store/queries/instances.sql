-- An MCP instance is a connection of kind mcp: the connections row and its
-- mcp_server_instances detail row, one id (ADR-0071).
-- Instances visible to a workspace: its own and the platform-managed ones.
-- Writes re-assert the strict workspace filter.

-- name: ListInstances :many
SELECT c.id, c.workspace_id, c.created_by, c.name, c.description, i.server_spec_id, i.transport, i.json_spec,
       i.verification, c.last_dispatch, i.tools, i.events, c.auth_config_id, c.managed_by, c.cost,
       c.created_at, c.updated_at, i.run_on, i.dataplane_id, c.slug
FROM connections c JOIN mcp_server_instances i ON i.id = c.id
WHERE c.workspace_id = @workspace_id OR c.managed_by = 'platform'
ORDER BY c.created_at, c.id;

-- name: GetInstance :one
SELECT c.id, c.workspace_id, c.created_by, c.name, c.description, i.server_spec_id, i.transport, i.json_spec,
       i.verification, c.last_dispatch, i.tools, i.events, c.auth_config_id, c.managed_by, c.cost,
       c.created_at, c.updated_at, i.run_on, i.dataplane_id, c.slug
FROM connections c JOIN mcp_server_instances i ON i.id = c.id
WHERE c.id = @id AND (c.workspace_id = @workspace_id OR c.managed_by = 'platform');

-- name: GetInstancesByIDs :many
SELECT c.id, c.workspace_id, c.created_by, c.name, c.description, i.server_spec_id, i.transport, i.json_spec,
       i.verification, c.last_dispatch, i.tools, i.events, c.auth_config_id, c.managed_by, c.cost,
       c.created_at, c.updated_at, i.run_on, i.dataplane_id, c.slug
FROM connections c JOIN mcp_server_instances i ON i.id = c.id
WHERE c.id = ANY(@ids::uuid[]) AND (c.workspace_id = @workspace_id OR c.managed_by = 'platform');

-- name: LockInstance :one
SELECT c.id, c.workspace_id, c.created_by, c.name, c.description, i.server_spec_id, i.transport, i.json_spec,
       i.verification, c.last_dispatch, i.tools, i.events, c.auth_config_id, c.managed_by, c.cost,
       c.created_at, c.updated_at, i.run_on, i.dataplane_id, c.slug
FROM connections c JOIN mcp_server_instances i ON i.id = c.id
WHERE c.id = @id AND (c.workspace_id = @workspace_id OR c.managed_by = 'platform')
FOR UPDATE;

-- name: InsertInstance :one
WITH c AS (
    INSERT INTO connections (id, workspace_id, kind, created_by, name, description, auth_config_id, cost, created_at, updated_at, slug)
    VALUES (@id, @workspace_id, 'mcp', @created_by, @name, sqlc.narg('description'), sqlc.narg('auth_config_id'),
            sqlc.narg('cost'), @now, @now, sqlc.narg('slug'))
    RETURNING id, workspace_id, created_by, name, description, last_dispatch, auth_config_id, managed_by, cost,
              created_at, updated_at, slug
), i AS (
    INSERT INTO mcp_server_instances (id, server_spec_id, transport, json_spec, verification, network_scope, run_on, dataplane_id)
    SELECT c.id, @server_spec_id::text, @transport::text, @json_spec::jsonb, @verification::jsonb, 'private', @run_on::text, sqlc.narg('dataplane_id')::uuid FROM c
    RETURNING id, server_spec_id, transport, json_spec, verification, tools, events, run_on, dataplane_id
)
SELECT c.id, c.workspace_id, c.created_by, c.name, c.description, i.server_spec_id, i.transport, i.json_spec,
       i.verification, c.last_dispatch, i.tools, i.events, c.auth_config_id, c.managed_by, c.cost,
       c.created_at, c.updated_at, i.run_on, i.dataplane_id, c.slug
FROM c JOIN i ON i.id = c.id;

-- name: UpdateInstance :execrows
WITH c AS (
    UPDATE connections
    SET name = @name, description = sqlc.narg('description'), cost = sqlc.narg('cost'), updated_at = @now
    WHERE connections.id = @id AND connections.workspace_id = @workspace_id AND connections.kind = 'mcp'
    RETURNING connections.id
)
UPDATE mcp_server_instances i SET json_spec = @json_spec, run_on = @run_on::text, dataplane_id = sqlc.narg('dataplane_id')::uuid FROM c WHERE i.id = c.id;

-- name: SetInstanceJSONSpec :execrows
WITH c AS (
    UPDATE connections SET updated_at = @now
    WHERE connections.id = @id AND connections.workspace_id = @workspace_id AND connections.kind = 'mcp'
    RETURNING connections.id
)
UPDATE mcp_server_instances i SET json_spec = @json_spec FROM c WHERE i.id = c.id;

-- name: SetInstanceAuthConfig :execrows
UPDATE connections
SET auth_config_id = sqlc.narg('auth_config_id'), updated_at = @now
WHERE id = @id AND workspace_id = @workspace_id AND kind = 'mcp';

-- Verification writes reach platform-managed rows too: the monitor verifies them.
-- name: SetInstanceVerification :execrows
UPDATE mcp_server_instances i
SET verification = @verification
FROM connections c
WHERE c.id = i.id AND i.id = @id AND (c.workspace_id = @workspace_id OR c.managed_by = 'platform');

-- name: SetInstanceDiscovery :execrows
UPDATE mcp_server_instances i
SET verification = @verification, tools = sqlc.narg('tools'), events = sqlc.narg('events')
FROM connections c
WHERE c.id = i.id AND i.id = @id AND (c.workspace_id = @workspace_id OR c.managed_by = 'platform');

-- name: SetInstanceLastDispatch :execrows
UPDATE connections
SET last_dispatch = @last_dispatch
WHERE id = @id AND kind = 'mcp' AND (workspace_id = @workspace_id OR managed_by = 'platform');

-- name: DeleteInstance :execrows
DELETE FROM connections WHERE id = @id AND workspace_id = @workspace_id AND kind = 'mcp';

-- name: InstanceNameTaken :one
SELECT EXISTS (
    SELECT 1 FROM connections
    WHERE workspace_id = @workspace_id AND kind = 'mcp' AND name = @name AND id <> @except_id
)::bool;

-- name: ConnectionSlugTaken :one
SELECT EXISTS (
    SELECT 1 FROM connections WHERE workspace_id = @workspace_id AND slug = @slug::text
)::bool;

-- name: ConnectionIDBySlug :one
SELECT id FROM connections WHERE workspace_id = @workspace_id AND slug = @slug::text;

-- Global: the monitor's sweeps and the proxy's workspace binding span workspaces.

-- name: InterruptStaleVerifications :execrows
UPDATE mcp_server_instances
SET verification = @verification
WHERE verification->>'status' = 'in_progress'
  AND (verification->>'at')::timestamptz < @before::timestamptz;

-- name: ListNeverAttempted :many
SELECT c.id, c.workspace_id, c.managed_by
FROM connections c JOIN mcp_server_instances i ON i.id = c.id
WHERE (i.transport IN ('docker', 'command') OR c.managed_by = 'platform')
  AND i.verification->>'status' = 'never_attempted'
ORDER BY c.created_at, c.id
LIMIT @max_rows::int;

-- name: ConnectionWorkspace :many
SELECT id, workspace_id, kind::text AS kind FROM connections WHERE id = @id;
