-- name: LoadInstance :one
SELECT c.id::text AS connection_id, COALESCE(r.task_id, '')::text AS task_id, c.name, i.transport, i.json_spec, i.server_spec_id, c.workspace_id, c.auth_config_id, c.managed_by,
  i.run_on, i.dataplane_id AS machine_id, r.dataplane_id, COALESCE(r.state, '')::text AS lifecycle_state
FROM connections c JOIN mcp_server_instances i ON i.id = c.id
LEFT JOIN mcp_runtime_instances r ON r.instance_id = @instance_id
WHERE c.id = COALESCE((SELECT connection_id FROM mcp_runtime_instances WHERE instance_id = @instance_id), @instance_id);

-- name: EnsureCopy :exec
INSERT INTO mcp_runtime_instances (instance_id, connection_id, task_id, generation, state, last_used_at, updated_at)
VALUES (@instance_id, @connection_id, @task_id::text, 0, 'dormant', now(), now())
ON CONFLICT (instance_id) DO NOTHING;

-- name: CopiesOfConnection :many
SELECT instance_id FROM mcp_runtime_instances WHERE connection_id = $1;

-- name: CopiesOfTask :many
SELECT r.instance_id FROM mcp_runtime_instances r JOIN connections c ON c.id = r.connection_id
WHERE r.task_id = @task_id::text AND c.workspace_id = @workspace_id;

-- name: DeleteOldDormantCopies :exec
DELETE FROM mcp_runtime_instances
WHERE connection_id IS NOT NULL AND state = 'dormant' AND updated_at < now() - make_interval(secs => @copy_seconds::float8);

-- name: DeleteDormantCopy :exec
DELETE FROM mcp_runtime_instances WHERE instance_id = $1 AND connection_id IS NOT NULL AND state = 'dormant';

-- name: MarkStarting :execrows
INSERT INTO mcp_runtime_instances (instance_id, generation, state, last_used_at, updated_at)
VALUES ($1, 1, 'starting', now(), now())
ON CONFLICT (instance_id) DO UPDATE
SET generation = mcp_runtime_instances.generation + 1, state = 'starting', last_error = NULL, updated_at = now()
WHERE mcp_runtime_instances.state NOT IN ('ready', 'starting');

-- name: StateForUpdate :one
SELECT state FROM mcp_runtime_instances WHERE instance_id = $1 FOR UPDATE;

-- name: SetReady :execrows
UPDATE mcp_runtime_instances SET state = 'ready', last_used_at = now(), last_error = NULL, updated_at = now()
WHERE instance_id = $1;

-- name: BeginLease :exec
INSERT INTO mcp_runtime_request_leases (request_id, instance_id, expires_at)
VALUES (@request_id, @instance_id, now() + make_interval(secs => @ttl_seconds::float8));

-- name: HeartbeatLease :execrows
UPDATE mcp_runtime_request_leases SET expires_at = now() + make_interval(secs => @ttl_seconds::float8)
WHERE request_id = @request_id;

-- name: FinishLease :execrows
DELETE FROM mcp_runtime_request_leases WHERE request_id = $1 AND instance_id = $2;

-- name: TouchUsed :exec
UPDATE mcp_runtime_instances SET last_used_at = now(), updated_at = now() WHERE instance_id = $1;

-- name: DeleteExpiredLeases :exec
DELETE FROM mcp_runtime_request_leases WHERE expires_at <= now();

-- name: IdleCandidates :many
SELECT r.instance_id
FROM mcp_runtime_instances r
JOIN mcp_server_instances i ON i.id = COALESCE(r.connection_id, r.instance_id)
WHERE ((r.state = 'ready' AND r.last_used_at < now() - make_interval(secs => CASE WHEN r.connection_id IS NULL THEN @idle_seconds::float8 ELSE @copy_seconds::float8 END))
    OR (r.state IN ('starting', 'failed') AND r.updated_at < now() - make_interval(secs => CASE WHEN r.connection_id IS NULL THEN @idle_seconds::float8 ELSE @copy_seconds::float8 END)))
  AND i.transport IN ('docker', 'command')
  AND (@idle_seconds::float8 > 0 OR r.connection_id IS NOT NULL)
  AND NOT EXISTS (SELECT 1 FROM mcp_runtime_request_leases l WHERE l.instance_id = r.instance_id AND l.expires_at > now());

