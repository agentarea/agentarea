-- A machine is one identity with roles (ADR-0076): it hosts MCP workloads, runs harness turns, or
-- both, over its one socket, and says which in its hello along with the harnesses it can run. A
-- harness client names the one machine of its own workspace its turns run on; revoking the
-- machine unbinds it. Runner keys, the separate identity a harness runner held, are deleted.
-- Their column api_keys.client_id stays for pods of the previous release during a rolling
-- deploy; a later migration deletes any key such a pod still issued and drops it. No key with
-- client_id set authenticates meanwhile.

-- +goose Up
ALTER TABLE public.dataplanes ADD COLUMN roles jsonb DEFAULT '["mcp"]'::jsonb NOT NULL;
ALTER TABLE public.dataplanes ADD COLUMN harnesses jsonb DEFAULT '[]'::jsonb NOT NULL;

ALTER TABLE public.dataplanes ADD CONSTRAINT uq_dataplanes_workspace_id_id UNIQUE (workspace_id, id);
ALTER TABLE public.clients ADD COLUMN dataplane_id uuid;
-- The graph subject that bound the client to its machine; every use asks the graph again
-- whether it may still manage the machine.
ALTER TABLE public.clients ADD COLUMN dataplane_bound_by character varying(255);
ALTER TABLE public.clients ADD CONSTRAINT fk_clients_dataplane FOREIGN KEY (workspace_id, dataplane_id)
    REFERENCES public.dataplanes (workspace_id, id) ON DELETE SET NULL (dataplane_id);
CREATE INDEX ix_clients_dataplane_id ON public.clients (dataplane_id) WHERE dataplane_id IS NOT NULL;

DELETE FROM public.api_keys WHERE client_id IS NOT NULL;

-- +goose Down
DROP INDEX public.ix_clients_dataplane_id;
ALTER TABLE public.clients DROP COLUMN dataplane_bound_by;
ALTER TABLE public.clients DROP COLUMN dataplane_id;
ALTER TABLE public.dataplanes DROP CONSTRAINT uq_dataplanes_workspace_id_id;
ALTER TABLE public.dataplanes DROP COLUMN harnesses;
ALTER TABLE public.dataplanes DROP COLUMN roles;
