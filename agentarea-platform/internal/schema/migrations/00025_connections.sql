-- An MCP server instance and an API (OpenAPI) connection are one entity, a
-- connection, with a kind (ADR-0071: one id space and one binding target for
-- both). connections holds what every kind has; mcp_server_instances and
-- openapi_connections stay as the kinds' detail rows, keyed by the same id,
-- and lose the columns that moved up. A client and a folder bind a connection
-- of either kind through one table each.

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
CREATE INDEX ix_connections_auth_config_id ON public.connections (auth_config_id);
CREATE INDEX ix_connections_managed_by ON public.connections (managed_by) WHERE managed_by IS NOT NULL;

ALTER TABLE public.mcp_server_instances
    ADD CONSTRAINT mcp_server_instances_id_fkey FOREIGN KEY (id) REFERENCES public.connections(id) ON DELETE CASCADE,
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
    ADD CONSTRAINT openapi_connections_id_fkey FOREIGN KEY (id) REFERENCES public.connections(id) ON DELETE CASCADE,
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

-- +goose Down
SET LOCAL lock_timeout = '5s';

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
    DROP CONSTRAINT mcp_server_instances_id_fkey,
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
    DROP CONSTRAINT openapi_connections_id_fkey,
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
