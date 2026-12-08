-- name: AdmittingFolderLink :one
SELECT id, workspace_id, project_id, token, role, app_role, email_domain, created_by, created_at, revoked_at
FROM folder_links
WHERE workspace_id = @workspace_id AND project_id = @project_id AND revoked_at IS NULL;

-- name: FolderLinkByToken :one
SELECT id, workspace_id, project_id, token, role, app_role, email_domain, created_by, created_at, revoked_at
FROM folder_links
WHERE token = @token;

-- name: InsertFolderLink :one
INSERT INTO folder_links (id, workspace_id, project_id, token, role, app_role, email_domain, created_by, created_at)
VALUES (@id, @workspace_id, @project_id, @token, @role, @app_role, @email_domain, @created_by, @now)
RETURNING id, workspace_id, project_id, token, role, app_role, email_domain, created_by, created_at, revoked_at;

-- name: UpdateFolderLink :one
UPDATE folder_links SET role = @role, app_role = @app_role, email_domain = @email_domain
WHERE workspace_id = @workspace_id AND id = @id AND revoked_at IS NULL
RETURNING id, workspace_id, project_id, token, role, app_role, email_domain, created_by, created_at, revoked_at;

-- name: RevokeFolderLink :execrows
UPDATE folder_links SET revoked_at = @now
WHERE workspace_id = @workspace_id AND project_id = @project_id AND revoked_at IS NULL;
