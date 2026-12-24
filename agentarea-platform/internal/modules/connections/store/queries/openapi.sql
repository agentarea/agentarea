-- An API connection is a connection of kind openapi: the connections row and
-- its openapi_connections detail row, one id (ADR-0071).

-- name: ListOpenAPIConnections :many
SELECT c.id, c.workspace_id, c.created_by, c.name, c.description, o.spec_url, o.base_url, c.auth_config_id,
       o.registry_item_id, o.custom_headers, o.custom_query_params, o.url_variables, o.available_tools,
       o.status, c.last_dispatch, c.managed_by, c.cost, c.accounts, c.created_at, c.updated_at
FROM connections c JOIN openapi_connections o ON o.id = c.id
WHERE (c.workspace_id = @workspace_id OR c.managed_by = 'platform')
  AND (sqlc.narg('status')::text IS NULL OR o.status = sqlc.narg('status')::text)
  AND (sqlc.narg('pattern')::text IS NULL
       OR c.name ILIKE sqlc.narg('pattern')::text
       OR c.description ILIKE sqlc.narg('pattern')::text)
ORDER BY c.created_at DESC, c.id
LIMIT @page_limit::int OFFSET @page_offset::int;

-- name: GetOpenAPIConnection :one
SELECT c.id, c.workspace_id, c.created_by, c.name, c.description, o.spec_url, o.base_url, c.auth_config_id,
       o.registry_item_id, o.custom_headers, o.custom_query_params, o.url_variables, o.available_tools,
       o.status, c.last_dispatch, c.managed_by, c.cost, c.accounts, c.created_at, c.updated_at
FROM connections c JOIN openapi_connections o ON o.id = c.id
WHERE c.id = @id AND (c.workspace_id = @workspace_id OR c.managed_by = 'platform');

-- name: DeleteOpenAPIConnection :execrows
DELETE FROM connections WHERE id = @id AND workspace_id = @workspace_id AND kind = 'openapi';
