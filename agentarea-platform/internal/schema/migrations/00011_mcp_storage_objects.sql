-- MCP app storage: one row per object an instance holds. The row carries the
-- object's version (the ETag the API hands out) and where its immutable body
-- lives in the artifacts bucket; a conditional write is one statement on the
-- row, so the object store needs no conditional writes of its own. path is
-- byte-ordered, as S3 lists keys.

-- +goose Up
CREATE TABLE public.mcp_storage_objects (
    workspace_id character varying(255) NOT NULL,
    instance_id character varying(128) NOT NULL,
    path text COLLATE "C" NOT NULL,
    version text NOT NULL,
    size bigint NOT NULL,
    sha256 character(64) NOT NULL,
    content_type text NOT NULL,
    body_key text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    PRIMARY KEY (workspace_id, instance_id, path)
);

-- +goose Down
DROP TABLE public.mcp_storage_objects;
