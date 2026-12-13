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
-- What an install created and recorded (install_result) keeps its entity
-- kinds, mcp and openapi: they are how a redeploy finds them. The recorded
-- fingerprints of its agents, projects and policies are dumps of the v1 specs,
-- which no v2 spec equals, so they are cleared: a redeploy derives a missing
-- fingerprint from the recorded bundle, now v2, and plans what did not change
-- as unchanged instead of updating it over edits made in the app.
--
-- A list that is null or not an array reads as empty.

-- +goose Up
-- +goose StatementBegin
-- v2 connections share one set of keys: an MCP server and an API connection
-- under one key cannot both be kept, and which one a redeploy should match is
-- not ours to guess. Rename one (renamed_from) and redeploy on the old server.
DO $$
DECLARE
    clashes text;
BEGIN
    SELECT string_agg(format('%s (%s, workspace %s): %s', b.name, b.id, b.workspace_id, k.keys), '; ')
    INTO clashes
    FROM public.installed_bundles b
    CROSS JOIN LATERAL (
        SELECT string_agg(DISTINCT m ->> 'key', ', ') AS keys
        FROM jsonb_array_elements(CASE WHEN jsonb_typeof(b.canonical -> 'mcps') = 'array' THEN b.canonical -> 'mcps' ELSE '[]' END) m
        JOIN jsonb_array_elements(CASE WHEN jsonb_typeof(b.canonical -> 'openapi') = 'array' THEN b.canonical -> 'openapi' ELSE '[]' END) o
            ON m ->> 'key' = o ->> 'key'
    ) k
    WHERE b.canonical ->> 'schema_version' = '0.1.0' AND k.keys IS NOT NULL;
    IF clashes IS NOT NULL THEN
        RAISE EXCEPTION 'bundle v2: these installs have an MCP server and an API connection under one key, which v2 cannot keep apart: %. '
            'Rename one with renamed_from and redeploy each before this migration.', clashes;
    END IF;
END $$;
-- +goose StatementEnd

UPDATE public.installed_bundles b
SET schema_version = '2',
    canonical = (b.canonical - 'mcps' - 'openapi') || jsonb_build_object(
        'schema_version', '2',
        'connections',
            COALESCE((SELECT jsonb_agg(jsonb_build_object('kind', 'mcp') || m ORDER BY i)
                      FROM jsonb_array_elements(CASE WHEN jsonb_typeof(b.canonical -> 'mcps') = 'array'
                                                     THEN b.canonical -> 'mcps' ELSE '[]' END) WITH ORDINALITY AS t(m, i)), '[]')
            || COALESCE((SELECT jsonb_agg(jsonb_build_object('kind', 'openapi') || o ORDER BY i)
                         FROM jsonb_array_elements(CASE WHEN jsonb_typeof(b.canonical -> 'openapi') = 'array'
                                                        THEN b.canonical -> 'openapi' ELSE '[]' END) WITH ORDINALITY AS t(o, i)), '[]'),
        'agents',
            COALESCE((SELECT jsonb_agg((a - 'mcps' - 'openapi') || jsonb_build_object('connections',
                                           (CASE WHEN jsonb_typeof(a -> 'mcps') = 'array' THEN a -> 'mcps' ELSE '[]' END)
                                           || (CASE WHEN jsonb_typeof(a -> 'openapi') = 'array' THEN a -> 'openapi' ELSE '[]' END))
                                       ORDER BY i)
                      FROM jsonb_array_elements(CASE WHEN jsonb_typeof(b.canonical -> 'agents') = 'array'
                                                     THEN b.canonical -> 'agents' ELSE '[]' END) WITH ORDINALITY AS t(a, i)), '[]'),
        'policies',
            COALESCE((SELECT jsonb_agg(CASE
                                           WHEN p ->> 'target' LIKE 'tool:mcp:%'
                                               THEN jsonb_set(p, '{target}', to_jsonb('tool:conn:' || substr(p ->> 'target', 10)))
                                           WHEN p ->> 'target' LIKE 'tool:openapi:%'
                                               THEN jsonb_set(p, '{target}', to_jsonb('tool:conn:' || substr(p ->> 'target', 14)))
                                           ELSE p
                                       END ORDER BY i)
                      FROM jsonb_array_elements(CASE WHEN jsonb_typeof(b.canonical -> 'policies') = 'array'
                                                     THEN b.canonical -> 'policies' ELSE '[]' END) WITH ORDINALITY AS t(p, i)), '[]'))
    || CASE WHEN b.canonical ? 'projects' THEN jsonb_build_object('projects',
            COALESCE((SELECT jsonb_agg((pr - 'mcp') || jsonb_build_object('connections',
                                           CASE WHEN jsonb_typeof(pr -> 'mcp') = 'array' THEN pr -> 'mcp' ELSE '[]' END) ORDER BY i)
                      FROM jsonb_array_elements(CASE WHEN jsonb_typeof(b.canonical -> 'projects') = 'array'
                                                     THEN b.canonical -> 'projects' ELSE '[]' END) WITH ORDINALITY AS t(pr, i)), '[]'))
       ELSE '{}' END,
    install_result = CASE WHEN jsonb_typeof(b.install_result -> 'entities') = 'array' THEN jsonb_set(b.install_result, '{entities}',
            COALESCE((SELECT jsonb_agg(CASE WHEN e ->> 'kind' IN ('agent', 'project', 'policy')
                                            THEN jsonb_set(e, '{fingerprint}', 'null') ELSE e END ORDER BY i)
                      FROM jsonb_array_elements(b.install_result -> 'entities') WITH ORDINALITY AS t(e, i)), '[]'))
       ELSE b.install_result END
