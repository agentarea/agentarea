-- name: AllAgentsForGraph :many
SELECT id, workspace_id, tools FROM agents ORDER BY id;
