-- An MCP server instance and an API (OpenAPI) connection are one entity, a
-- connection, with a kind (ADR-0071: one id space, one binding target and one
-- policy name for both kinds).
--
-- - connections holds what every kind has. mcp_server_instances and
--   openapi_connections stay as the kinds' detail rows, keyed by (id, kind)
--   to their connection, and lose the columns that moved up. The schema holds
--   the kind: a detail row of another kind is refused, and so is a connection
--   that has no detail row of its kind when its transaction commits.
-- - A client and a folder bind a connection of either kind through one table
--   each.
-- - An auth config a connection minted names it by one column.
-- - A connection's tool has one policy name, tool:conn:<connection>:<tool>.
--   Stored rules and live approvals are renamed; no old name is kept.
-- - An agent names a connection of either kind with one tool entry,
--   {"type": "connection", "name": "<connection id>"}, and one allow list of
--   {"tool_name": ...}. An API connection's entry was named by its
--   openapi_connection_id. A name that is not an id is resolved to the one
--   connection of that kind the agent's workspace sees under it. Other keys
--   stay.

-- +goose Up
SET LOCAL lock_timeout = '5s';

CREATE TABLE public.connections (
    id uuid NOT NULL,
    workspace_id character varying(255) NOT NULL,
    kind character varying(16) NOT NULL,
    name character varying NOT NULL,
    description text,
    created_by character varying(255) NOT NULL,
    managed_by character varying(32),
    auth_config_id uuid,
    cost jsonb,
    last_dispatch jsonb,
    created_at timestamp without time zone DEFAULT now() NOT NULL,
    updated_at timestamp without time zone DEFAULT now() NOT NULL,
    CONSTRAINT connections_pkey PRIMARY KEY (id),
    CONSTRAINT connections_id_kind_key UNIQUE (id, kind),
    CONSTRAINT ck_connections_kind CHECK (kind = ANY (ARRAY['mcp'::character varying, 'openapi'::character varying])),
    CONSTRAINT connections_auth_config_id_fkey FOREIGN KEY (auth_config_id) REFERENCES public.mcp_auth_configs(id) ON DELETE SET NULL
);

INSERT INTO public.connections (id, workspace_id, kind, name, description, created_by, managed_by,
    auth_config_id, cost, last_dispatch, created_at, updated_at)
SELECT id, workspace_id, 'mcp', name, description, created_by, managed_by,
    auth_config_id, cost, last_dispatch, created_at, updated_at
FROM public.mcp_server_instances;

INSERT INTO public.connections (id, workspace_id, kind, name, description, created_by, managed_by,
    auth_config_id, cost, last_dispatch, created_at, updated_at)
SELECT id, workspace_id, 'openapi', name, description, created_by, managed_by,
    auth_config_id, cost, last_dispatch::jsonb, created_at, updated_at
FROM public.openapi_connections;

CREATE INDEX ix_connections_workspace_id ON public.connections (workspace_id);
CREATE INDEX ix_connections_workspace_created_by ON public.connections (workspace_id, created_by);
-- In place of ix_mcp_server_instances_created_by, dropped with its column.
CREATE INDEX ix_connections_created_by ON public.connections (created_by);
CREATE INDEX ix_connections_auth_config_id ON public.connections (auth_config_id);
CREATE INDEX ix_connections_managed_by ON public.connections (managed_by) WHERE managed_by IS NOT NULL;

ALTER TABLE public.mcp_server_instances
    ADD COLUMN kind character varying(16) DEFAULT 'mcp' NOT NULL,
    ADD CONSTRAINT ck_mcp_server_instances_kind CHECK (kind = 'mcp'),
    ADD CONSTRAINT mcp_server_instances_connection_fkey FOREIGN KEY (id, kind)
        REFERENCES public.connections(id, kind) ON DELETE CASCADE,
    DROP COLUMN workspace_id,
    DROP COLUMN name,
    DROP COLUMN description,
    DROP COLUMN created_by,
    DROP COLUMN managed_by,
    DROP COLUMN auth_config_id,
    DROP COLUMN cost,
    DROP COLUMN last_dispatch,
    DROP COLUMN created_at,
    DROP COLUMN updated_at;

