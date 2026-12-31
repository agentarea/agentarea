-- name: WorkspaceSlugTaken :one
SELECT EXISTS (SELECT 1 FROM workspaces WHERE slug = @slug)::bool;

-- name: InsertWorkspace :one
INSERT INTO workspaces (id, slug, name, owner_user_id)
VALUES (@id, @slug, @name, @owner_user_id)
RETURNING id, slug, name, owner_user_id, logo_key, archived_at;

-- name: OwnedWorkspaceIDs :many
SELECT id FROM workspaces WHERE owner_user_id = @owner_user_id ORDER BY created_at;

-- name: GetWorkspace :one
SELECT id, slug, name, owner_user_id, logo_key, archived_at FROM workspaces WHERE id = @id;

-- name: WorkspaceByRef :one
SELECT id, slug, name, owner_user_id, logo_key, archived_at FROM workspaces
WHERE id = @ref::text OR slug = @ref::text
ORDER BY (id = @ref::text) DESC LIMIT 1;

-- name: SetWorkspaceArchived :execrows
UPDATE workspaces SET archived_at = sqlc.narg('archived_at'), archived_by = sqlc.narg('archived_by'), updated_at = @now
WHERE id = @id AND (archived_at IS NULL) = (sqlc.narg('archived_at')::timestamptz IS NOT NULL);

-- name: ListWorkspacesForUser :many
SELECT id, slug, name, owner_user_id, logo_key, archived_at FROM workspaces
WHERE owner_user_id = @user_id OR id = ANY(@member_ids::text[])
ORDER BY created_at;

-- name: SetWorkspaceLogo :exec
UPDATE workspaces SET logo_key = @logo_key, updated_at = @now WHERE id = @id;

-- name: JoinedWorkspaceOwners :many
SELECT w.id, w.owner_user_id FROM workspaces w
WHERE EXISTS (SELECT 1 FROM workspace_invitations i WHERE i.workspace_id = w.id AND i.accepted_by_user_id IS NOT NULL)
ORDER BY w.id;
