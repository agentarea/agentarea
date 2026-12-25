-- A key that reaches only the workspace's models (/v1/workspaces/{workspace}/llm), to put in an app.

-- +goose Up
ALTER TABLE public.api_keys ADD COLUMN models_only boolean DEFAULT false NOT NULL;

-- +goose Down
ALTER TABLE public.api_keys DROP COLUMN models_only;
