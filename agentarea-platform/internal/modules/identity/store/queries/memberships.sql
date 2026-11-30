-- name: MembershipExists :one
SELECT EXISTS (SELECT 1 FROM workspace_memberships WHERE workspace_id = @workspace_id AND user_id = @user_id)::bool;

-- name: InsertMembership :exec
INSERT INTO workspace_memberships (id, created_at, updated_at, workspace_id, user_id, invitation_id)
VALUES (@id, @now, @now, @workspace_id, @user_id, @invitation_id);

-- name: ListMemberships :many
SELECT user_id, created_at, invitation_id FROM workspace_memberships
WHERE workspace_id = @workspace_id ORDER BY created_at;

-- name: MembershipUserIDs :many
SELECT user_id FROM workspace_memberships WHERE workspace_id = @workspace_id;

-- name: DeleteMembership :exec
DELETE FROM workspace_memberships WHERE workspace_id = @workspace_id AND user_id = @user_id;

-- name: RecordRemoval :exec
INSERT INTO workspace_member_removals (workspace_id, user_id, event_id, removed_at)
VALUES (@workspace_id, @user_id, @event_id, @removed_at)
ON CONFLICT ON CONSTRAINT pk_workspace_member_removals
DO UPDATE SET event_id = EXCLUDED.event_id, removed_at = EXCLUDED.removed_at;

-- name: LatestRemoval :one
SELECT event_id FROM workspace_member_removals WHERE workspace_id = @workspace_id AND user_id = @user_id;

-- name: KnownUserIDs :many
SELECT m.user_id FROM workspace_memberships m WHERE m.workspace_id = @workspace_id AND m.user_id = ANY(@ids::text[])
UNION
SELECT r.user_id FROM workspace_member_removals r WHERE r.workspace_id = @workspace_id AND r.user_id = ANY(@ids::text[])
UNION
SELECT i.invited_by FROM workspace_invitations i WHERE i.workspace_id = @workspace_id AND i.invited_by = ANY(@ids::text[])
UNION
SELECT i.accepted_by_user_id::text FROM workspace_invitations i WHERE i.workspace_id = @workspace_id AND i.accepted_by_user_id = ANY(@ids::text[]);
