-- An MCP connection names the machine it runs on, or none for the platform (ADR-0077). The
-- workspace-wide execution setting and the labels placement selected machines by are gone.
-- A revoked machine keeps its row, so the reference holds no cascade: the connection errors on
-- start until it names another machine or none.

-- +goose Up
ALTER TABLE public.mcp_server_instances ADD COLUMN dataplane_id uuid
    CONSTRAINT fk_mcp_server_instances_dataplane_id REFERENCES public.dataplanes (id);
CREATE INDEX ix_mcp_server_instances_dataplane_id ON public.mcp_server_instances (dataplane_id) WHERE dataplane_id IS NOT NULL;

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

DROP INDEX public.ix_mcp_server_instances_dataplane_id;
ALTER TABLE public.mcp_server_instances DROP COLUMN dataplane_id;
