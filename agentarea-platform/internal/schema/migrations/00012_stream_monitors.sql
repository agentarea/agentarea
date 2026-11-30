-- A monitor is a run's subscription to a stream: each matching event is queued
-- into the run named by task_id while it runs, and the subscription goes with
-- the run.

-- +goose Up
ALTER TABLE public.stream_subscriptions ADD COLUMN task_id uuid;
ALTER TABLE public.stream_subscriptions ADD CONSTRAINT ck_stream_subscriptions_monitor
    CHECK ((((kind)::text <> 'monitor'::text) OR (task_id IS NOT NULL)));
CREATE INDEX ix_stream_subscriptions_task_id ON public.stream_subscriptions (workspace_id, task_id)
    WHERE task_id IS NOT NULL;

-- +goose Down
DROP INDEX public.ix_stream_subscriptions_task_id;
ALTER TABLE public.stream_subscriptions DROP CONSTRAINT ck_stream_subscriptions_monitor;
ALTER TABLE public.stream_subscriptions DROP COLUMN task_id;
