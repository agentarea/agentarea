-- name: InsertBlockedUser :exec
INSERT INTO blocked_users (user_id, reason, blocked_at) VALUES (@user_id, @reason, @now)
ON CONFLICT (user_id) DO NOTHING;

-- name: DeleteBlockedUser :execrows
DELETE FROM blocked_users WHERE user_id = @user_id;

-- name: WorkspaceIDsOf :many
SELECT id FROM workspaces WHERE owner_user_id = @user_id
UNION
SELECT workspace_id FROM workspace_memberships WHERE user_id = @user_id
ORDER BY 1;
