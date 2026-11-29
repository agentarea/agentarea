-- Removing a member keeps or stops what they own. A trigger kept running names
-- who chose to keep it and when, so the fire-time check on its creator lets it
-- fire after they are gone; a stream source stopped with the rest stops
-- polling and refuses webhooks.
--
-- workspace_member_removals keeps each member's latest removal: a removal's handler retried
-- after the member came back and was removed again acts only on the latest one.
--
-- A trigger whose creator already left (not the workspace's owner, no
-- membership row) kept firing until now; it is marked kept with no kept_by,
-- as a removal from before the choice existed is read as keep.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE public.triggers ADD COLUMN kept_by character varying(255);
ALTER TABLE public.triggers ADD COLUMN kept_at timestamp without time zone;
ALTER TABLE public.stream_sources ADD COLUMN stopped_at timestamp with time zone;
CREATE INDEX ix_stream_sources_workspace_created_by ON public.stream_sources (workspace_id, created_by);
CREATE TABLE public.workspace_member_removals (
    workspace_id character varying(255) NOT NULL,
    user_id character varying(255) NOT NULL,
    event_id uuid NOT NULL,
    removed_at timestamp without time zone NOT NULL,
    CONSTRAINT pk_workspace_member_removals PRIMARY KEY (workspace_id, user_id)
);
UPDATE public.triggers t SET kept_at = (now() AT TIME ZONE 'UTC')
WHERE NOT EXISTS (SELECT 1 FROM public.workspace_memberships m
        WHERE m.workspace_id = t.workspace_id AND m.user_id = t.created_by)
  AND t.created_by <> COALESCE((SELECT w.owner_user_id FROM public.workspaces w WHERE w.id = t.workspace_id), t.workspace_id);

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP TABLE public.workspace_member_removals;
DROP INDEX public.ix_stream_sources_workspace_created_by;
ALTER TABLE public.stream_sources DROP COLUMN stopped_at;
ALTER TABLE public.triggers DROP COLUMN kept_at;
ALTER TABLE public.triggers DROP COLUMN kept_by;
