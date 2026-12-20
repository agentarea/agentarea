-- A workspace's own machines run its MCP workloads (ADR-0075). A join token is pasted into any
-- number of machines; each trades it once for a key of its own and is a data plane of the
-- workspace from then on. The workspace says whether its workloads run on the platform or on its
-- data planes. A runtime instance started on a data plane names it until the workload stops.
-- A machine's labels, which placement selects by, are set by the workspace's admins (from its
-- join token, or later); reported_labels are what the machine says of itself and select nothing.
-- A registry credential names a workspace secret its machines pull that registry's images with;
-- the value is read when a workload starts and never copied here.

-- +goose Up
CREATE TABLE public.dataplane_join_tokens (
    id uuid PRIMARY KEY,
    workspace_id character varying(255) NOT NULL,
    name character varying(255) NOT NULL,
    token_hash character varying(64) NOT NULL UNIQUE,
    token_prefix character varying(32) NOT NULL,
    created_by character varying(255) NOT NULL,
    created_at timestamp with time zone NOT NULL,
    expires_at timestamp with time zone,
    revoked_at timestamp with time zone,
    labels jsonb DEFAULT '{}'::jsonb NOT NULL,
    max_uses integer,
    uses integer DEFAULT 0 NOT NULL,
    CONSTRAINT ck_dataplane_join_tokens_max_uses CHECK (max_uses IS NULL OR max_uses > 0)
);
CREATE INDEX ix_dataplane_join_tokens_workspace_id ON public.dataplane_join_tokens (workspace_id);

CREATE TABLE public.dataplanes (
    id uuid PRIMARY KEY,
    workspace_id character varying(255) NOT NULL,
    join_token_id uuid,
    name character varying(255) NOT NULL,
    labels jsonb DEFAULT '{}'::jsonb NOT NULL,
    reported_labels jsonb DEFAULT '{}'::jsonb NOT NULL,
    key_hash character varying(64) NOT NULL UNIQUE,
    key_prefix character varying(32) NOT NULL,
    version character varying(64) DEFAULT ''::character varying NOT NULL,
    backend character varying(32) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone NOT NULL,
    last_seen_at timestamp with time zone,
    revoked_at timestamp with time zone
);
CREATE INDEX ix_dataplanes_workspace_id ON public.dataplanes (workspace_id);

CREATE TABLE public.dataplane_settings (
    workspace_id character varying(255) PRIMARY KEY,
    execution character varying(16) NOT NULL,
    selector jsonb DEFAULT '{}'::jsonb NOT NULL,
    updated_by character varying(255) NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    CONSTRAINT ck_dataplane_settings_execution CHECK (execution = ANY (ARRAY['platform'::character varying, 'dataplanes'::character varying]))
);

CREATE TABLE public.dataplane_registry_credentials (
    id uuid PRIMARY KEY,
    workspace_id character varying(255) NOT NULL,
    registry character varying(255) NOT NULL,
    username character varying(255) NOT NULL,
    secret_id uuid NOT NULL REFERENCES public.encrypted_secrets(id) ON DELETE RESTRICT,
    created_by character varying(255) NOT NULL,
    created_at timestamp with time zone NOT NULL,
    CONSTRAINT uq_dataplane_registry_credentials_registry UNIQUE (workspace_id, registry)
);

ALTER TABLE public.mcp_runtime_instances ADD COLUMN dataplane_id uuid;
CREATE INDEX ix_mcp_runtime_instances_dataplane_id ON public.mcp_runtime_instances (dataplane_id) WHERE dataplane_id IS NOT NULL;

-- +goose Down
DROP INDEX public.ix_mcp_runtime_instances_dataplane_id;
ALTER TABLE public.mcp_runtime_instances DROP COLUMN dataplane_id;
DROP TABLE public.dataplane_registry_credentials;
DROP TABLE public.dataplane_settings;
DROP TABLE public.dataplanes;
DROP TABLE public.dataplane_join_tokens;
