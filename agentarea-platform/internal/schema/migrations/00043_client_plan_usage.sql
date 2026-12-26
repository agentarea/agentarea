-- How much of the subscription a harness client's CLI is signed in with is spent, as the CLI said
-- when a turn last ended: {"windows": [{"window_minutes", "used_percent", "resets_at"}], "read_at"}.

-- +goose Up
ALTER TABLE public.clients ADD COLUMN plan_usage jsonb;

-- +goose Down
ALTER TABLE public.clients DROP COLUMN plan_usage;
