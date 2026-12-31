-- An archived workspace admits nobody and starts nothing; its rows, files and grants stay, so
-- restoring it is clearing archived_at. Authentication asks for it on every request.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE public.workspaces ADD COLUMN archived_at timestamp with time zone;
ALTER TABLE public.workspaces ADD COLUMN archived_by character varying(255);

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE public.workspaces DROP COLUMN archived_by;
ALTER TABLE public.workspaces DROP COLUMN archived_at;
