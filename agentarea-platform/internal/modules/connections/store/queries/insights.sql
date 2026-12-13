-- name: InstanceNetworkScopes :many
SELECT i.id, i.network_scope FROM mcp_server_instances i JOIN connections c ON c.id = i.id
WHERE c.workspace_id = @workspace_id OR c.managed_by = 'platform';
