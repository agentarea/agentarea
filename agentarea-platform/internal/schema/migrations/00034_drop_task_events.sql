-- The legacy event log (ADR-0042). The task log, task_conversation_entries, holds a task's events
-- since 2026-10-19 and nothing has written or read this table since the release before this one.
-- Events of tasks that ran before the log go with it: the ADR backfills none.

-- +goose Up
DROP TABLE public.task_events;

-- +goose Down
CREATE TABLE public.task_events (
    id uuid NOT NULL CONSTRAINT task_events_pkey PRIMARY KEY,
    task_id uuid NOT NULL,
    event_type character varying(50) NOT NULL,
    "timestamp" timestamp with time zone DEFAULT now() NOT NULL,
    data jsonb NOT NULL,
    event_metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    workspace_id character varying(255) NOT NULL,
    created_by character varying(255) NOT NULL
);
CREATE INDEX idx_task_events_data_gin ON public.task_events USING gin (data);
CREATE INDEX idx_task_events_event_type ON public.task_events USING btree (event_type);
CREATE INDEX idx_task_events_task_id_timestamp ON public.task_events USING btree (task_id, "timestamp");
CREATE INDEX idx_task_events_workspace_id ON public.task_events USING btree (workspace_id);
CREATE INDEX ix_task_events_task_id_event_type ON public.task_events USING btree (task_id, event_type);
