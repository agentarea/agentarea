-- The record that the objects MCP apps wrote before mcp_storage_objects
-- existed are in it. The mcp role imports them once, under an advisory lock,
-- and its storage API answers nothing until this row exists: an object it does
-- not index yet is not absent, and an app that took a 404 for absence would
-- start over on an empty database.

-- +goose Up
CREATE TABLE public.mcp_storage_import (
    done boolean PRIMARY KEY DEFAULT true CHECK (done),
    imported_at timestamp with time zone DEFAULT now() NOT NULL
);

-- +goose Down
DROP TABLE public.mcp_storage_import;
