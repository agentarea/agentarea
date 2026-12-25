-- Writes and full reads of API connections. Writes assert the strict
-- workspace filter: a platform-managed row is never written from a workspace.

-- name: InsertOpenAPIConnection :one
WITH c AS (
    INSERT INTO connections (id, workspace_id, kind, created_by, name, description, auth_config_id, created_at, updated_at)
    VALUES (@id, @workspace_id, 'openapi', @created_by, @name, sqlc.narg('description'), sqlc.narg('auth_config_id'), @now, @now)
    RETURNING id, workspace_id, created_by, name, description, auth_config_id, last_dispatch, managed_by, cost,
              accounts, created_at, updated_at
), o AS (
    INSERT INTO openapi_connections (
        id, spec_url, spec_content, base_url, registry_item_id, allowed_auth_origins, custom_headers,
        custom_query_params, url_variables, available_tools, status
    )
    SELECT c.id, sqlc.narg('spec_url')::text, sqlc.narg('spec_content')::jsonb, @base_url::text,
           sqlc.narg('registry_item_id')::uuid, sqlc.narg('allowed_auth_origins')::json, sqlc.narg('custom_headers')::json,
           sqlc.narg('custom_query_params')::json, sqlc.narg('url_variables')::json, @available_tools::jsonb, @status::text
    FROM c
    RETURNING id, spec_url, base_url, registry_item_id, custom_headers, custom_query_params, url_variables,
              available_tools, status, spec_content, allowed_auth_origins
)
SELECT c.id, c.workspace_id, c.created_by, c.name, c.description, o.spec_url, o.base_url, c.auth_config_id,
       o.registry_item_id, o.custom_headers, o.custom_query_params, o.url_variables, o.available_tools,
       o.status, c.last_dispatch, c.managed_by, c.cost, c.accounts, c.created_at, c.updated_at,
       o.spec_content, o.allowed_auth_origins
FROM c JOIN o ON o.id = c.id;

-- name: GetOpenAPIConnectionFull :one
SELECT c.id, c.workspace_id, c.created_by, c.name, c.description, o.spec_url, o.base_url, c.auth_config_id,
       o.registry_item_id, o.custom_headers, o.custom_query_params, o.url_variables, o.available_tools,
       o.status, c.last_dispatch, c.managed_by, c.cost, c.accounts, c.created_at, c.updated_at,
       o.spec_content, o.allowed_auth_origins
FROM connections c JOIN openapi_connections o ON o.id = c.id
WHERE c.id = @id AND (c.workspace_id = @workspace_id OR c.managed_by = 'platform');

-- name: LockOpenAPIConnection :one
SELECT c.id, c.workspace_id, c.created_by, c.name, c.description, o.spec_url, o.base_url, c.auth_config_id,
       o.registry_item_id, o.custom_headers, o.custom_query_params, o.url_variables, o.available_tools,
       o.status, c.last_dispatch, c.managed_by, c.cost, c.accounts, c.created_at, c.updated_at,
       o.spec_content, o.allowed_auth_origins
FROM connections c JOIN openapi_connections o ON o.id = c.id
WHERE c.id = @id AND c.workspace_id = @workspace_id
FOR UPDATE;

-- name: UpdateOpenAPIConnection :execrows
WITH c AS (
    UPDATE connections
    SET name = @name, description = sqlc.narg('description'), auth_config_id = sqlc.narg('auth_config_id'),
        cost = sqlc.narg('cost'), updated_at = @now
    WHERE connections.id = @id AND connections.workspace_id = @workspace_id AND connections.kind = 'openapi'
    RETURNING connections.id
)
UPDATE openapi_connections o
SET spec_url = sqlc.narg('spec_url'), spec_content = sqlc.narg('spec_content'), base_url = @base_url,
    custom_headers = sqlc.narg('custom_headers'), custom_query_params = sqlc.narg('custom_query_params'),
    url_variables = sqlc.narg('url_variables'), available_tools = @available_tools
FROM c WHERE o.id = c.id;

-- name: SetOpenAPIDiscovery :execrows
WITH c AS (
    UPDATE connections SET updated_at = @now
    WHERE connections.id = @id AND connections.workspace_id = @workspace_id AND connections.kind = 'openapi'
    RETURNING connections.id
)
UPDATE openapi_connections o
SET available_tools = @available_tools, spec_content = sqlc.narg('spec_content')
FROM c WHERE o.id = c.id;

-- record_dispatch: the last successful call, updated_at untouched.
-- name: SetOpenAPILastDispatch :execrows
UPDATE connections
SET last_dispatch = @last_dispatch
WHERE id = @id AND workspace_id = @workspace_id AND kind = 'openapi';
