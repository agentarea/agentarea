-- name: InsertJoinToken :exec
INSERT INTO dataplane_join_tokens (id, workspace_id, name, token_hash, token_prefix, created_by, created_at, expires_at, max_uses, personal)
VALUES (@id, @workspace_id, @name, @token_hash, @token_prefix, @created_by, @created_at, sqlc.narg(expires_at), sqlc.narg(max_uses), @personal);

-- name: ListJoinTokens :many
SELECT id, workspace_id, name, token_prefix, created_by, created_at, expires_at, revoked_at, max_uses, uses, personal
FROM dataplane_join_tokens WHERE workspace_id = $1 ORDER BY created_at DESC, id;

-- name: RevokeJoinToken :execrows
UPDATE dataplane_join_tokens SET revoked_at = COALESCE(revoked_at, @now)
WHERE workspace_id = @workspace_id AND id = @id;

-- name: JoinTokenByHash :one
SELECT id, workspace_id, name, token_prefix, created_by, created_at, expires_at, revoked_at, max_uses, uses, personal
FROM dataplane_join_tokens WHERE token_hash = $1;

-- name: UseJoinToken :execrows
UPDATE dataplane_join_tokens SET uses = uses + 1
WHERE workspace_id = @workspace_id AND id = @id AND revoked_at IS NULL AND (max_uses IS NULL OR uses < max_uses);

-- name: LockJoins :exec
-- 1146112590 ('DPJN') is the class of a workspace's join lock.
SELECT pg_advisory_xact_lock(1146112590, hashtext(@workspace_id::text));

-- name: CountLiveDataplanes :one
-- The machines of one owner, or the workspace's own when owner_id is null.
SELECT count(*) FROM dataplanes
WHERE workspace_id = @workspace_id AND revoked_at IS NULL AND owner_id IS NOT DISTINCT FROM sqlc.narg(owner_id)::text
  AND (last_seen_at >= @seen_since OR (last_seen_at IS NULL AND created_at >= @joined_since));

-- name: InsertDataplane :exec
INSERT INTO dataplanes (id, workspace_id, join_token_id, name, key_hash, key_prefix, version, backend, created_at, owner_id)
VALUES (@id, @workspace_id, @join_token_id, @name, @key_hash, @key_prefix, @version, @backend, @created_at, sqlc.narg(owner_id));

-- name: ListDataplanes :many
SELECT id, workspace_id, join_token_id, name, version, backend, created_at, last_seen_at, revoked_at, roles, harnesses,
  memory_total_bytes, memory_available_bytes, default_memory_bytes, cpus, capacity_at, owner_id
FROM dataplanes WHERE workspace_id = $1 AND revoked_at IS NULL ORDER BY created_at, id;

-- name: DataplaneByID :one
SELECT id, workspace_id, join_token_id, name, version, backend, created_at, last_seen_at, revoked_at, roles, harnesses,
  memory_total_bytes, memory_available_bytes, default_memory_bytes, cpus, capacity_at, owner_id
FROM dataplanes WHERE workspace_id = @workspace_id AND id = @id;

-- name: LockedDataplaneByID :one
SELECT id, workspace_id, join_token_id, name, version, backend, created_at, last_seen_at, revoked_at, roles, harnesses,
  memory_total_bytes, memory_available_bytes, default_memory_bytes, cpus, capacity_at, owner_id
FROM dataplanes WHERE workspace_id = @workspace_id AND id = @id
FOR SHARE;

-- name: DataplanesNamed :many
SELECT id FROM dataplanes
WHERE workspace_id = @workspace_id AND name = @name AND revoked_at IS NULL ORDER BY created_at, id;

-- name: DataplaneByKeyHash :one
SELECT id, workspace_id, join_token_id, name, version, backend, created_at, last_seen_at, revoked_at, roles, harnesses,
  memory_total_bytes, memory_available_bytes, default_memory_bytes, cpus, capacity_at, owner_id
FROM dataplanes WHERE key_hash = $1;

-- name: RevokeDataplane :execrows
UPDATE dataplanes SET revoked_at = COALESCE(revoked_at, @now)
WHERE workspace_id = @workspace_id AND id = @id;

-- name: SeenDataplane :execrows
UPDATE dataplanes SET name = @name, version = @version, backend = @backend, roles = @roles, harnesses = @harnesses, last_seen_at = @now::timestamptz,
  memory_total_bytes = sqlc.narg(memory_total_bytes), memory_available_bytes = sqlc.narg(memory_available_bytes),
  default_memory_bytes = sqlc.narg(default_memory_bytes), cpus = sqlc.narg(cpus),
  capacity_at = CASE WHEN sqlc.narg(memory_total_bytes)::bigint IS NULL THEN NULL ELSE @now::timestamptz END
WHERE workspace_id = @workspace_id AND id = @id AND revoked_at IS NULL;

-- name: TouchDataplane :execrows
UPDATE dataplanes SET last_seen_at = @now
WHERE workspace_id = @workspace_id AND id = @id AND revoked_at IS NULL;

-- name: TouchDataplaneCapacity :execrows
UPDATE dataplanes SET last_seen_at = @now, memory_total_bytes = @memory_total_bytes,
  memory_available_bytes = @memory_available_bytes, default_memory_bytes = @default_memory_bytes,
  cpus = sqlc.narg(cpus), capacity_at = @now
WHERE workspace_id = @workspace_id AND id = @id AND revoked_at IS NULL;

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
