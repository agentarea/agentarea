-- A connection's tool has one name, conn:<connection>:<tool> (ADR-0071). 00025 renamed the stored
-- names, but a run started before it kept its policy in workflow state and could still write the
-- per-kind names (mcp:…, openapi:…) afterwards, into an approval it asked for or a snapshot it
-- reloaded. The platform stops reading those names, so this renames what is left, as 00025 did.
-- Running it again changes nothing: every statement matches only a per-kind name.

-- +goose Up
UPDATE public.policies
SET target = regexp_replace(target, '^tool:(mcp|openapi):', 'tool:conn:')
WHERE target ~ '^tool:(mcp|openapi):';

UPDATE public.tool_call_approvals
SET policy_name = regexp_replace(policy_name, '^(tool:)?(mcp|openapi):', '\1conn:')
WHERE status IN ('pending', 'approved') AND policy_name ~ '^(tool:)?(mcp|openapi):';

-- A run still going: the tool names of its governance_snapshot policies, every key kept in its
-- place and every other value's text as it was (the column is json).
-- +goose StatementBegin
CREATE FUNCTION pg_temp.snapshot_policies_27(s json) RETURNS json
LANGUAGE sql STABLE AS $$
    SELECT json_object_agg(k, CASE WHEN k IN ('effective_policy', 'requested_policy')
        THEN regexp_replace(v::text, '(^|[^\\])"(tool:)?(mcp|openapi):', '\1"\2conn:', 'g')::json ELSE v END ORDER BY i)
    FROM json_each(s) WITH ORDINALITY AS l(k, v, i)
$$;
-- +goose StatementEnd

UPDATE public.tasks t
SET task_metadata = (
    SELECT json_object_agg(k, CASE WHEN k = 'governance_snapshot' THEN pg_temp.snapshot_policies_27(v) ELSE v END ORDER BY i)
    FROM json_each(t.task_metadata) WITH ORDINALITY AS l(k, v, i))
WHERE t.status NOT IN ('completed', 'failed', 'cancelled', 'canceled', 'terminated')
  AND json_typeof(t.task_metadata) = 'object'
  AND json_typeof(t.task_metadata->'governance_snapshot') = 'object'
  AND (t.task_metadata->'governance_snapshot')::text ~ '"(tool:)?(mcp|openapi):';

-- The helper lives for the session, which goose may reuse for a later migration.
DROP FUNCTION pg_temp.snapshot_policies_27(json);

-- +goose Down
-- Nothing to give back: conn: is the only name the platform reads, and a name renamed here
-- cannot be told from one 00025 renamed. 00025's Down maps both back to the per-kind names.
SELECT 1;
