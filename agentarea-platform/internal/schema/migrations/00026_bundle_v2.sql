-- A bundle names MCP servers and API connections in one connections list,
-- each entry with its kind (bundle v2, ADR-0071). The server reads and writes
-- only v2, so the bundle each install recorded is rewritten to v2:
--
-- - mcps and openapi become connections, kind mcp then kind openapi;
-- - an agent's mcps and openapi become its connections, in that order;
-- - a project's mcp becomes its connections;
-- - a policy target tool:mcp:… or tool:openapi:… becomes tool:conn:…;
-- - schema_version 0.1.0 becomes 2, in the bundle and in its column.
--
-- What an install created and recorded (install_result) is not touched: its
-- entity kinds, mcp and openapi, are how a redeploy finds them.

-- +goose Up
UPDATE public.installed_bundles b
SET schema_version = '2',
    canonical = (b.canonical - 'mcps' - 'openapi') || jsonb_build_object(
        'schema_version', '2',
        'connections',
            COALESCE((SELECT jsonb_agg(jsonb_build_object('kind', 'mcp') || m ORDER BY i)
                      FROM jsonb_array_elements(COALESCE(b.canonical -> 'mcps', '[]')) WITH ORDINALITY AS t(m, i)), '[]')
            || COALESCE((SELECT jsonb_agg(jsonb_build_object('kind', 'openapi') || o ORDER BY i)
                         FROM jsonb_array_elements(COALESCE(b.canonical -> 'openapi', '[]')) WITH ORDINALITY AS t(o, i)), '[]'),
        'agents',
            COALESCE((SELECT jsonb_agg((a - 'mcps' - 'openapi')
                                       || jsonb_build_object('connections', COALESCE(a -> 'mcps', '[]') || COALESCE(a -> 'openapi', '[]'))
                                       ORDER BY i)
                      FROM jsonb_array_elements(COALESCE(b.canonical -> 'agents', '[]')) WITH ORDINALITY AS t(a, i)), '[]'),
        'policies',
            COALESCE((SELECT jsonb_agg(CASE
                                           WHEN p ->> 'target' LIKE 'tool:mcp:%'
                                               THEN jsonb_set(p, '{target}', to_jsonb('tool:conn:' || substr(p ->> 'target', 10)))
                                           WHEN p ->> 'target' LIKE 'tool:openapi:%'
                                               THEN jsonb_set(p, '{target}', to_jsonb('tool:conn:' || substr(p ->> 'target', 14)))
                                           ELSE p
                                       END ORDER BY i)
                      FROM jsonb_array_elements(COALESCE(b.canonical -> 'policies', '[]')) WITH ORDINALITY AS t(p, i)), '[]'))
    || CASE WHEN b.canonical ? 'projects' THEN jsonb_build_object('projects',
            COALESCE((SELECT jsonb_agg((pr - 'mcp') || jsonb_build_object('connections', COALESCE(pr -> 'mcp', '[]')) ORDER BY i)
                      FROM jsonb_array_elements(b.canonical -> 'projects') WITH ORDINALITY AS t(pr, i)), '[]'))
       ELSE '{}' END
WHERE b.canonical ->> 'schema_version' = '0.1.0';

-- +goose Down
-- Down splits connections and each agent's connections back by kind. A
-- project's connections all become its mcp, and policy targets keep
-- tool:conn:, which the v1 server took as well.
UPDATE public.installed_bundles b
SET schema_version = '0.1.0',
    canonical = (b.canonical - 'connections') || jsonb_build_object(
        'schema_version', '0.1.0',
        'mcps',
            COALESCE((SELECT jsonb_agg(c - 'kind' ORDER BY i)
                      FROM jsonb_array_elements(COALESCE(b.canonical -> 'connections', '[]')) WITH ORDINALITY AS t(c, i)
                      WHERE c ->> 'kind' = 'mcp'), '[]'),
        'agents',
            COALESCE((SELECT jsonb_agg((a - 'connections') || jsonb_build_object(
                                 'mcps', COALESCE((SELECT jsonb_agg(r ORDER BY j)
                                                   FROM jsonb_array_elements(COALESCE(a -> 'connections', '[]')) WITH ORDINALITY AS r2(r, j)
                                                   WHERE NOT EXISTS (SELECT 1 FROM jsonb_array_elements(b.canonical -> 'connections') c
                                                                     WHERE c ->> 'key' = r #>> '{}' AND c ->> 'kind' = 'openapi')), '[]'),
                                 'openapi', COALESCE((SELECT jsonb_agg(r ORDER BY j)
                                                      FROM jsonb_array_elements(COALESCE(a -> 'connections', '[]')) WITH ORDINALITY AS r2(r, j)
                                                      WHERE EXISTS (SELECT 1 FROM jsonb_array_elements(b.canonical -> 'connections') c
                                                                    WHERE c ->> 'key' = r #>> '{}' AND c ->> 'kind' = 'openapi')), '[]'))
                                       ORDER BY i)
                      FROM jsonb_array_elements(COALESCE(b.canonical -> 'agents', '[]')) WITH ORDINALITY AS t(a, i)), '[]'))
    || CASE WHEN EXISTS (SELECT 1 FROM jsonb_array_elements(COALESCE(b.canonical -> 'connections', '[]')) c WHERE c ->> 'kind' = 'openapi')
            THEN jsonb_build_object('openapi',
                (SELECT jsonb_agg(c - 'kind' ORDER BY i)
                 FROM jsonb_array_elements(b.canonical -> 'connections') WITH ORDINALITY AS t(c, i)
                 WHERE c ->> 'kind' = 'openapi'))
       ELSE '{}' END
    || CASE WHEN b.canonical ? 'projects' THEN jsonb_build_object('projects',
            COALESCE((SELECT jsonb_agg((pr - 'connections') || jsonb_build_object('mcp', COALESCE(pr -> 'connections', '[]')) ORDER BY i)
                      FROM jsonb_array_elements(b.canonical -> 'projects') WITH ORDINALITY AS t(pr, i)), '[]'))
       ELSE '{}' END
WHERE b.canonical ->> 'schema_version' = '2';
