-- Removing a member keeps or stops what they own. A trigger kept running names
-- who chose to keep it and when, so the fire-time check on its creator lets it
-- fire; a stream source stopped with the rest stops polling and refuses webhooks.

-- +goose Up
ALTER TABLE public.triggers ADD COLUMN kept_by character varying(255);
ALTER TABLE public.triggers ADD COLUMN kept_at timestamp without time zone;
ALTER TABLE public.stream_sources ADD COLUMN stopped_at timestamp with time zone;

-- +goose Down
ALTER TABLE public.stream_sources DROP COLUMN stopped_at;
ALTER TABLE public.triggers DROP COLUMN kept_at;
ALTER TABLE public.triggers DROP COLUMN kept_by;