ALTER TABLE public.openapi_connections
    ADD COLUMN kind character varying(16) DEFAULT 'openapi' NOT NULL,
    ADD CONSTRAINT ck_openapi_connections_kind CHECK (kind = 'openapi'),
    ADD CONSTRAINT openapi_connections_connection_fkey FOREIGN KEY (id, kind)
        REFERENCES public.connections(id, kind) ON DELETE CASCADE,
    DROP COLUMN workspace_id,
    DROP COLUMN name,
    DROP COLUMN description,
    DROP COLUMN created_by,
    DROP COLUMN managed_by,
    DROP COLUMN auth_config_id,
    DROP COLUMN cost,
    DROP COLUMN last_dispatch,
    DROP COLUMN created_at,
    DROP COLUMN updated_at;

CREATE TABLE public.client_connections (
    client_id uuid NOT NULL,
    connection_id uuid NOT NULL,
    namespace_prefix character varying(64),
    allowed_tools jsonb,
    CONSTRAINT client_connections_pkey PRIMARY KEY (client_id, connection_id),
    CONSTRAINT client_connections_client_id_fkey FOREIGN KEY (client_id) REFERENCES public.clients(id) ON DELETE CASCADE,
    CONSTRAINT client_connections_connection_id_fkey FOREIGN KEY (connection_id) REFERENCES public.connections(id) ON DELETE CASCADE
);
CREATE INDEX ix_client_connections_connection_id ON public.client_connections (connection_id);

INSERT INTO public.client_connections (client_id, connection_id, namespace_prefix, allowed_tools)
SELECT client_id, mcp_instance_id, namespace_prefix, allowed_tools::jsonb FROM public.client_mcp_instances
UNION ALL
SELECT client_id, openapi_connection_id, namespace_prefix, allowed_tools::jsonb FROM public.client_openapi_connections;

CREATE TABLE public.project_connections (
    project_id uuid NOT NULL,
    connection_id uuid NOT NULL,
    CONSTRAINT project_connections_pkey PRIMARY KEY (project_id, connection_id),
    CONSTRAINT project_connections_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE,
    CONSTRAINT project_connections_connection_id_fkey FOREIGN KEY (connection_id) REFERENCES public.connections(id) ON DELETE CASCADE
);
CREATE INDEX ix_project_connections_connection_id ON public.project_connections (connection_id);

INSERT INTO public.project_connections (project_id, connection_id)
SELECT project_id, mcp_instance_id FROM public.project_mcp_instances;

DROP TABLE public.client_mcp_instances;
DROP TABLE public.client_openapi_connections;
DROP TABLE public.project_mcp_instances;

-- A connection has a detail row of its kind when its transaction commits: one
-- made without it, or left without it, is refused.
-- +goose StatementBegin
CREATE FUNCTION public.connection_has_detail() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    cid uuid;
    k text;
BEGIN
    IF TG_OP = 'DELETE' THEN
        cid := OLD.id;
    ELSE
        cid := NEW.id;
    END IF;
    SELECT kind INTO k FROM public.connections WHERE id = cid;
    IF NOT FOUND THEN
        RETURN NULL;
    END IF;
    IF (k = 'mcp' AND NOT EXISTS (SELECT 1 FROM public.mcp_server_instances WHERE id = cid))
        OR (k = 'openapi' AND NOT EXISTS (SELECT 1 FROM public.openapi_connections WHERE id = cid)) THEN
        RAISE EXCEPTION 'connection % (%) has no detail row of its kind', cid, k
            USING ERRCODE = 'foreign_key_violation';
    END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER connections_have_detail
    AFTER INSERT OR UPDATE OF id, kind ON public.connections
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION public.connection_has_detail();
CREATE CONSTRAINT TRIGGER mcp_server_instances_detail_kept
    AFTER DELETE ON public.mcp_server_instances
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION public.connection_has_detail();
CREATE CONSTRAINT TRIGGER openapi_connections_detail_kept
    AFTER DELETE ON public.openapi_connections
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION public.connection_has_detail();

