-- Why a workspace file changed, and where the version it replaced is kept,
-- so its history can say the one and bring back the other. Null for changes
-- recorded before this and for those that replaced nothing.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE public.artifact_events ADD COLUMN reason text, ADD COLUMN previous_path text;

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE public.artifact_events DROP COLUMN reason, DROP COLUMN previous_path;
