-- A person takes a blocked task off the inbox without changing the task: it stays blocked and
-- in its history. A task that blocks again after a reply ends later than it was dismissed, so it
-- is back in the inbox.

-- +goose Up
ALTER TABLE public.tasks ADD COLUMN inbox_dismissed_at timestamp without time zone;
ALTER TABLE public.tasks ADD COLUMN inbox_dismissed_by character varying(255);

-- +goose Down
ALTER TABLE public.tasks DROP COLUMN inbox_dismissed_by;
ALTER TABLE public.tasks DROP COLUMN inbox_dismissed_at;
