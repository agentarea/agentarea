-- A connection's kind is held by the schema, not only told by it (ADR-0071):
-- each kind's detail row is keyed by (id, kind) to its connection, so a
-- connection has at most one detail row and only of its own kind, and a
-- connection committed without its detail row is refused. An auth config a
-- connection minted names that connection by one column, whatever its kind.

-- +goose Up
SET LOCAL lock_timeout = '5s';

ALTER TABLE public.connections
    ADD CONSTRAINT connections_id_kind_key UNIQUE (id, kind);

ALTER TABLE public.mcp_server_instances
    ADD COLUMN kind character varying(16) DEFAULT 'mcp' NOT NULL,
    ADD CONSTRAINT ck_mcp_server_instances_kind CHECK (kind = 'mcp'),
    DROP CONSTRAINT mcp_server_instances_id_fkey,
    ADD CONSTRAINT mcp_server_instances_connection_fkey FOREIGN KEY (id, kind)
        REFERENCES public.connections(id, kind) ON DELETE CASCADE;

ALTER TABLE public.openapi_connections
    ADD COLUMN kind character varying(16) DEFAULT 'openapi' NOT NULL,
    ADD CONSTRAINT ck_openapi_connections_kind CHECK (kind = 'openapi'),
    DROP CONSTRAINT openapi_connections_id_fkey,
    ADD CONSTRAINT openapi_connections_connection_fkey FOREIGN KEY (id, kind)
        REFERENCES public.connections(id, kind) ON DELETE CASCADE;

-- +goose StatementBegin
CREATE FUNCTION public.connection_has_detail() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM public.connections WHERE id = NEW.id) THEN
        RETURN NULL;
    END IF;
    IF (NEW.kind = 'mcp' AND NOT EXISTS (SELECT 1 FROM public.mcp_server_instances WHERE id = NEW.id))
        OR (NEW.kind = 'openapi' AND NOT EXISTS (SELECT 1 FROM public.openapi_connections WHERE id = NEW.id)) THEN
        RAISE EXCEPTION 'connection % (%) has no detail row of its kind', NEW.id, NEW.kind
            USING ERRCODE = 'foreign_key_violation';
    END IF;
    RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER connections_have_detail
    AFTER INSERT ON public.connections
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION public.connection_has_detail();

ALTER TABLE public.mcp_auth_configs
    ADD COLUMN connection_id uuid,
    ADD CONSTRAINT mcp_auth_configs_connection_id_fkey FOREIGN KEY (connection_id)
        REFERENCES public.connections(id) ON DELETE CASCADE;
UPDATE public.mcp_auth_configs SET connection_id = coalesce(openapi_connection_id, mcp_instance_id)
WHERE openapi_connection_id IS NOT NULL OR mcp_instance_id IS NOT NULL;
ALTER TABLE public.mcp_auth_configs
    DROP CONSTRAINT ck_mcp_auth_configs_one_owner,
    DROP COLUMN openapi_connection_id,
    DROP COLUMN mcp_instance_id;
CREATE INDEX ix_mcp_auth_configs_connection_id ON public.mcp_auth_configs (connection_id);

-- +goose Down
SET LOCAL lock_timeout = '5s';

ALTER TABLE public.mcp_auth_configs
    ADD COLUMN openapi_connection_id uuid,
    ADD COLUMN mcp_instance_id uuid;
UPDATE public.mcp_auth_configs a
SET openapi_connection_id = CASE WHEN c.kind = 'openapi' THEN c.id END,
    mcp_instance_id = CASE WHEN c.kind = 'mcp' THEN c.id END
FROM public.connections c WHERE c.id = a.connection_id;
ALTER TABLE public.mcp_auth_configs
    DROP COLUMN connection_id,
    ADD CONSTRAINT ck_mcp_auth_configs_one_owner CHECK (((openapi_connection_id IS NULL) OR (mcp_instance_id IS NULL))),
    ADD CONSTRAINT mcp_auth_configs_mcp_instance_id_fkey FOREIGN KEY (mcp_instance_id)
        REFERENCES public.mcp_server_instances(id) ON DELETE CASCADE,
    ADD CONSTRAINT mcp_auth_configs_openapi_connection_id_fkey FOREIGN KEY (openapi_connection_id)
        REFERENCES public.openapi_connections(id) ON DELETE CASCADE;
CREATE INDEX ix_mcp_auth_configs_mcp_instance_id ON public.mcp_auth_configs (mcp_instance_id);
CREATE INDEX ix_mcp_auth_configs_openapi_connection_id ON public.mcp_auth_configs (openapi_connection_id);

DROP TRIGGER connections_have_detail ON public.connections;
DROP FUNCTION public.connection_has_detail();

ALTER TABLE public.openapi_connections
    DROP CONSTRAINT openapi_connections_connection_fkey,
    ADD CONSTRAINT openapi_connections_id_fkey FOREIGN KEY (id) REFERENCES public.connections(id) ON DELETE CASCADE,
    DROP COLUMN kind;
ALTER TABLE public.mcp_server_instances
    DROP CONSTRAINT mcp_server_instances_connection_fkey,
    ADD CONSTRAINT mcp_server_instances_id_fkey FOREIGN KEY (id) REFERENCES public.connections(id) ON DELETE CASCADE,
    DROP COLUMN kind;
ALTER TABLE public.connections
    DROP CONSTRAINT connections_id_kind_key;
