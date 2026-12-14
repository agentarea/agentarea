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
--
-- approvers_by_tool is the one map keyed by tool name. Where it has both a per-kind key and the
-- conn: one (mcp:x and conn:x), renaming would give the object one key twice, so those keys are
-- merged into one at the first one's place: the union of their approvers, each once, the keys'
-- lists taken in byte order of the old key (conn: first), as the run's normaliser merges them.
-- A key no other key collides with keeps its value as it was.
-- +goose StatementBegin
CREATE FUNCTION pg_temp.approvers_27(m json) RETURNS json
LANGUAGE sql IMMUTABLE AS $$
    WITH e AS (
        SELECT k, v, i, regexp_replace(k, '^(tool:)?(mcp|openapi):', '\1conn:') AS nk
        FROM json_each(m) WITH ORDINALITY AS l(k, v, i)
    ), g AS (
        SELECT nk, min(i) AS pos, count(*) AS n FROM e GROUP BY nk
    ), w AS (
        SELECT e.nk, x.who, min(x.j + 1000000 * r.rk) AS o
        FROM (SELECT nk, k, v, rank() OVER (PARTITION BY nk ORDER BY k COLLATE "C") AS rk FROM e) r
        JOIN e ON e.nk = r.nk AND e.k = r.k,
        LATERAL json_array_elements_text(CASE WHEN json_typeof(e.v) = 'array' THEN e.v ELSE '[]' END) WITH ORDINALITY AS x(who, j)
        GROUP BY e.nk, x.who
    )
    SELECT coalesce(json_object_agg(g.nk, CASE WHEN g.n = 1 THEN (SELECT e.v FROM e WHERE e.nk = g.nk)
        ELSE coalesce((SELECT json_agg(w.who ORDER BY w.o) FROM w WHERE w.nk = g.nk), '[]') END ORDER BY g.pos), '{}')
    FROM g
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pg_temp.policy_27(p json) RETURNS json
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN json_typeof(p) <> 'object' THEN p ELSE (
        SELECT json_object_agg(k, CASE WHEN k = 'approval' AND json_typeof(v) = 'object' THEN (
            SELECT json_object_agg(ak, CASE WHEN ak = 'approvers_by_tool' AND json_typeof(av) = 'object'
                THEN pg_temp.approvers_27(av) ELSE av END ORDER BY ai)
            FROM json_each(v) WITH ORDINALITY AS a(ak, av, ai)) ELSE v END ORDER BY i)
        FROM json_each(p) WITH ORDINALITY AS l(k, v, i)) END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pg_temp.snapshot_policies_27(s json) RETURNS json
LANGUAGE sql STABLE AS $$
    SELECT json_object_agg(k, CASE WHEN k IN ('effective_policy', 'requested_policy')
        THEN regexp_replace(pg_temp.policy_27(v)::text, '(^|[^\\])"(tool:)?(mcp|openapi):', '\1"\2conn:', 'g')::json ELSE v END ORDER BY i)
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

-- The helpers live for the session, which goose may reuse for a later migration.
DROP FUNCTION pg_temp.snapshot_policies_27(json);
DROP FUNCTION pg_temp.policy_27(json);
DROP FUNCTION pg_temp.approvers_27(json);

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

-- A deny or an approval rule on one of those tools holds for its connections
-- tool too: one on openapi_connections moves there, one on mcp_servers or an
-- instance tool of it is copied there. A copy is made once: an equal rule on
-- the connections tool is not added twice. An allow rule is left on the old
-- name, where it matches nothing: copying it would allow more than was
-- allowed. The migration says how many there are.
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
WHERE p.effect IN ('deny', 'approval') AND p.target ~ '^tool:(agentarea/)?mcp_servers' AND pg_temp.conn_target_27(p.target) IS NOT NULL
  AND NOT EXISTS (
      SELECT 1 FROM public.policies q
      WHERE q.workspace_id = p.workspace_id AND q.subject_type = p.subject_type AND q.subject_id = p.subject_id
        AND q.target = pg_temp.conn_target_27(p.target) AND q.effect = p.effect
        AND q.params = p.params AND q.condition IS NOT DISTINCT FROM p.condition);

UPDATE public.policies
SET target = pg_temp.conn_target_27(target), updated_at = now()
WHERE effect IN ('deny', 'approval') AND target ~ '^tool:(agentarea/)?openapi_connections' AND pg_temp.conn_target_27(target) IS NOT NULL;

-- +goose StatementBegin
DO $$
DECLARE
    n int;
BEGIN
    SELECT count(*) INTO n FROM public.policies
    WHERE effect = 'allow' AND pg_temp.conn_target_27(target) IS NOT NULL;
    IF n > 0 THEN
        RAISE NOTICE '00027: % allow rules on openapi_connections or mcp_servers instance tools are left on their old names and not carried to agentarea/connections',
            n;
    END IF;
END $$;
-- +goose StatementEnd

DROP FUNCTION pg_temp.conn_target_27(text);
DROP FUNCTION pg_temp.agent_tools_27(jsonb);
DROP FUNCTION pg_temp.off_27(text, jsonb);

-- +goose Down
-- Nothing to give back: conn: is the only name the platform reads, and a name renamed here
-- cannot be told from one 00025 renamed. 00025's Down maps both back to the per-kind names.
-- The toolsets stay as they are: the platform no longer has openapi_connections, and a
-- connections entry or rule added here cannot be told from one a person added.
SELECT 1;
