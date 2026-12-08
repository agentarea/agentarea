-- An invitation carries what the person reaches once they accept: the whole
-- workspace (every member's baseline, the default), or only the folders named
-- in grants, each to view or to edit:
-- [{"project_id": "<uuid>", "role": "viewer" | "editor"}].

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE public.workspace_invitations ADD COLUMN grants jsonb DEFAULT '[]'::jsonb NOT NULL;
ALTER TABLE public.workspace_invitations ADD COLUMN whole_workspace boolean DEFAULT true NOT NULL;

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE public.workspace_invitations DROP COLUMN whole_workspace;
ALTER TABLE public.workspace_invitations DROP COLUMN grants;
