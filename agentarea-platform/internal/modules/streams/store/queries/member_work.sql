-- name: CountMemberTriggers :one
SELECT count(*)::bigint FROM triggers
WHERE workspace_id = @workspace_id AND created_by = @created_by AND is_active;

-- name: CountMemberSources :one
SELECT count(*)::bigint FROM stream_sources
WHERE workspace_id = @workspace_id AND created_by = @created_by AND stopped_at IS NULL;

-- name: KeepMemberTriggers :execrows
UPDATE triggers SET kept_by = @kept_by, kept_at = @at
WHERE workspace_id = @workspace_id AND created_by = @created_by AND kept_at IS NULL;

-- name: UnkeepMemberTriggers :execrows
UPDATE triggers SET kept_by = NULL, kept_at = NULL
WHERE workspace_id = @workspace_id AND created_by = @created_by AND kept_at IS NOT NULL;

-- name: MemberTriggersToPark :many
SELECT * FROM triggers
WHERE workspace_id = @workspace_id AND created_by = @created_by
  AND (is_active OR needs_new_owner_at IS NULL)
ORDER BY created_at, id;

-- name: StopMemberSources :execrows
UPDATE stream_sources SET stopped_at = @at
WHERE workspace_id = @workspace_id AND created_by = @created_by AND stopped_at IS NULL;