-- name: IdleEligible :one
SELECT EXISTS (
  SELECT 1 FROM mcp_runtime_instances r
  WHERE r.instance_id = @instance_id
    AND ((r.state = 'ready' AND r.last_used_at < now() - make_interval(secs => CASE WHEN r.connection_id IS NULL THEN @idle_seconds::float8 ELSE @copy_seconds::float8 END))
      OR (r.state IN ('starting', 'failed') AND r.updated_at < now() - make_interval(secs => CASE WHEN r.connection_id IS NULL THEN @idle_seconds::float8 ELSE @copy_seconds::float8 END)))
    AND NOT EXISTS (SELECT 1 FROM mcp_runtime_request_leases l WHERE l.instance_id = r.instance_id AND l.expires_at > now())
);

-- name: InstanceState :one
SELECT state FROM mcp_runtime_instances WHERE instance_id = $1;

-- name: LiveLeaseExists :one
SELECT EXISTS (SELECT 1 FROM mcp_runtime_request_leases WHERE instance_id = $1 AND expires_at > now());

-- name: BeginRetirement :exec
INSERT INTO mcp_runtime_instances (instance_id, generation, state, last_used_at, updated_at)
VALUES ($1, 1, 'reaping', now(), now())
ON CONFLICT (instance_id) DO UPDATE SET state = 'reaping', updated_at = now();

-- name: SetState :exec
UPDATE mcp_runtime_instances SET state = @state, last_error = NULLIF(@last_error::text, ''), updated_at = now()
WHERE instance_id = @instance_id;

-- name: LifecycleRow :one
SELECT c.id AS connection_id, c.workspace_id, r.generation, r.state, r.updated_at, r.dataplane_id
FROM mcp_runtime_instances r
JOIN connections c ON c.id = COALESCE(r.connection_id, r.instance_id)
WHERE r.instance_id = $1;

-- name: CountByState :many
SELECT state, count(*)::bigint AS n FROM mcp_runtime_instances GROUP BY state;

-- name: BindDataplane :execrows
INSERT INTO mcp_runtime_instances (instance_id, connection_id, task_id, generation, state, last_used_at, updated_at, dataplane_id, memory_bytes)
SELECT @instance_id, c.connection_id, c.task_id, 0, 'dormant', now(), now(), @dataplane_id, NULLIF(@memory_bytes::bigint, 0)
FROM (SELECT r.connection_id, r.task_id FROM mcp_runtime_instances r WHERE r.instance_id = @instance_id
  UNION ALL
  SELECT NULL, NULL FROM mcp_server_instances i WHERE i.id = @instance_id
    AND NOT EXISTS (SELECT 1 FROM mcp_runtime_instances x WHERE x.instance_id = @instance_id)) c
ON CONFLICT (instance_id) DO UPDATE SET dataplane_id = EXCLUDED.dataplane_id, memory_bytes = EXCLUDED.memory_bytes;

-- name: UnbindDataplane :exec
UPDATE mcp_runtime_instances SET dataplane_id = NULL, memory_bytes = NULL WHERE instance_id = $1;

-- name: ReleaseMemory :exec
UPDATE mcp_runtime_instances SET memory_bytes = 0 WHERE instance_id = $1 AND dataplane_id IS NOT NULL;

-- name: Committed :many
SELECT dataplane_id, COALESCE(SUM(memory_bytes), 0)::bigint AS bytes, COUNT(*) FILTER (WHERE memory_bytes IS NULL)::bigint AS unsized
FROM mcp_runtime_instances WHERE dataplane_id = ANY(@ids::uuid[]) GROUP BY dataplane_id;

