-- The files an MCP server keeps between runs (json_spec.state) may hold logins. Each row is one
-- sealed object in the deployment's store: the files of one connection's server as one machine
-- ran it (dataplane_id, the nil uuid for the platform) with one image, command and environment
-- (code). A start anywhere else, or of anything else, gets none of them. NULL is not decided
-- yet: uploaded files, or files kept before this table, belong to the first start.
-- A row is deleted with its object once it expires or its connection is gone; it has no foreign
-- key so that it outlives the connection until then.

-- +goose Up
CREATE TABLE public.mcp_kept_files (
    id uuid PRIMARY KEY,
    connection_id uuid NOT NULL,
    workspace_id character varying NOT NULL,
    dataplane_id uuid,
    code text,
    active boolean DEFAULT false NOT NULL,
    expires_at timestamp with time zone NOT NULL
);
CREATE INDEX ix_mcp_kept_files_connection_id ON public.mcp_kept_files (connection_id);
CREATE INDEX ix_mcp_kept_files_expires_at ON public.mcp_kept_files (expires_at);
CREATE UNIQUE INDEX uq_mcp_kept_files_origin ON public.mcp_kept_files (connection_id, dataplane_id, code) WHERE active;

-- Until now a connection had one object, named by its id.
INSERT INTO public.mcp_kept_files (id, connection_id, workspace_id, dataplane_id, active, expires_at)
SELECT i.id, i.id, c.workspace_id, CASE WHEN i.run_on = 'machine' THEN i.dataplane_id END, true, now() + interval '30 days'
FROM public.mcp_server_instances i JOIN public.connections c ON c.id = i.id
WHERE i.transport IN ('docker', 'command');

-- +goose Down
DROP TABLE public.mcp_kept_files;
