-- name: RecordRunnerHello :execrows
UPDATE clients SET
    models = CASE WHEN sqlc.arg(set_models)::bool THEN sqlc.narg(models)::jsonb ELSE models END,
    default_model = COALESCE(default_model, sqlc.narg(default_model)::text),
    updated_at = @now
WHERE workspace_id = @workspace_id AND id = @id;

-- name: RecordClientPlanUsage :exec
UPDATE clients SET plan_usage = @plan_usage
WHERE workspace_id = @workspace_id AND id = @id AND dataplane_id = @dataplane_id AND kind = @kind
  AND (plan_usage IS NULL OR (plan_usage->>'read_at')::bigint <= sqlc.arg(read_at)::bigint);
