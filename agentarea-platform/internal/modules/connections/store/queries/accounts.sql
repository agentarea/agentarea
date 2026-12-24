-- End users' own accounts behind a connection (ADR-0084).

-- name: InsertConnectionAccount :exec
INSERT INTO connection_accounts (id, workspace_id, connection_id, end_user_id, auth_config_id, label, status, created_at, updated_at)
VALUES (@id, @workspace_id, @connection_id, @end_user_id, @auth_config_id, sqlc.narg('label'), @status, @now, @now);

-- name: ListConnectionAccounts :many
SELECT id, connection_id, end_user_id, auth_config_id, label, status, created_at, updated_at
FROM connection_accounts
WHERE workspace_id = @workspace_id AND connection_id = @connection_id
  AND (sqlc.narg('end_user_id')::text IS NULL OR end_user_id = sqlc.narg('end_user_id')::text OR id = ANY (@named::uuid[]))
ORDER BY created_at DESC, id;

-- name: LockConnectionAccount :one
SELECT id, connection_id, end_user_id, auth_config_id, label, status, created_at, updated_at
FROM connection_accounts
WHERE id = @id AND workspace_id = @workspace_id AND connection_id = @connection_id
FOR UPDATE;

-- name: SetConnectionAccountStatus :execrows
UPDATE connection_accounts SET status = @status, updated_at = @now
WHERE id = @id AND workspace_id = @workspace_id;

-- name: SetConnectionAccountLabel :execrows
UPDATE connection_accounts SET label = @label, updated_at = @now
WHERE id = @id AND workspace_id = @workspace_id;

-- name: SetConnectionAccountsMode :execrows
UPDATE connections SET accounts = @accounts, updated_at = @now
WHERE id = @id AND workspace_id = @workspace_id AND kind = 'openapi' AND managed_by IS NULL;
