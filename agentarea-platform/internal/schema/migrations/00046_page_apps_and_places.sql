-- An app that only shows data of the viewer's connections runs nothing: it is a connection whose
-- transport is page, and its files are here, every published version of them. The platform serves
-- the live one itself.
--
-- A pin now says where it is: the sidebar, the workspace's dashboard, or the overview of all of a
-- person's workspaces. workspace_pins are the ones an administrator put there for every member.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE public.mcp_server_instances
    DROP CONSTRAINT ck_mcp_server_instances_transport,
    ADD CONSTRAINT ck_mcp_server_instances_transport CHECK (transport IN ('url', 'docker', 'command', 'bundle', 'page'));

CREATE TABLE public.app_versions (
    instance_id uuid NOT NULL REFERENCES public.mcp_server_instances (id) ON DELETE CASCADE,
    version integer NOT NULL,
    workspace_id character varying(255) NOT NULL,
    files jsonb NOT NULL,
    note text NOT NULL,
    published_by character varying(255) NOT NULL,
    author_id character varying(255) NOT NULL,
    created_at timestamp without time zone NOT NULL,
    live boolean NOT NULL,
    PRIMARY KEY (instance_id, version)
);
CREATE UNIQUE INDEX uq_app_versions_live ON public.app_versions (instance_id) WHERE live;

ALTER TABLE public.sidebar_pins
    ADD COLUMN place character varying(16) DEFAULT 'sidebar' NOT NULL,
    ADD CONSTRAINT ck_sidebar_pins_place CHECK (place IN ('sidebar', 'dashboard', 'overview')),
    DROP CONSTRAINT sidebar_pins_pkey,
    ADD PRIMARY KEY (workspace_id, user_id, place, kind, ref);

CREATE TABLE public.workspace_pins (
    workspace_id character varying(255) NOT NULL,
    place character varying(16) NOT NULL,
    kind character varying(32) NOT NULL,
    ref character varying(512) NOT NULL,
    "position" integer NOT NULL,
    created_at timestamp without time zone NOT NULL,
    PRIMARY KEY (workspace_id, place, kind, ref),
    CONSTRAINT ck_workspace_pins_place CHECK (place IN ('sidebar', 'dashboard', 'overview'))
);

-- +goose Down
DROP TABLE public.workspace_pins;
DELETE FROM public.sidebar_pins WHERE place <> 'sidebar';
ALTER TABLE public.sidebar_pins DROP CONSTRAINT sidebar_pins_pkey, DROP COLUMN place, ADD PRIMARY KEY (workspace_id, user_id, kind, ref);
DROP TABLE public.app_versions;
DELETE FROM public.connections WHERE id IN (SELECT id FROM public.mcp_server_instances WHERE transport = 'page');
ALTER TABLE public.mcp_server_instances
    DROP CONSTRAINT ck_mcp_server_instances_transport,
    ADD CONSTRAINT ck_mcp_server_instances_transport CHECK (transport IN ('url', 'docker', 'command', 'bundle'));