-- An auth config a connection minted names that connection by one column.
ALTER TABLE public.mcp_auth_configs
    ADD COLUMN connection_id uuid,
    ADD CONSTRAINT mcp_auth_configs_connection_id_fkey FOREIGN KEY (connection_id)
        REFERENCES public.connections(id) ON DELETE CASCADE;
UPDATE public.mcp_auth_configs SET connection_id = coalesce(openapi_connection_id, mcp_instance_id)
WHERE openapi_connection_id IS NOT NULL OR mcp_instance_id IS NOT NULL;
ALTER TABLE public.mcp_auth_configs
    DROP CONSTRAINT ck_mcp_auth_configs_one_owner,
    DROP COLUMN openapi_connection_id,
    DROP COLUMN mcp_instance_id;
CREATE INDEX ix_mcp_auth_configs_connection_id ON public.mcp_auth_configs (connection_id);

-- Every tool:mcp:… and tool:openapi:… target is renamed, by id or by name,
-- whatever follows it, as a v1 bundle's targets are.
UPDATE public.policies
SET target = regexp_replace(target, '^tool:(mcp|openapi):', 'tool:conn:')
WHERE target ~ '^tool:(mcp|openapi):';

UPDATE public.tool_call_approvals
SET policy_name = regexp_replace(policy_name, '^(tool:)?(mcp|openapi):', '\1conn:')
WHERE status IN ('pending', 'approved') AND policy_name ~ '^(tool:)?(mcp|openapi):';

-- A run still going keeps its policy in tasks.task_metadata.governance_snapshot
-- (requested_policy and effective_policy): its tool names (allowed, denied,
-- escalation_rules, approvers_by_tool keys) take the one name too. The column
-- is json, so the rewrite keeps every key's place and every other value's text.
-- +goose StatementBegin
CREATE FUNCTION pg_temp.snapshot_policies(s json, fn text) RETURNS json
LANGUAGE plpgsql STABLE AS $$
DECLARE
    out json;
BEGIN
    EXECUTE format($q$
        SELECT json_object_agg(k, CASE WHEN k IN ('effective_policy', 'requested_policy') THEN %s(v::text)::json ELSE v END ORDER BY i)
        FROM json_each($1) WITH ORDINALITY AS l(k, v, i)$q$, fn) INTO out USING s;
    RETURN out;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pg_temp.conn_names(t text) RETURNS text
LANGUAGE sql IMMUTABLE AS $$
    SELECT regexp_replace(t, '(^|[^\\])"(tool:)?(mcp|openapi):', '\1"\2conn:', 'g')
$$;
-- +goose StatementEnd

UPDATE public.tasks t
SET task_metadata = (
    SELECT json_object_agg(k, CASE WHEN k = 'governance_snapshot' THEN pg_temp.snapshot_policies(v, 'pg_temp.conn_names') ELSE v END
        ORDER BY i)
    FROM json_each(t.task_metadata) WITH ORDINALITY AS l(k, v, i))
WHERE t.status NOT IN ('completed', 'failed', 'cancelled', 'canceled', 'terminated')
  AND json_typeof(t.task_metadata) = 'object'
  AND json_typeof(t.task_metadata->'governance_snapshot') = 'object'
  AND (t.task_metadata->'governance_snapshot')::text ~ '"(tool:)?(mcp|openapi):';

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
        WHEN jsonb_typeof(e) <> 'object' OR coalesce(e->>'type', '') NOT IN ('mcp', 'openapi') THEN e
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

