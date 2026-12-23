-- name: CountMemberTriggers :one
SELECT count(*)::bigint FROM triggers
WHERE workspace_id = @workspace_id AND created_by = @created_by AND is_active;

-- name: CountMemberSources :one
SELECT count(*)::bigint FROM stream_sources
WHERE workspace_id = @workspace_id AND created_by = @created_by AND stopped_at IS NULL;

-- name: KeepMemberTriggers :execrows
UPDATE triggers SET kept_by = @kept_by, kept_at = @at
WHERE workspace_id = @workspace_id AND created_by = @created_by AND kept_at IS NULL
  AND created_at <= @before::timestamp;

-- name: UnkeepMemberTriggers :execrows
UPDATE triggers SET kept_by = NULL, kept_at = NULL
WHERE workspace_id = @workspace_id AND created_by = @created_by AND kept_at IS NOT NULL
  AND created_at <= @before::timestamp;

-- name: MemberTriggersToPark :many
SELECT * FROM triggers
WHERE workspace_id = @workspace_id AND created_by = @created_by
  AND (is_active OR needs_new_owner_at IS NULL)
  AND created_at <= @before::timestamp
ORDER BY created_at, id;

-- name: StopMemberSources :execrows
UPDATE stream_sources SET stopped_at = @at
WHERE workspace_id = @workspace_id AND created_by = @created_by AND stopped_at IS NULL
  AND created_at <= @before::timestamp;

-- Processors, forwards and outside deliveries act for whoever set them up, as sources do; a
-- trigger's own subscription stops with its trigger.
-- name: PauseMemberSubscriptions :many
UPDATE stream_subscriptions SET status = 'paused', updated_at = @now
WHERE workspace_id = @workspace_id AND created_by = @created_by AND status = 'active'
  AND kind IN ('processor', 'forward', 'external') AND created_at <= @before::timestamp
RETURNING stream_id;

-- A trigger whose creator is gone is handed to whoever switches it on again: its creator,
-- its subscription's principal, its kept mark.
-- name: TakeOverTrigger :execrows
UPDATE triggers SET created_by = @created_by, kept_by = NULL, kept_at = NULL, updated_at = @now
WHERE workspace_id = @workspace_id AND id = @id;

-- name: TakeOverTriggerSubscription :execrows
UPDATE stream_subscriptions SET created_by = @created_by
WHERE workspace_id = @workspace_id AND trigger_id = @trigger_id AND kind = 'trigger';

-- name: ResumeSource :one
UPDATE stream_sources SET stopped_at = NULL, created_by = @created_by, updated_at = @now
WHERE workspace_id = @workspace_id AND stream_id = @stream_id AND id = @id
RETURNING *;
