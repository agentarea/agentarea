-- An app's name in its links. Null for a connection that is not an app and for
-- an app published before this one: those open by id.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE public.connections ADD COLUMN slug character varying(120);
CREATE UNIQUE INDEX uq_connections_workspace_slug ON public.connections (workspace_id, slug) WHERE slug IS NOT NULL;

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE public.connections DROP COLUMN slug;