-- name: BoundTo :many
SELECT instance_id FROM mcp_runtime_instances WHERE dataplane_id = $1;

-- name: InstancesOfWorkspace :many
SELECT c.id FROM connections c WHERE c.id = ANY(@ids::uuid[]) AND c.workspace_id = @workspace_id
UNION ALL
SELECT r.instance_id FROM mcp_runtime_instances r JOIN connections o ON o.id = r.connection_id
WHERE r.instance_id = ANY(@ids::uuid[]) AND o.workspace_id = @workspace_id;

-- name: KeepsFiles :one
SELECT (connection_id IS NULL)::boolean AS keeps FROM mcp_runtime_instances WHERE instance_id = $1;

-- name: StateRevision :one
SELECT COALESCE(state_revision::text, '')::text FROM mcp_runtime_instances WHERE instance_id = $1;

-- name: ForgetCopyRevisions :exec
UPDATE mcp_runtime_instances SET state_revision = NULL WHERE connection_id = $1;

-- name: SetStateRevision :exec
UPDATE mcp_runtime_instances SET state_revision = sqlc.narg(revision) WHERE instance_id = @instance_id;

-- name: ReserveKeptFiles :exec
INSERT INTO mcp_kept_files (id, connection_id, workspace_id, dataplane_id, code, expires_at)
VALUES (@id, @connection_id, @workspace_id, sqlc.narg(dataplane_id), NULLIF(@code::text, ''), now() + make_interval(secs => @ttl_seconds::float8));

-- name: ActivateKeptFiles :execrows
UPDATE mcp_kept_files SET active = true, expires_at = now() + make_interval(secs => @ttl_seconds::float8)
WHERE id = @id AND expires_at > now();

-- name: DropKeptFiles :many
UPDATE mcp_kept_files SET active = false, expires_at = now() WHERE connection_id = $1 AND active RETURNING id;

-- name: DropKeptFilesOf :many
UPDATE mcp_kept_files SET active = false, expires_at = now()
WHERE connection_id = @connection_id AND active
  AND ((dataplane_id = @dataplane_id::uuid AND code = @code::text)
    OR (code IS NULL AND (dataplane_id IS NULL OR dataplane_id = @dataplane_id::uuid))) RETURNING id;

-- name: DropKeptFilesByID :many
UPDATE mcp_kept_files SET active = false, expires_at = now() WHERE id = ANY(@ids::uuid[]) AND active RETURNING id;

-- name: KeptFilesOf :many
SELECT id, dataplane_id, COALESCE(code, '')::text AS code FROM mcp_kept_files WHERE connection_id = $1 AND active AND expires_at > now();

-- name: ClaimKeptFiles :one
UPDATE mcp_kept_files SET dataplane_id = @dataplane_id::uuid, code = @code::text, expires_at = now() + make_interval(secs => @ttl_seconds::float8)
WHERE id = (SELECT k.id FROM mcp_kept_files k
    WHERE k.connection_id = @connection_id AND k.active AND k.expires_at > now()
      AND (k.dataplane_id = @dataplane_id::uuid OR k.dataplane_id IS NULL) AND (k.code = @code::text OR k.code IS NULL)
    ORDER BY k.dataplane_id NULLS LAST, k.code NULLS LAST LIMIT 1)
  AND active AND expires_at > now()
  AND (dataplane_id = @dataplane_id::uuid OR dataplane_id IS NULL) AND (code = @code::text OR code IS NULL)
RETURNING id;

-- name: ExpiredKeptFiles :many
SELECT k.id, k.workspace_id FROM mcp_kept_files k
WHERE k.expires_at <= now() OR NOT EXISTS (SELECT 1 FROM mcp_server_instances i WHERE i.id = k.connection_id)
ORDER BY random() LIMIT 100;

-- name: DeleteKeptFiles :exec
DELETE FROM mcp_kept_files WHERE id = $1;

-- name: Placement :one
SELECT run_on, dataplane_id FROM mcp_server_instances WHERE id = $1;
