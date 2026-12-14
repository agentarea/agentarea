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

-- The platform toolsets follow. agentarea/openapi_connections is gone and
-- agentarea/mcp_servers kept only its spec tools: both kinds of connection are
-- managed by agentarea/connections, whose methods are openapi_connections' own
-- and mcp_servers' instance ones (delete_instance is delete, verify is
-- discover_tools). An agent or a client that carried either toolset carries
-- agentarea/connections instead of openapi_connections and beside mcp_servers,
-- unless it already has it. A method stays off only where every toolset it
-- came from had it off. Running this again changes nothing: no
-- openapi_connections is left, and mcp_servers is next to connections.

-- +goose StatementBegin
CREATE FUNCTION pg_temp.off_27(toolset text, disabled jsonb) RETURNS text[]
LANGUAGE sql IMMUTABLE AS $$
    SELECT coalesce(array_agg(CASE WHEN toolset = 'mcp_servers' THEN
        CASE m WHEN 'delete_instance' THEN 'delete' WHEN 'verify' THEN 'discover_tools' ELSE m END ELSE m END), '{}')
    FROM jsonb_array_elements_text(CASE WHEN jsonb_typeof(disabled) = 'array' THEN disabled ELSE '[]' END) AS l(m)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pg_temp.agent_tools_27(t jsonb) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    WITH l AS (
        SELECT e, i::numeric AS i, coalesce(e->>'type' = 'code', false) AS code, coalesce(regexp_replace(e->>'name', '^agentarea/', ''), '') AS ts
        FROM jsonb_array_elements(t) WITH ORDINALITY AS x(e, i)
    ), src AS (
        SELECT * FROM l WHERE code AND ts IN ('openapi_connections', 'mcp_servers')
    ), off AS (
        SELECT coalesce(jsonb_agg(m ORDER BY m), '[]') AS d
        FROM unnest(ARRAY['create', 'delete', 'discover_tools', 'get', 'list', 'update']) AS m
        WHERE NOT EXISTS (SELECT 1 FROM src WHERE NOT m = ANY (pg_temp.off_27(src.ts, src.e->'settings'->'disabled_methods')))
    ), added AS (
        SELECT jsonb_build_object('type', 'code', 'name', 'agentarea/connections')
            || CASE WHEN off.d = '[]' THEN '{}' ELSE jsonb_build_object('settings', jsonb_build_object('disabled_methods', off.d)) END AS e,
            (SELECT min(i) FROM src) + 0.5 AS i
        FROM off
        WHERE EXISTS (SELECT 1 FROM src) AND NOT EXISTS (SELECT 1 FROM l WHERE code AND ts = 'connections')
    )
    SELECT coalesce(jsonb_agg(e ORDER BY i), '[]')
    FROM (SELECT e, i FROM l WHERE NOT (code AND ts = 'openapi_connections') UNION ALL SELECT e, i FROM added) u
$$;
-- +goose StatementEnd

UPDATE public.agents a
SET tools = pg_temp.agent_tools_27(a.tools::jsonb)::json
WHERE json_typeof(a.tools) = 'array' AND pg_temp.agent_tools_27(a.tools::jsonb) <> a.tools::jsonb;

INSERT INTO public.client_platform_toolsets (client_id, toolset, disabled_methods)
SELECT s.client_id, 'agentarea/connections', CASE WHEN d.d = '[]' THEN NULL ELSE d.d::json END
FROM (SELECT DISTINCT client_id FROM public.client_platform_toolsets
      WHERE regexp_replace(toolset, '^agentarea/', '') IN ('openapi_connections', 'mcp_servers')) s,
LATERAL (
    SELECT coalesce(jsonb_agg(m ORDER BY m), '[]') AS d
    FROM unnest(ARRAY['create', 'delete', 'discover_tools', 'get', 'list', 'update']) AS m
    WHERE NOT EXISTS (
        SELECT 1 FROM public.client_platform_toolsets c
        WHERE c.client_id = s.client_id AND regexp_replace(c.toolset, '^agentarea/', '') IN ('openapi_connections', 'mcp_servers')
          AND NOT m = ANY (pg_temp.off_27(regexp_replace(c.toolset, '^agentarea/', ''), c.disabled_methods::jsonb)))
) d
WHERE NOT EXISTS (
    SELECT 1 FROM public.client_platform_toolsets c
    WHERE c.client_id = s.client_id AND regexp_replace(c.toolset, '^agentarea/', '') = 'connections');

DELETE FROM public.client_platform_toolsets
WHERE regexp_replace(toolset, '^agentarea/', '') = 'openapi_connections';

-- A rule on one of those tools holds for its connections tool too: one on
-- openapi_connections moves there, one on mcp_servers or an instance tool of
-- it is copied there, so a deny or an approval keeps holding. A copy is made
-- once: an equal rule on the connections tool is not added twice.
-- +goose StatementBegin
CREATE FUNCTION pg_temp.conn_target_27(target text) RETURNS text
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE
        WHEN target ~ '^tool:(agentarea/)?openapi_connections$' THEN regexp_replace(target, 'openapi_connections$', 'connections')
        WHEN target ~ '^tool:openapi_connections_(list|get|create|update|delete|discover_tools|\*)$' THEN 'tool:connections_' || substr(target, length('tool:openapi_connections_') + 1)
        WHEN target ~ '^tool:(agentarea/)?mcp_servers$' THEN regexp_replace(target, 'mcp_servers$', 'connections')
        WHEN target ~ '^tool:mcp_servers_(list|get|create|update|\*)$' THEN 'tool:connections_' || substr(target, length('tool:mcp_servers_') + 1)
        WHEN target = 'tool:mcp_servers_delete_instance' THEN 'tool:connections_delete'
        WHEN target = 'tool:mcp_servers_verify' THEN 'tool:connections_discover_tools'
    END
$$;
-- +goose StatementEnd

INSERT INTO public.policies (id, subject_type, subject_id, target, effect, params, condition, enabled, priority,
    workspace_id, created_by, created_at, updated_at, managed_by)
SELECT gen_random_uuid(), p.subject_type, p.subject_id, pg_temp.conn_target_27(p.target), p.effect, p.params, p.condition,
    p.enabled, p.priority, p.workspace_id, p.created_by, p.created_at, now(), p.managed_by
FROM public.policies p
WHERE p.target ~ '^tool:(agentarea/)?mcp_servers' AND pg_temp.conn_target_27(p.target) IS NOT NULL
  AND NOT EXISTS (
      SELECT 1 FROM public.policies q
      WHERE q.workspace_id = p.workspace_id AND q.subject_type = p.subject_type AND q.subject_id = p.subject_id
        AND q.target = pg_temp.conn_target_27(p.target) AND q.effect = p.effect
        AND q.params = p.params AND q.condition IS NOT DISTINCT FROM p.condition);

UPDATE public.policies
SET target = pg_temp.conn_target_27(target), updated_at = now()
WHERE target ~ '^tool:(agentarea/)?openapi_connections' AND pg_temp.conn_target_27(target) IS NOT NULL;

DROP FUNCTION pg_temp.conn_target_27(text);
DROP FUNCTION pg_temp.agent_tools_27(jsonb);
DROP FUNCTION pg_temp.off_27(text, jsonb);

-- +goose Down
-- Nothing to give back: conn: is the only name the platform reads, and a name renamed here
-- cannot be told from one 00025 renamed. 00025's Down maps both back to the per-kind names.
-- The toolsets stay as they are: the platform no longer has openapi_connections, and a
-- connections entry or rule added here cannot be told from one a person added.
SELECT 1;