-- An entry's own approval toggle was a rule on the entry's name. It now holds
-- every tool of the connection, tool:conn:<connection>:*, which the run
-- matches against each tool's conn: names. An MCP server's toggle matched
-- none of its tools before.
UPDATE public.policies p
SET target = 'tool:conn:' || r.id || ':*'
FROM (
    SELECT a.id::text AS agent_id,
        regexp_replace(e->>'name', '^.*/', '') AS old,
        pg_temp.connection_entry(a.workspace_id, e)->>'name' AS id
    FROM public.agents a, json_array_elements(a.tools) AS e0(raw), LATERAL (SELECT e0.raw::jsonb AS e) x
    WHERE json_typeof(a.tools) = 'array' AND e->>'type' IN ('mcp', 'openapi')
) r
WHERE p.subject_type = 'agent' AND p.subject_id = r.agent_id AND p.target = 'tool:' || r.old;

UPDATE public.agents a
SET tools = (
    SELECT json_agg(pg_temp.connection_entry(a.workspace_id, e::jsonb) ORDER BY i)
    FROM json_array_elements(a.tools) WITH ORDINALITY AS l(e, i)
)
WHERE json_typeof(a.tools) = 'array'
  AND EXISTS (SELECT 1 FROM json_array_elements(a.tools) e WHERE e->>'type' IN ('mcp', 'openapi'));

-- An entry whose name names no connection is kept as it is; the run warns of it
-- and views show it missing. The migration says how many there are.
-- +goose StatementBegin
DO $$
DECLARE
    n integer;
    agents text;
BEGIN
    SELECT count(*), string_agg(DISTINCT a.id::text, ', ') INTO n, agents
    FROM public.agents a, json_array_elements(a.tools) AS e
    WHERE json_typeof(a.tools) = 'array' AND json_typeof(e) = 'object' AND e->>'type' = 'connection'
      AND NOT EXISTS (SELECT 1 FROM public.connections c WHERE c.id::text = e->>'name');
    IF n > 0 THEN
        RAISE NOTICE '00025: % agent tool entries name no connection (a name no single connection has, or a connection that is gone); agents: %',
            n, agents;
    END IF;
END
$$;
-- +goose StatementEnd

-- The helpers live for the session, which goose may reuse for a later Down or Up.
DROP FUNCTION pg_temp.connection_entry(text, jsonb);
DROP FUNCTION pg_temp.connection_named(text, text, text);
DROP FUNCTION pg_temp.conn_names(text);
DROP FUNCTION pg_temp.snapshot_policies(json, text);

-- +goose Down
-- Down does not give back everything Up took:
-- - An API connection linked into a folder loses that link: a folder held
--   only MCP servers before.
-- - A policy target or approval that names its connection by name, not id,
--   becomes an MCP server's (tool:mcp:<name>:...), whatever its kind.
-- - Only pending and approved approvals, and only snapshots of tasks still
--   going, take their kind names back; the rest keep conn: names.
-- - An agent's entry whose connection is gone becomes an MCP entry. An MCP
--   entry that named its server by name now names it by id, and so does
--   that entry's own approval rule.
SET LOCAL lock_timeout = '5s';

ALTER TABLE public.mcp_auth_configs
    ADD COLUMN openapi_connection_id uuid,
    ADD COLUMN mcp_instance_id uuid;
UPDATE public.mcp_auth_configs a
SET openapi_connection_id = CASE WHEN c.kind = 'openapi' THEN c.id END,
    mcp_instance_id = CASE WHEN c.kind = 'mcp' THEN c.id END
FROM public.connections c WHERE c.id = a.connection_id;
ALTER TABLE public.mcp_auth_configs
    DROP COLUMN connection_id,
    ADD CONSTRAINT ck_mcp_auth_configs_one_owner CHECK (((openapi_connection_id IS NULL) OR (mcp_instance_id IS NULL)));
CREATE INDEX ix_mcp_auth_configs_mcp_instance_id ON public.mcp_auth_configs (mcp_instance_id);
CREATE INDEX ix_mcp_auth_configs_openapi_connection_id ON public.mcp_auth_configs (openapi_connection_id);

DROP TRIGGER openapi_connections_detail_kept ON public.openapi_connections;
DROP TRIGGER mcp_server_instances_detail_kept ON public.mcp_server_instances;
DROP TRIGGER connections_have_detail ON public.connections;
DROP FUNCTION public.connection_has_detail();

