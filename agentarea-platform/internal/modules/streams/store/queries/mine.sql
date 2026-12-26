-- name: SourcesByIDs :many
SELECT * FROM stream_sources WHERE workspace_id = @workspace_id AND id = ANY(@ids::uuid[]);
