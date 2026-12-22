-- A connection may run one copy of its MCP server per task (json_spec.per_task). A copy is a
-- runtime row of its own id that names its connection and task; the connection's own row keeps
-- the connection's id and names none. The key to mcp_server_instances therefore moves to
-- connection_id, and a trigger deletes the connection's own row with it.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE public.mcp_runtime_instances
    ADD COLUMN connection_id uuid CONSTRAINT fk_mcp_runtime_instances_connection_id REFERENCES public.mcp_server_instances (id) ON DELETE CASCADE,
    ADD COLUMN task_id text,
    ADD CONSTRAINT ck_mcp_runtime_instances_copy CHECK ((connection_id IS NULL) = (task_id IS NULL)),
    DROP CONSTRAINT mcp_runtime_instances_instance_id_fkey;
CREATE INDEX ix_mcp_runtime_instances_connection_id ON public.mcp_runtime_instances (connection_id) WHERE connection_id IS NOT NULL;
CREATE INDEX ix_mcp_runtime_instances_task_id ON public.mcp_runtime_instances (task_id) WHERE task_id IS NOT NULL;

-- +goose StatementBegin
CREATE FUNCTION public.mcp_runtime_instance_follows_connection() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM public.mcp_runtime_instances WHERE instance_id = OLD.id;
    RETURN OLD;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER mcp_runtime_instance_follows_connection AFTER DELETE ON public.mcp_server_instances
    FOR EACH ROW EXECUTE FUNCTION public.mcp_runtime_instance_follows_connection();

-- +goose Down
DROP TRIGGER mcp_runtime_instance_follows_connection ON public.mcp_server_instances;
DROP FUNCTION public.mcp_runtime_instance_follows_connection();
DELETE FROM public.mcp_runtime_instances r
WHERE r.connection_id IS NOT NULL OR NOT EXISTS (SELECT 1 FROM public.mcp_server_instances i WHERE i.id = r.instance_id);
ALTER TABLE public.mcp_runtime_instances
    DROP COLUMN connection_id, DROP COLUMN task_id,
    ADD CONSTRAINT mcp_runtime_instances_instance_id_fkey FOREIGN KEY (instance_id) REFERENCES public.mcp_server_instances (id) ON DELETE CASCADE;
