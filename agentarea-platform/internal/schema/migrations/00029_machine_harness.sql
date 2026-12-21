-- A machine is one identity with roles (ADR-0076): it hosts MCP workloads, runs harness turns, or
-- both, over its one socket, and says which in its hello along with the harnesses it can run. A
-- harness client names the one machine its turns run on; revoking the machine unbinds it. Runner
-- keys, the separate identity a harness runner held, are gone with their column.

-- +goose Up
ALTER TABLE public.dataplanes ADD COLUMN roles jsonb DEFAULT '["mcp"]'::jsonb NOT NULL;
ALTER TABLE public.dataplanes ADD COLUMN harnesses jsonb DEFAULT '[]'::jsonb NOT NULL;

ALTER TABLE public.clients ADD COLUMN dataplane_id uuid REFERENCES public.dataplanes(id) ON DELETE SET NULL;
CREATE INDEX ix_clients_dataplane_id ON public.clients (dataplane_id) WHERE dataplane_id IS NOT NULL;

DELETE FROM public.api_keys WHERE client_id IS NOT NULL;
DROP INDEX public.ix_api_keys_client_id;
ALTER TABLE public.api_keys DROP COLUMN client_id;

-- +goose Down
ALTER TABLE public.api_keys ADD COLUMN client_id uuid REFERENCES public.clients(id) ON DELETE CASCADE;
CREATE INDEX ix_api_keys_client_id ON public.api_keys USING btree (client_id);
DROP INDEX public.ix_clients_dataplane_id;
ALTER TABLE public.clients DROP COLUMN dataplane_id;
ALTER TABLE public.dataplanes DROP COLUMN harnesses;
ALTER TABLE public.dataplanes DROP COLUMN roles;
