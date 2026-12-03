package api

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
)

// Folder is a project as access shows it: a name in a tree.
type Folder struct {
	ID       string
	Name     string
	ParentID *string
}

// Folders is what the access routes read of a workspace's projects.
type Folders interface {
	// Named is the workspace's folders among ids, by id; an id that is no
	// folder of ws is left out.
	Named(ctx context.Context, ws scope.Workspace, ids []string) (map[string]Folder, error)
	// Ancestors are the folders above id, nearest first; the walk ends at the
	// top or at a folder that is gone.
	Ancestors(ctx context.Context, ws scope.Workspace, id string) ([]Folder, error)
}
