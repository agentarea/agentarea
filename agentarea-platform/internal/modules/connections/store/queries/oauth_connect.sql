-- name: AttachConnectionAuth :execrows
WITH c AS (
    UPDATE connections SET auth_config_id = @auth_config_id, updated_at = @now
    WHERE connections.id = @id AND connections.workspace_id = @workspace_id AND connections.kind = 'openapi'
    RETURNING connections.id
)
UPDATE openapi_connections o SET status = 'active' FROM c WHERE o.id = c.id;