WHERE b.canonical ->> 'schema_version' = '0.1.0';

-- +goose Down
-- Down splits connections and each agent's connections back by kind; an
-- agent's openapi is written only when it has one. A project keeps its MCP
-- servers under mcp: v1 projects had no API connections, so a project's link
-- to an API connection is dropped. Policy targets keep tool:conn:, which the
-- v1 server took as well. Cleared fingerprints stay cleared; the v1 server
-- derives them from the bundle as well.
UPDATE public.installed_bundles b
SET schema_version = '0.1.0',
    canonical = (b.canonical - 'connections') || jsonb_build_object(
        'schema_version', '0.1.0',
        'mcps',
            COALESCE((SELECT jsonb_agg(c - 'kind' ORDER BY i)
                      FROM jsonb_array_elements(CASE WHEN jsonb_typeof(b.canonical -> 'connections') = 'array'
                                                     THEN b.canonical -> 'connections' ELSE '[]' END) WITH ORDINALITY AS t(c, i)
                      WHERE c ->> 'kind' = 'mcp'), '[]'),
        'agents',
            COALESCE((SELECT jsonb_agg((a - 'connections') || jsonb_build_object('mcps', refs.mcps)
                                       || CASE WHEN jsonb_array_length(refs.openapi) > 0
                                               THEN jsonb_build_object('openapi', refs.openapi) ELSE '{}' END
                                       ORDER BY i)
                      FROM jsonb_array_elements(CASE WHEN jsonb_typeof(b.canonical -> 'agents') = 'array'
                                                     THEN b.canonical -> 'agents' ELSE '[]' END) WITH ORDINALITY AS t(a, i)
                      CROSS JOIN LATERAL (
                          SELECT COALESCE(jsonb_agg(r ORDER BY j) FILTER (WHERE NOT r2.api), '[]') AS mcps,
                                 COALESCE(jsonb_agg(r ORDER BY j) FILTER (WHERE r2.api), '[]') AS openapi
                          FROM (SELECT r, j, EXISTS (
                                    SELECT 1 FROM jsonb_array_elements(CASE WHEN jsonb_typeof(b.canonical -> 'connections') = 'array'
                                                                            THEN b.canonical -> 'connections' ELSE '[]' END) c
                                    WHERE c ->> 'key' = r #>> '{}' AND c ->> 'kind' = 'openapi') AS api
                                FROM jsonb_array_elements(CASE WHEN jsonb_typeof(a -> 'connections') = 'array'
                                                               THEN a -> 'connections' ELSE '[]' END) WITH ORDINALITY AS r1(r, j)) r2
                      ) refs), '[]'))
    || CASE WHEN EXISTS (SELECT 1 FROM jsonb_array_elements(CASE WHEN jsonb_typeof(b.canonical -> 'connections') = 'array'
                                                                 THEN b.canonical -> 'connections' ELSE '[]' END) c
                         WHERE c ->> 'kind' = 'openapi')
            THEN jsonb_build_object('openapi',
                (SELECT jsonb_agg(c - 'kind' ORDER BY i)
                 FROM jsonb_array_elements(b.canonical -> 'connections') WITH ORDINALITY AS t(c, i)
                 WHERE c ->> 'kind' = 'openapi'))
       ELSE '{}' END
    || CASE WHEN b.canonical ? 'projects' THEN jsonb_build_object('projects',
            COALESCE((SELECT jsonb_agg((pr - 'connections') || jsonb_build_object('mcp',
                                           COALESCE((SELECT jsonb_agg(r ORDER BY j)
                                                     FROM jsonb_array_elements(CASE WHEN jsonb_typeof(pr -> 'connections') = 'array'
                                                                                    THEN pr -> 'connections' ELSE '[]' END) WITH ORDINALITY AS r1(r, j)
                                                     WHERE NOT EXISTS (
                                                         SELECT 1 FROM jsonb_array_elements(CASE WHEN jsonb_typeof(b.canonical -> 'connections') = 'array'
                                                                                                 THEN b.canonical -> 'connections' ELSE '[]' END) c
                                                         WHERE c ->> 'key' = r #>> '{}' AND c ->> 'kind' = 'openapi')), '[]'))
                                       ORDER BY i)
                      FROM jsonb_array_elements(CASE WHEN jsonb_typeof(b.canonical -> 'projects') = 'array'
                                                     THEN b.canonical -> 'projects' ELSE '[]' END) WITH ORDINALITY AS t(pr, i)), '[]'))
       ELSE '{}' END
WHERE b.canonical ->> 'schema_version' = '2';