-- A connection entry goes back to its connection's kind; one whose connection
-- is gone becomes an MCP entry. An API connection's entry takes its
-- connection's name and keeps the id in openapi_connection_id.
-- +goose StatementBegin
CREATE FUNCTION pg_temp.kind_entry(e jsonb) RETURNS jsonb
LANGUAGE sql STABLE AS $$
    SELECT CASE
        WHEN jsonb_typeof(e) <> 'object' OR coalesce(e->>'type', '') <> 'connection' THEN e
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

-- An entry's own toggle goes back to a rule on the entry's old name: an API
-- connection's name, else what the entry is named.
UPDATE public.policies p
SET target = 'tool:' || r.old
FROM (
    SELECT a.id::text AS agent_id, e->>'name' AS name,
        coalesce((SELECT c.name FROM public.connections c WHERE c.kind = 'openapi' AND c.id::text = e->>'name'), e->>'name') AS old
    FROM public.agents a, json_array_elements(a.tools) AS e
    WHERE json_typeof(a.tools) = 'array' AND e->>'type' = 'connection'
) r
WHERE p.subject_type = 'agent' AND p.subject_id = r.agent_id AND p.target = 'tool:conn:' || r.name || ':*';

UPDATE public.agents a
SET tools = (
    SELECT json_agg(pg_temp.kind_entry(e::jsonb) ORDER BY i)
    FROM json_array_elements(a.tools) WITH ORDINALITY AS l(e, i)
)
WHERE json_typeof(a.tools) = 'array'
  AND EXISTS (SELECT 1 FROM json_array_elements(a.tools) e WHERE e->>'type' = 'connection');
DROP FUNCTION pg_temp.kind_entry(jsonb);

-- A snapshot's conn: names take their connection's kind back the same way.
-- +goose StatementBegin
CREATE FUNCTION pg_temp.snapshot_policies(s json, fn text) RETURNS json
LANGUAGE plpgsql STABLE AS $$
DECLARE
    out json;
BEGIN
    EXECUTE format($q$
        SELECT json_object_agg(k, CASE WHEN k IN ('effective_policy', 'requested_policy') THEN %s(v::text)::json ELSE v END ORDER BY i)
        FROM json_each($1) WITH ORDINALITY AS l(k, v, i)$q$, fn) INTO out USING s;
    RETURN out;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION pg_temp.kind_names(t text) RETURNS text
LANGUAGE plpgsql STABLE AS $$
DECLARE
    m text[];
BEGIN
    FOR m IN SELECT DISTINCT regexp_matches(t, '"(tool:)?conn:([^":]*)([:"])', 'g') LOOP
        t := replace(t, '"' || coalesce(m[1], '') || 'conn:' || m[2] || m[3],
            '"' || coalesce(m[1], '') || coalesce((SELECT c.kind FROM public.connections c WHERE c.id::text = m[2]), 'mcp')
            || ':' || m[2] || m[3]);
    END LOOP;
    RETURN t;
END
$$;
-- +goose StatementEnd

UPDATE public.tasks t
SET task_metadata = (
    SELECT json_object_agg(k, CASE WHEN k = 'governance_snapshot' THEN pg_temp.snapshot_policies(v, 'pg_temp.kind_names') ELSE v END
        ORDER BY i)
    FROM json_each(t.task_metadata) WITH ORDINALITY AS l(k, v, i))
WHERE t.status NOT IN ('completed', 'failed', 'cancelled', 'canceled', 'terminated')
  AND json_typeof(t.task_metadata) = 'object'
  AND json_typeof(t.task_metadata->'governance_snapshot') = 'object'
  AND (t.task_metadata->'governance_snapshot')::text ~ '"(tool:)?conn:';
DROP FUNCTION pg_temp.kind_names(text);
DROP FUNCTION pg_temp.snapshot_policies(json, text);

-- A target names its connection by id or, for an MCP server, by name: an id
-- takes its connection's kind back, a name is an MCP server's.
UPDATE public.policies p
SET target = 'tool:' || coalesce((SELECT c.kind FROM public.connections c
        WHERE c.id::text = split_part(substr(p.target, length('tool:conn:') + 1), ':', 1)), 'mcp')
    || ':' || substr(p.target, length('tool:conn:') + 1)
