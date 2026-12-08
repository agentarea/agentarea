-- A folder's link: whoever signs in through it joins the folder with the roles the link gives.
-- A folder has at most one link that admits; turning a link off or resetting it keeps the row,
-- so an agent already connected by its address still reaches the workspace.

-- +goose Up
CREATE TABLE public.folder_links (
    id uuid PRIMARY KEY,
    workspace_id character varying(255) NOT NULL,
    project_id uuid NOT NULL,
    token character varying(64) NOT NULL UNIQUE,
    role character varying(32) NOT NULL,
    app_role character varying(32),
    email_domain character varying(255),
    created_by character varying(255) NOT NULL,
    created_at timestamp without time zone NOT NULL,
    revoked_at timestamp without time zone
);
CREATE UNIQUE INDEX ux_folder_links_admitting ON public.folder_links (project_id) WHERE revoked_at IS NULL;
CREATE INDEX ix_folder_links_workspace_id ON public.folder_links (workspace_id);

-- +goose Down
DROP TABLE public.folder_links;
