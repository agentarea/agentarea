-- name: ListPins :many
SELECT kind, ref FROM sidebar_pins
WHERE workspace_id = @workspace_id AND user_id = @user_id
ORDER BY position;

-- name: DeletePins :exec
DELETE FROM sidebar_pins WHERE workspace_id = @workspace_id AND user_id = @user_id;

-- name: InsertPin :exec
INSERT INTO sidebar_pins (workspace_id, user_id, kind, ref, position, created_at)
VALUES (@workspace_id, @user_id, @kind, @ref, @position, @now);
