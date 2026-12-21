-- The run whose files an MCP server keeps between runs (json_spec.state): the label of the
-- container that last started with them. Only that container's files are taken back; one that
-- never started, one replaced elsewhere, or one older than a push has another. NULL: none.

-- +goose Up
ALTER TABLE public.mcp_runtime_instances ADD COLUMN state_revision uuid;

-- +goose Down
ALTER TABLE public.mcp_runtime_instances DROP COLUMN state_revision;
