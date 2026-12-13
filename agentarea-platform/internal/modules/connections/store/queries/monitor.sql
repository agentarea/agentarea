-- The monitor's and the dispatch stamps' writes span workspaces.

-- name: StampLastDispatch :execrows
UPDATE connections SET last_dispatch = @last_dispatch WHERE id = @id AND kind = 'mcp';

-- name: ListPackageImportCandidates :many
SELECT c.id, c.workspace_id, i.server_spec_id, i.json_spec, c.managed_by
FROM connections c JOIN mcp_server_instances i ON i.id = c.id
WHERE i.transport = 'command'
  AND i.verification->>'status' = 'succeeded'
  AND (i.json_spec->'package_import' IS NULL
       OR (i.json_spec->'package_import'->>'status' = 'unavailable'
           AND (i.json_spec->'package_import'->>'at')::timestamptz < @before::timestamptz))
ORDER BY c.created_at, c.id
LIMIT @max_rows::int;

-- name: LockInstanceForImport :one
SELECT c.id, c.workspace_id, i.server_spec_id, i.transport, i.json_spec, c.managed_by
FROM connections c JOIN mcp_server_instances i ON i.id = c.id WHERE c.id = @id FOR UPDATE;

-- name: SetImportedSpec :execrows
WITH c AS (
    UPDATE connections SET updated_at = @now WHERE connections.id = @id AND connections.kind = 'mcp'
    RETURNING connections.id
)
UPDATE mcp_server_instances i
SET json_spec = @json_spec, transport = @transport
FROM c WHERE i.id = c.id;
