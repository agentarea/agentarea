-- What a person keeps in their own sidebar of one workspace, in the order they keep it. A pin names
-- what it keeps by kind and reference; one that no longer resolves is left out when the sidebar draws.

-- +goose Up
CREATE TABLE public.sidebar_pins (
    workspace_id character varying(255) NOT NULL,
    user_id character varying(255) NOT NULL,
    kind character varying(32) NOT NULL,
    ref character varying(512) NOT NULL,
    "position" integer NOT NULL,
    created_at timestamp without time zone NOT NULL,
    PRIMARY KEY (workspace_id, user_id, kind, ref)
);

-- +goose Down
DROP TABLE public.sidebar_pins;
