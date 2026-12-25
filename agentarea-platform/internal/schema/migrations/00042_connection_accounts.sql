-- An API connection works through one account of the workspace, or through an account of each of an
-- app's end users (accounts = 'end_user', ADR-0084). Then the connection's own auth config keeps the
-- OAuth client alone, and each end user's sign-in is an auth config of its own behind a row here.
-- end_user_id is the app's name for the person, as a task's end_user_id. A pending account is one the
-- app has not confirmed yet: nothing calls through it.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE public.connections
    ADD COLUMN accounts character varying(16) DEFAULT 'workspace' NOT NULL,
    ADD CONSTRAINT ck_connections_accounts CHECK (accounts = 'workspace' OR (accounts = 'end_user' AND kind = 'openapi'));

CREATE TABLE public.connection_accounts (
    id uuid PRIMARY KEY,
    workspace_id character varying(255) NOT NULL,
    connection_id uuid NOT NULL REFERENCES public.connections (id) ON DELETE CASCADE,
    end_user_id character varying(256) NOT NULL,
    auth_config_id uuid NOT NULL REFERENCES public.mcp_auth_configs (id) ON DELETE CASCADE,
    label text,
    status character varying(32) NOT NULL,
    created_at timestamp without time zone NOT NULL,
    updated_at timestamp without time zone NOT NULL,
    CONSTRAINT ck_connection_accounts_status CHECK (status IN ('pending', 'active', 'reauth_required'))
);
CREATE INDEX ix_connection_accounts_end_user ON public.connection_accounts (connection_id, end_user_id);
CREATE UNIQUE INDEX uq_connection_accounts_auth_config ON public.connection_accounts (auth_config_id);

-- +goose Down
DROP TABLE public.connection_accounts;
ALTER TABLE public.connections DROP COLUMN accounts;
