-- name: InsertAppVersion :one
INSERT INTO app_versions (instance_id, version, workspace_id, files, note, published_by, author_id, created_at, live)
VALUES (@instance_id, (SELECT COALESCE(max(v.version), 0) + 1 FROM app_versions v WHERE v.instance_id = @instance_id),
        @workspace_id, @files, @note, @published_by, @author_id, @now, true)
RETURNING version;

-- name: RetireAppVersion :exec
UPDATE app_versions SET live = false WHERE instance_id = @instance_id AND workspace_id = @workspace_id AND live;

-- name: UseAppVersion :execrows
UPDATE app_versions SET live = true WHERE instance_id = @instance_id AND workspace_id = @workspace_id AND version = @version;

-- name: LiveAppVersion :one
SELECT version, files, note, author_id FROM app_versions
WHERE instance_id = @instance_id AND workspace_id = @workspace_id AND live;

-- name: ListAppVersions :many
SELECT version, note, published_by, created_at, live FROM app_versions
WHERE instance_id = @instance_id AND workspace_id = @workspace_id
ORDER BY version DESC;
