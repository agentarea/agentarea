-- A person an operator shut out (agentarea block-user). Authentication reads it on every request:
-- a session or OAuth token already issued stays valid by its signature until it expires.

-- +goose Up
CREATE TABLE public.blocked_users (
    user_id character varying(255) PRIMARY KEY,
    reason text NOT NULL,
    blocked_at timestamp without time zone NOT NULL
);

-- +goose Down
DROP TABLE public.blocked_users;
