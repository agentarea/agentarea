-- An MCP connection says where it runs (ADR-0077): on the platform, on one machine it names, or
-- on any of its workspace's machines with the memory for it. A revoked machine keeps its row, so
-- the reference holds no cascade: the connection errors on start until it names another
-- placement. The workspace lives on connections, out of the reference's reach: the service
-- refuses a machine of another workspace when the connection names it and at every start.
-- A machine reports its memory and CPUs in its hello and while connected. A workload bound to a
-- machine holds the memory placement committed to it there (NULL: the machine's default limit).
-- The workspace-wide execution setting becomes each container connection's own: a workspace
-- that ran its workloads on its machines runs every docker and command connection on any of
-- them. The labels that narrowed it select nothing now.
-- dataplane_settings, dataplanes.labels, dataplanes.reported_labels and
-- dataplane_join_tokens.labels are read by no code from this release on, and stay while pods of
-- the previous release run; a later migration drops them.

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

ALTER TABLE public.mcp_runtime_instances ADD COLUMN memory_bytes bigint;

UPDATE public.mcp_server_instances i SET run_on = 'machines'
FROM public.connections c, public.dataplane_settings s
WHERE c.id = i.id AND s.workspace_id = c.workspace_id AND s.execution = 'dataplanes' AND i.transport IN ('docker', 'command');

-- +goose Down
-- A workspace with any connection on its machines runs all of its workloads there again: a
-- workload its owner kept off the platform stays off it.
INSERT INTO public.dataplane_settings (workspace_id, execution, selector, updated_by, updated_at)
SELECT DISTINCT c.workspace_id, 'dataplanes', '{}'::jsonb, 'migration', now()
FROM public.mcp_server_instances i JOIN public.connections c ON c.id = i.id WHERE i.run_on <> 'platform'
ON CONFLICT (workspace_id) DO UPDATE SET execution = 'dataplanes', updated_by = 'migration', updated_at = now();

ALTER TABLE public.mcp_runtime_instances DROP COLUMN memory_bytes;

ALTER TABLE public.dataplanes DROP COLUMN memory_total_bytes, DROP COLUMN memory_available_bytes,
    DROP COLUMN default_memory_bytes, DROP COLUMN cpus, DROP COLUMN capacity_at;

DROP INDEX public.ix_mcp_server_instances_dataplane_id;
ALTER TABLE public.mcp_server_instances DROP CONSTRAINT ck_mcp_server_instances_run_on_machine,
    DROP CONSTRAINT ck_mcp_server_instances_run_on, DROP COLUMN dataplane_id, DROP COLUMN run_on;