WHERE p.target LIKE 'tool:conn:%';

UPDATE public.tool_call_approvals a
SET policy_name = regexp_replace(a.policy_name, '^(tool:)?conn:', '\1' || coalesce((SELECT c.kind FROM public.connections c
        WHERE c.id::text = split_part(regexp_replace(a.policy_name, '^(tool:)?conn:', ''), ':', 1)), 'mcp') || ':')
WHERE a.status IN ('pending', 'approved') AND a.policy_name ~ '^(tool:)?conn:';

CREATE TABLE public.client_mcp_instances (
    client_id uuid NOT NULL,
    mcp_instance_id uuid NOT NULL,
    namespace_prefix character varying(64),
    allowed_tools json,
    CONSTRAINT client_mcp_instances_pkey PRIMARY KEY (client_id, mcp_instance_id)
);
CREATE TABLE public.client_openapi_connections (
    client_id uuid NOT NULL,
    openapi_connection_id uuid NOT NULL,
    namespace_prefix character varying(64),
    allowed_tools json,
    CONSTRAINT client_openapi_connections_pkey PRIMARY KEY (client_id, openapi_connection_id)
);
CREATE TABLE public.project_mcp_instances (
    project_id uuid NOT NULL,
    mcp_instance_id uuid NOT NULL,
    CONSTRAINT project_mcp_instances_pkey PRIMARY KEY (project_id, mcp_instance_id)
);

INSERT INTO public.client_mcp_instances (client_id, mcp_instance_id, namespace_prefix, allowed_tools)
SELECT l.client_id, l.connection_id, l.namespace_prefix, l.allowed_tools::json
FROM public.client_connections l JOIN public.connections c ON c.id = l.connection_id WHERE c.kind = 'mcp';
INSERT INTO public.client_openapi_connections (client_id, openapi_connection_id, namespace_prefix, allowed_tools)
SELECT l.client_id, l.connection_id, l.namespace_prefix, l.allowed_tools::json
FROM public.client_connections l JOIN public.connections c ON c.id = l.connection_id WHERE c.kind = 'openapi';
-- A folder held only MCP servers before; an API connection's place in a folder is lost.
INSERT INTO public.project_mcp_instances (project_id, mcp_instance_id)
SELECT l.project_id, l.connection_id
FROM public.project_connections l JOIN public.connections c ON c.id = l.connection_id WHERE c.kind = 'mcp';

DROP TABLE public.client_connections;
DROP TABLE public.project_connections;

ALTER TABLE public.mcp_server_instances
    ADD COLUMN workspace_id character varying(255),
    ADD COLUMN name character varying,
    ADD COLUMN description text,
    ADD COLUMN created_by character varying(255),
    ADD COLUMN managed_by character varying(32),
    ADD COLUMN auth_config_id uuid,
    ADD COLUMN cost jsonb,
    ADD COLUMN last_dispatch jsonb,
    ADD COLUMN created_at timestamp without time zone DEFAULT now(),
    ADD COLUMN updated_at timestamp without time zone DEFAULT now();
UPDATE public.mcp_server_instances i
SET workspace_id = c.workspace_id, name = c.name, description = c.description, created_by = c.created_by,
    managed_by = c.managed_by, auth_config_id = c.auth_config_id, cost = c.cost, last_dispatch = c.last_dispatch,
    created_at = c.created_at, updated_at = c.updated_at
FROM public.connections c WHERE c.id = i.id;
ALTER TABLE public.mcp_server_instances
    ALTER COLUMN workspace_id SET NOT NULL,
    ALTER COLUMN name SET NOT NULL,
    ALTER COLUMN created_by SET NOT NULL,
    ALTER COLUMN created_at SET NOT NULL,
    ALTER COLUMN updated_at SET NOT NULL,
    DROP CONSTRAINT mcp_server_instances_connection_fkey,
    DROP COLUMN kind,
    ADD CONSTRAINT mcp_server_instances_auth_config_id_fkey FOREIGN KEY (auth_config_id) REFERENCES public.mcp_auth_configs(id) ON DELETE SET NULL;
