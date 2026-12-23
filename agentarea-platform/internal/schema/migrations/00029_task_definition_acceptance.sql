-- A saved task may name an acceptance check: another agent reads the result's files and says pass
-- or fail, and a run started from the task carries it. NULL is no check. The object is
-- {"agent_id": <uuid>, "repairs": <int>}.

-- +goose Up
ALTER TABLE public.task_definitions ADD COLUMN acceptance jsonb;

-- +goose Down
ALTER TABLE public.task_definitions DROP COLUMN acceptance;
