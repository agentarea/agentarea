-- A personal machine is one member's own computer, joined without a workspace admin: only its
-- owner's harness turns run on it. owner_id is null on a machine of the workspace. A personal
-- join token admits one such machine, for whoever created it.

-- +goose Up
ALTER TABLE public.dataplanes ADD COLUMN owner_id character varying(255);
ALTER TABLE public.dataplane_join_tokens ADD COLUMN personal boolean DEFAULT false NOT NULL;

-- +goose Down
-- Without its owner a personal machine would read as the workspace's, open to every admin's work.
UPDATE public.dataplanes SET revoked_at = COALESCE(revoked_at, now()) WHERE owner_id IS NOT NULL;
UPDATE public.dataplane_join_tokens SET revoked_at = COALESCE(revoked_at, now()) WHERE personal;
ALTER TABLE public.dataplane_join_tokens DROP COLUMN personal;
ALTER TABLE public.dataplanes DROP COLUMN owner_id;
