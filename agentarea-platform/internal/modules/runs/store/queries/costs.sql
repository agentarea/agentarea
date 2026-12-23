-- name: InsertCostLine :execrows
INSERT INTO cost_entries (
    id, workspace_id, created_by, event_id, category, task_id, agent_id, subject_type,
    subject_id, subject_name, call_ref, amount, currency, provider_cost_usd, source, evidence,
    occurred_at, payer, vendor_cost, vendor_currency, estimate, correlation_id, causation_id, quantity, unit, client_id
) VALUES (
    @id, @workspace_id, @created_by, @event_id, @category, @task_id, @agent_id, @subject_type,
    sqlc.narg(subject_id), sqlc.narg(subject_name), sqlc.narg(call_ref), sqlc.arg(amount)::text::numeric,
    sqlc.narg(currency), sqlc.narg(provider_cost_usd)::text::numeric, @source, sqlc.arg(evidence)::text::jsonb,
    @occurred_at, @payer, sqlc.narg(vendor_cost)::text::numeric, sqlc.narg(vendor_currency), @estimate,
    sqlc.narg(correlation_id), sqlc.narg(causation_id), sqlc.narg(quantity)::text::numeric, sqlc.narg(unit),
    sqlc.narg(client_id)::uuid
) ON CONFLICT (event_id, category) DO NOTHING;

-- name: SumSpendSince :one
SELECT COALESCE(sum(c.amount), 0)::text AS total FROM cost_entries c
WHERE c.workspace_id = @workspace_id AND c.occurred_at >= @since
  AND NOT EXISTS (SELECT 1 FROM cost_entries n WHERE n.supersedes_id = c.id)
  AND (c.currency = @currency OR c.currency IS NULL)
  AND (sqlc.narg(agent_id)::uuid IS NULL OR c.agent_id = sqlc.narg(agent_id)::uuid)
  AND (sqlc.narg(user_id)::text IS NULL OR c.created_by = sqlc.narg(user_id)::text)
  AND (sqlc.narg(task_id)::uuid IS NULL OR c.task_id = sqlc.narg(task_id)::uuid)
  AND (sqlc.narg(category)::text IS NULL OR c.category = sqlc.narg(category)::text)
  AND (sqlc.narg(connection_id)::text IS NULL OR (c.subject_type = 'tool' AND c.subject_id = sqlc.narg(connection_id)::text))
  AND (sqlc.narg(tool)::text IS NULL OR c.subject_name = sqlc.narg(tool)::text)
  AND (sqlc.narg(model)::text IS NULL OR (c.subject_type = 'model_instance' AND COALESCE(c.evidence->>'model', c.subject_name) = sqlc.narg(model)::text))
  AND (sqlc.narg(client_id)::uuid IS NULL OR c.client_id = sqlc.narg(client_id)::uuid);

-- name: TaskCostLines :many
WITH RECURSIVE tree AS (
    SELECT t.id, t.id AS branch, 0 AS depth FROM tasks t
    WHERE t.id = @task_id AND t.workspace_id = @workspace_id
  UNION ALL
    SELECT k.id, CASE WHEN tree.depth = 0 THEN k.id ELSE tree.branch END, tree.depth + 1
    FROM tasks k JOIN tree ON k.parent_task_id = tree.id
    WHERE k.workspace_id = @workspace_id AND tree.depth < 32
)
SELECT tree.branch::text AS branch,
       (CASE e.subject_type WHEN 'model_instance' THEN 'model' WHEN 'tool' THEN 'tool' ELSE e.category END)::text AS kind,
       COALESCE(NULLIF(e.evidence->>'model', ''), NULLIF(e.subject_name, ''), e.category)::text AS name,
       e.payer::text AS payer,
       COALESCE(max(e.subject_id), '')::text AS subject_id,
       count(*)::bigint AS calls,
       COALESCE(sum(CASE WHEN jsonb_typeof(e.evidence->'total_tokens') = 'number'
                         THEN (e.evidence->>'total_tokens')::numeric END), 0)::bigint AS tokens,
       sum(e.amount)::text AS amount
FROM tree
JOIN cost_entries e ON e.task_id = tree.id AND e.workspace_id = @workspace_id
WHERE NOT EXISTS (SELECT 1 FROM cost_entries n WHERE n.supersedes_id = e.id)
  AND (e.currency = @currency OR e.currency IS NULL)
GROUP BY 1, 2, 3, 4
ORDER BY 1, sum(e.amount) DESC;

-- name: TaskChildren :many
SELECT t.id::text AS id, t.agent_id::text AS agent_id, t.status::text AS status
FROM tasks t
WHERE t.parent_task_id = @task_id AND t.workspace_id = @workspace_id
ORDER BY t.created_at;

-- name: TaskToolCalls :many
WITH RECURSIVE tree AS (
    SELECT t.id, t.id AS branch, 0 AS depth FROM tasks t
    WHERE t.id = @task_id AND t.workspace_id = @workspace_id
  UNION ALL
    SELECT k.id, CASE WHEN tree.depth = 0 THEN k.id ELSE tree.branch END, tree.depth + 1
    FROM tasks k JOIN tree ON k.parent_task_id = tree.id
    WHERE k.workspace_id = @workspace_id AND tree.depth < 32
)
SELECT tree.branch::text AS branch,
       COALESCE(ev.meta->>'tool_name', '')::text AS tool,
       COALESCE(ev.meta->>'server_name', '')::text AS server,
       COALESCE(ev.meta->>'server_instance_id', '')::text AS connection_id,
       count(*)::bigint AS calls,
       count(*) FILTER (WHERE ev.meta->>'success' = 'false')::bigint AS failed
FROM tree
JOIN task_conversation_entries ev ON ev.task_id = tree.id AND ev.workspace_id = @workspace_id
WHERE ev.kind = 'event' AND ev.name = 'tool.result'
GROUP BY 1, 2, 3, 4
ORDER BY 1, count(*) DESC;
