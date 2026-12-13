-- name: MCPInstanceExists :one
SELECT EXISTS (
    SELECT 1 FROM connections
    WHERE id = @id AND kind = 'mcp' AND (workspace_id = @workspace_id OR managed_by = 'platform')
)::bool;

-- name: MCPInstanceNames :many
SELECT id, name FROM connections
WHERE id = ANY(@ids::uuid[]) AND kind = 'mcp' AND (workspace_id = @workspace_id OR managed_by = 'platform');

-- name: MCPInstanceFlags :many
SELECT id, managed_by FROM connections
WHERE id = ANY(@ids::uuid[]) AND kind = 'mcp' AND (workspace_id = @workspace_id OR managed_by = 'platform');

-- name: OpenAPIConnectionFlags :many
SELECT id, managed_by FROM connections
WHERE id = ANY(@ids::uuid[]) AND kind = 'openapi' AND (workspace_id = @workspace_id OR managed_by = 'platform');

-- name: OpenAPIConnectionNames :many
SELECT id, name FROM connections
WHERE id = ANY(@ids::uuid[]) AND kind = 'openapi' AND (workspace_id = @workspace_id OR managed_by = 'platform');

-- name: ConnectionsNamed :many
SELECT id, created_by, managed_by FROM connections
WHERE name = @name AND (@kind::text = '' OR kind = @kind::text) AND (workspace_id = @workspace_id OR managed_by = 'platform')
ORDER BY created_at DESC;

-- name: ConnectionsCreatedBy :many
SELECT c.id FROM connections c WHERE c.workspace_id = @workspace_id::text AND c.created_by = @created_by::text
    AND c.created_at <= @before::timestamp;

-- name: ConnectionRefs :many
SELECT id, name, kind, managed_by FROM connections
WHERE id = ANY(@ids::uuid[]) AND (workspace_id = @workspace_id OR managed_by = 'platform');
