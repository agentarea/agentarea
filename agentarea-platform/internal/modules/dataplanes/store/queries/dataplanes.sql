-- name: InsertJoinToken :exec
INSERT INTO dataplane_join_tokens (id, workspace_id, name, token_hash, token_prefix, created_by, created_at, expires_at, labels, max_uses)
VALUES (@id, @workspace_id, @name, @token_hash, @token_prefix, @created_by, @created_at, sqlc.narg(expires_at), @labels, sqlc.narg(max_uses));

-- name: ListJoinTokens :many
SELECT id, workspace_id, name, token_prefix, created_by, created_at, expires_at, revoked_at, labels, max_uses, uses
FROM dataplane_join_tokens WHERE workspace_id = $1 ORDER BY created_at DESC, id;

-- name: RevokeJoinToken :execrows
UPDATE dataplane_join_tokens SET revoked_at = COALESCE(revoked_at, @now)
WHERE workspace_id = @workspace_id AND id = @id;

-- name: JoinTokenByHash :one
SELECT id, workspace_id, name, token_prefix, created_by, created_at, expires_at, revoked_at, labels, max_uses, uses
FROM dataplane_join_tokens WHERE token_hash = $1;

-- name: UseJoinToken :execrows
UPDATE dataplane_join_tokens SET uses = uses + 1
WHERE workspace_id = @workspace_id AND id = @id AND revoked_at IS NULL AND (max_uses IS NULL OR uses < max_uses);

-- name: LockJoins :exec
-- 1146112590 ('DPJN') is the class of a workspace's join lock.
SELECT pg_advisory_xact_lock(1146112590, hashtext(@workspace_id::text));

-- name: CountLiveDataplanes :one
SELECT count(*) FROM dataplanes
WHERE workspace_id = @workspace_id AND revoked_at IS NULL
  AND (last_seen_at >= @seen_since OR (last_seen_at IS NULL AND created_at >= @joined_since));

-- name: InsertDataplane :exec
INSERT INTO dataplanes (id, workspace_id, join_token_id, name, labels, reported_labels, key_hash, key_prefix, version, backend, created_at)
VALUES (@id, @workspace_id, @join_token_id, @name, @labels, @reported_labels, @key_hash, @key_prefix, @version, @backend, @created_at);

-- name: ListDataplanes :many
SELECT id, workspace_id, join_token_id, name, labels, reported_labels, version, backend, created_at, last_seen_at, revoked_at, roles, harnesses
FROM dataplanes WHERE workspace_id = $1 AND revoked_at IS NULL ORDER BY created_at, id;

-- name: DataplaneByID :one
SELECT id, workspace_id, join_token_id, name, labels, reported_labels, version, backend, created_at, last_seen_at, revoked_at, roles, harnesses
FROM dataplanes WHERE workspace_id = @workspace_id AND id = @id;

-- name: LockedDataplaneByID :one
SELECT id, workspace_id, join_token_id, name, labels, reported_labels, version, backend, created_at, last_seen_at, revoked_at, roles, harnesses
FROM dataplanes WHERE workspace_id = @workspace_id AND id = @id
FOR SHARE;

-- name: DataplaneByKeyHash :one
SELECT id, workspace_id, join_token_id, name, labels, reported_labels, version, backend, created_at, last_seen_at, revoked_at, roles, harnesses
FROM dataplanes WHERE key_hash = $1;

-- name: RevokeDataplane :execrows
UPDATE dataplanes SET revoked_at = COALESCE(revoked_at, @now)
WHERE workspace_id = @workspace_id AND id = @id;

-- name: SeenDataplane :execrows
UPDATE dataplanes SET name = @name, reported_labels = @reported_labels, version = @version, backend = @backend,
    roles = @roles, harnesses = @harnesses, last_seen_at = @now
WHERE workspace_id = @workspace_id AND id = @id AND revoked_at IS NULL;

-- name: SetDataplaneLabels :execrows
UPDATE dataplanes SET labels = @labels
WHERE workspace_id = @workspace_id AND id = @id AND revoked_at IS NULL;

-- name: TouchDataplane :execrows
UPDATE dataplanes SET last_seen_at = @now
WHERE workspace_id = @workspace_id AND id = @id AND revoked_at IS NULL;

-- name: GetSettings :one
SELECT execution, selector FROM dataplane_settings WHERE workspace_id = $1;

-- name: PutSettings :exec
INSERT INTO dataplane_settings (workspace_id, execution, selector, updated_by, updated_at)
VALUES (@workspace_id, @execution, @selector, @updated_by, @updated_at)
ON CONFLICT (workspace_id) DO UPDATE
SET execution = EXCLUDED.execution, selector = EXCLUDED.selector, updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at;

-- name: InsertRegistryCredential :exec
INSERT INTO dataplane_registry_credentials (id, workspace_id, registry, username, secret_id, created_by, created_at)
VALUES (@id, @workspace_id, @registry, @username, @secret_id, @created_by, @created_at);

-- name: ListRegistryCredentials :many
SELECT id, workspace_id, registry, username, secret_id, created_by, created_at
FROM dataplane_registry_credentials WHERE workspace_id = $1 ORDER BY registry, id;

-- name: RegistryCredentialFor :one
SELECT id, workspace_id, registry, username, secret_id, created_by, created_at
FROM dataplane_registry_credentials WHERE workspace_id = @workspace_id AND registry = @registry;

-- name: DeleteRegistryCredential :execrows
DELETE FROM dataplane_registry_credentials WHERE workspace_id = @workspace_id AND id = @id;
