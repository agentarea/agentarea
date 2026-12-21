-- An MCP connection says where it runs (ADR-0077): on the platform, on one machine it names, or
-- on any of its workspace's machines with the memory for it. The workspace-wide execution setting
-- and the labels placement selected machines by are gone. A revoked machine keeps its row, so the
-- reference holds no cascade: the connection errors on start until it names another placement.
-- A machine reports its memory and CPUs in its hello and while connected.

-- +goose Up
ALTER TABLE public.mcp_server_instances
    ADD COLUMN run_on character varying(16) DEFAULT 'platform' NOT NULL,
    ADD COLUMN dataplane_id uuid CONSTRAINT fk_mcp_server_instances_dataplane_id REFERENCES public.dataplanes (id),
    ADD CONSTRAINT ck_mcp_server_instances_run_on CHECK (run_on IN ('platform', 'machine', 'machines')),
    ADD CONSTRAINT ck_mcp_server_instances_run_on_machine CHECK ((run_on = 'machine') = (dataplane_id IS NOT NULL));
CREATE INDEX ix_mcp_server_instances_dataplane_id ON public.mcp_server_instances (dataplane_id) WHERE dataplane_id IS NOT NULL;

ALTER TABLE public.dataplanes
    ADD COLUMN memory_total_bytes bigint,
    ADD COLUMN memory_available_bytes bigint,
    ADD COLUMN default_memory_bytes bigint,
    ADD COLUMN cpus integer,
    ADD COLUMN capacity_at timestamp with time zone;

DROP TABLE public.dataplane_settings;
ALTER TABLE public.dataplanes DROP COLUMN labels, DROP COLUMN reported_labels;
ALTER TABLE public.dataplane_join_tokens DROP COLUMN labels;

-- +goose Down
ALTER TABLE public.dataplane_join_tokens ADD COLUMN labels jsonb DEFAULT '{}'::jsonb NOT NULL;
ALTER TABLE public.dataplanes ADD COLUMN labels jsonb DEFAULT '{}'::jsonb NOT NULL,
    ADD COLUMN reported_labels jsonb DEFAULT '{}'::jsonb NOT NULL;

CREATE TABLE public.dataplane_settings (
    workspace_id character varying(255) PRIMARY KEY,
    execution character varying(16) NOT NULL,
    selector jsonb DEFAULT '{}'::jsonb NOT NULL,
    updated_by character varying(255) NOT NULL,
    updated_at timestamp with time zone NOT NULL,
    CONSTRAINT ck_dataplane_settings_execution CHECK (execution = ANY (ARRAY['platform'::character varying, 'dataplanes'::character varying]))
);

ALTER TABLE public.dataplanes DROP COLUMN memory_total_bytes, DROP COLUMN memory_available_bytes,
    DROP COLUMN default_memory_bytes, DROP COLUMN cpus, DROP COLUMN capacity_at;

DROP INDEX public.ix_mcp_server_instances_dataplane_id;
ALTER TABLE public.mcp_server_instances DROP CONSTRAINT ck_mcp_server_instances_run_on_machine,
    DROP CONSTRAINT ck_mcp_server_instances_run_on, DROP COLUMN dataplane_id, DROP COLUMN run_on;
