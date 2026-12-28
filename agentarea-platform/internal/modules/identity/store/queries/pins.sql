-- name: ListPins :many
SELECT place, kind, ref FROM sidebar_pins
WHERE workspace_id = @workspace_id AND user_id = @user_id
ORDER BY position;

-- name: DeletePins :exec
DELETE FROM sidebar_pins WHERE workspace_id = @workspace_id AND user_id = @user_id;

-- name: InsertPin :exec
INSERT INTO sidebar_pins (workspace_id, user_id, place, kind, ref, position, created_at)
VALUES (@workspace_id, @user_id, @place, @kind, @ref, @position, @now);

-- name: ListWorkspacePins :many
SELECT place, kind, ref FROM workspace_pins
WHERE workspace_id = @workspace_id
ORDER BY position;

-- name: DeleteWorkspacePins :exec
DELETE FROM workspace_pins WHERE workspace_id = @workspace_id;

-- name: InsertWorkspacePin :exec
INSERT INTO workspace_pins (workspace_id, place, kind, ref, position, created_at)
VALUES (@workspace_id, @place, @kind, @ref, @position, @now);
