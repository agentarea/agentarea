-- name: InsertArtifactEvent :exec
INSERT INTO artifact_events (id, created_at, updated_at, workspace_id, created_by, path, action, actor_type, agent_id, task_id, reason, previous_path)
VALUES (@id, @now, @now, @workspace_id, @created_by, @path, @action, @actor_type, @agent_id, @task_id, @reason, @previous_path);

-- name: ArtifactHistory :many
SELECT action, actor_type, created_by, agent_id, task_id, created_at, reason, previous_path
FROM artifact_events
WHERE workspace_id = @workspace_id AND path = @path
ORDER BY created_at DESC;

-- name: ArtifactPathOfVersion :one
SELECT path FROM artifact_events
WHERE workspace_id = @workspace_id AND previous_path = @previous_path
ORDER BY created_at DESC
LIMIT 1;

-- name: ForgetArtifactVersion :exec
UPDATE artifact_events SET previous_path = NULL, updated_at = @now
WHERE workspace_id = @workspace_id AND previous_path = @previous_path;

-- name: RenameArtifactEvents :exec
UPDATE artifact_events SET path = @destination, updated_at = @now
WHERE workspace_id = @workspace_id AND path = @source;

-- name: LockArtifactPath :exec
SELECT pg_advisory_xact_lock(hashtext(@workspace_id::text), hashtext(@path::text));

-- name: LatestArtifactChanges :many
SELECT p.prefix::text AS prefix, max(e.created_at)::timestamp AS changed_at
FROM unnest(@prefixes::text[]) AS p(prefix)
JOIN artifact_events e ON e.workspace_id = @workspace_id AND starts_with(e.path, p.prefix)
GROUP BY p.prefix;