CREATE INDEX ix_mcp_server_instances_auth_config_id ON public.mcp_server_instances (auth_config_id);
CREATE INDEX ix_mcp_server_instances_created_by ON public.mcp_server_instances (created_by);
CREATE INDEX ix_mcp_server_instances_workspace_created_by ON public.mcp_server_instances (workspace_id, created_by);
CREATE INDEX ix_mcp_server_instances_workspace_id ON public.mcp_server_instances (workspace_id);

ALTER TABLE public.openapi_connections
    ADD COLUMN workspace_id character varying(255),
    ADD COLUMN created_by character varying(255),
    ADD COLUMN name character varying(255),
    ADD COLUMN description text,
    ADD COLUMN auth_config_id uuid,
    ADD COLUMN created_at timestamp without time zone DEFAULT now(),
    ADD COLUMN updated_at timestamp without time zone DEFAULT now(),
    ADD COLUMN last_dispatch json,
    ADD COLUMN managed_by character varying(32),
    ADD COLUMN cost jsonb;
UPDATE public.openapi_connections o
SET workspace_id = c.workspace_id, name = c.name, description = c.description, created_by = c.created_by,
    managed_by = c.managed_by, auth_config_id = c.auth_config_id, cost = c.cost, last_dispatch = c.last_dispatch::json,
    created_at = c.created_at, updated_at = c.updated_at
FROM public.connections c WHERE c.id = o.id;
ALTER TABLE public.openapi_connections
    ALTER COLUMN workspace_id SET NOT NULL,
    ALTER COLUMN name SET NOT NULL,
    ALTER COLUMN created_by SET NOT NULL,
    ALTER COLUMN created_at SET NOT NULL,
    ALTER COLUMN updated_at SET NOT NULL,
    DROP CONSTRAINT openapi_connections_connection_fkey,
    DROP COLUMN kind,
    ADD CONSTRAINT openapi_connections_auth_config_id_fkey FOREIGN KEY (auth_config_id) REFERENCES public.mcp_auth_configs(id) ON DELETE SET NULL;
CREATE INDEX ix_openapi_connections_workspace_id ON public.openapi_connections (workspace_id);

ALTER TABLE public.client_mcp_instances
    ADD CONSTRAINT client_mcp_instances_client_id_fkey FOREIGN KEY (client_id) REFERENCES public.clients(id) ON DELETE CASCADE,
    ADD CONSTRAINT client_mcp_instances_mcp_instance_id_fkey FOREIGN KEY (mcp_instance_id) REFERENCES public.mcp_server_instances(id) ON DELETE CASCADE;
ALTER TABLE public.client_openapi_connections
    ADD CONSTRAINT client_openapi_connections_client_id_fkey FOREIGN KEY (client_id) REFERENCES public.clients(id) ON DELETE CASCADE,
    ADD CONSTRAINT client_openapi_connections_openapi_connection_id_fkey FOREIGN KEY (openapi_connection_id) REFERENCES public.openapi_connections(id) ON DELETE CASCADE;
ALTER TABLE public.project_mcp_instances
    ADD CONSTRAINT project_mcp_instances_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE,
    ADD CONSTRAINT project_mcp_instances_mcp_instance_id_fkey FOREIGN KEY (mcp_instance_id) REFERENCES public.mcp_server_instances(id) ON DELETE CASCADE;

DROP TABLE public.connections;

ALTER TABLE public.mcp_auth_configs
    ADD CONSTRAINT mcp_auth_configs_mcp_instance_id_fkey FOREIGN KEY (mcp_instance_id)
        REFERENCES public.mcp_server_instances(id) ON DELETE CASCADE,
    ADD CONSTRAINT mcp_auth_configs_openapi_connection_id_fkey FOREIGN KEY (openapi_connection_id)
        REFERENCES public.openapi_connections(id) ON DELETE CASCADE;
