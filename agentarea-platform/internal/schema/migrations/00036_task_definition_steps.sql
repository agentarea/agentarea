-- A saved task may be made of steps, each run before the task's own agent and after the steps it
-- names. NULL is a task without steps. The array holds {"key": <text>, "after": [<key>, ...]}
-- objects, each with either "task_definition_id", another saved task, or "agent_id" and
-- "description" with optional "parameters" and "acceptance".

-- +goose Up
ALTER TABLE public.task_definitions ADD COLUMN steps jsonb;

-- +goose Down
ALTER TABLE public.task_definitions DROP COLUMN steps;
