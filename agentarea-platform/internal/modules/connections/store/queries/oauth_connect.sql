-- A connection of either kind signs in with the auth config; an API
-- connection is active from then on. The connection's kind is returned. One that
-- works through its end users' accounts takes no sign-in of a member, even one
-- begun before it did.
-- name: AttachConnectionAuth :one
WITH c AS (
    UPDATE connections SET auth_config_id = @auth_config_id, updated_at = @now
    WHERE connections.id = @id AND connections.workspace_id = @workspace_id AND connections.accounts = 'workspace'
    RETURNING connections.id, connections.kind
), o AS (
    UPDATE openapi_connections o SET status = 'active' FROM c WHERE o.id = c.id AND c.kind = 'openapi'
    RETURNING o.id
)
SELECT c.kind FROM c;
