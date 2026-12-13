-- An agent names a connection of either kind with one tool type,
-- {"type": "connection", "name": "<connection id>"} (ADR-0071: one entity, one
-- entry). mcp and openapi entries are rewritten: an API connection's entry is
-- named by its openapi_connection_id, a name that is not an id by the one
-- connection of that kind the agent's workspace sees under it, and the allow
-- list is one list of {"tool_name": …} for both kinds. Other keys stay.

-- +goose Up
SET LOCAL lock_timeout = '5s';

-- +goose StatementBegin
CREATE FUNCTION pg_temp.connection_named(ws text, kind text, name text) RETURNS text
LANGUAGE sql STABLE AS $$
    SELECT CASE
        WHEN name ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN lower(name)
        ELSE coalesce((SELECT min(c.id::text) FROM public.connections c
            WHERE c.kind = connection_named.kind AND c.name = connection_named.name
              AND (c.workspace_id = ws OR c.managed_by = 'platform')
            HAVING count(*) = 1), name)
    END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pg_temp.connection_entry(ws text, e jsonb) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT CASE
        WHEN e->>'type' NOT IN ('mcp', 'openapi') THEN e
        ELSE e || jsonb_build_object(
            'type', 'connection',
            'name', pg_temp.connection_named(ws, e->>'type',
                CASE WHEN e->>'type' = 'openapi' AND coalesce(e->'settings'->>'openapi_connection_id', '') <> ''
                    THEN e->'settings'->>'openapi_connection_id' ELSE e->>'name' END))
        || CASE WHEN jsonb_typeof(e->'settings') = 'object' THEN jsonb_build_object('settings',
            ((e->'settings') - 'openapi_connection_id')
            || CASE WHEN jsonb_typeof(e->'settings'->'allowed_tools') = 'array' THEN jsonb_build_object('allowed_tools',
                (SELECT coalesce(jsonb_agg(CASE WHEN jsonb_typeof(t) = 'string' THEN jsonb_build_object('tool_name', t) ELSE t END
                    ORDER BY i), '[]'::jsonb)
                 FROM jsonb_array_elements(e->'settings'->'allowed_tools') WITH ORDINALITY AS l(t, i)))
               ELSE '{}'::jsonb END)
           ELSE '{}'::jsonb END
    END
$$;
-- +goose StatementEnd

-- An API connection's own approval toggle was a rule on its entry's name; the
-- entry is now named by the connection's id.
UPDATE public.policies p
SET target = 'tool:' || r.id
FROM (
    SELECT a.id::text AS agent_id,
        regexp_replace(e->>'name', '^.*/', '') AS old,
        pg_temp.connection_entry(a.workspace_id, e)->>'name' AS id
    FROM public.agents a, json_array_elements(a.tools) AS e0(raw), LATERAL (SELECT e0.raw::jsonb AS e) x
    WHERE json_typeof(a.tools) = 'array' AND e->>'type' = 'openapi'
) r
WHERE p.subject_type = 'agent' AND p.subject_id = r.agent_id AND p.target = 'tool:' || r.old AND r.old <> r.id;

UPDATE public.agents a
SET tools = (
    SELECT json_agg(pg_temp.connection_entry(a.workspace_id, e::jsonb) ORDER BY i)
    FROM json_array_elements(a.tools) WITH ORDINALITY AS l(e, i)
)
WHERE json_typeof(a.tools) = 'array'
  AND EXISTS (SELECT 1 FROM json_array_elements(a.tools) e WHERE e->>'type' IN ('mcp', 'openapi'));

-- +goose Down
SET LOCAL lock_timeout = '5s';

-- A connection entry goes back to its connection's kind; one whose connection
-- is gone becomes an MCP entry. An API connection's entry takes its
-- connection's name and keeps the id in openapi_connection_id.
-- +goose StatementBegin
CREATE FUNCTION pg_temp.kind_entry(e jsonb) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT CASE
        WHEN e->>'type' <> 'connection' THEN e
        WHEN c.kind = 'openapi' THEN e || jsonb_build_object('type', 'openapi', 'name', c.name, 'settings',
            coalesce(e->'settings', '{}'::jsonb) || jsonb_build_object('openapi_connection_id', c.id::text)
            || CASE WHEN jsonb_typeof(e->'settings'->'allowed_tools') = 'array' THEN jsonb_build_object('allowed_tools',
                (SELECT coalesce(jsonb_agg(coalesce(t->'tool_name', t) ORDER BY i), '[]'::jsonb)
                 FROM jsonb_array_elements(e->'settings'->'allowed_tools') WITH ORDINALITY AS l(t, i)))
               ELSE '{}'::jsonb END)
        ELSE e || jsonb_build_object('type', 'mcp')
    END
    FROM (SELECT NULL) one
    LEFT JOIN public.connections c ON c.id::text = e->>'name'
$$;
-- +goose StatementEnd

UPDATE public.policies p
SET target = 'tool:' || c.name
FROM public.agents a, json_array_elements(a.tools) AS e, public.connections c
WHERE json_typeof(a.tools) = 'array' AND e->>'type' = 'connection' AND c.kind = 'openapi' AND c.id::text = e->>'name'
  AND p.subject_type = 'agent' AND p.subject_id = a.id::text AND p.target = 'tool:' || c.id::text;

UPDATE public.agents a
SET tools = (
    SELECT json_agg(pg_temp.kind_entry(e::jsonb) ORDER BY i)
    FROM json_array_elements(a.tools) WITH ORDINALITY AS l(e, i)
)
WHERE json_typeof(a.tools) = 'array'
  AND EXISTS (SELECT 1 FROM json_array_elements(a.tools) e WHERE e->>'type' = 'connection');
