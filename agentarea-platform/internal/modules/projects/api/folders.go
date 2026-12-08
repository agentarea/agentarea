package api

import (
	"context"
	"errors"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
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

// ErrNotWritable refuses a change to a folder its caller reads but may not change.
var ErrNotWritable = errors.New("You may read this folder but not change it") //nolint:staticcheck // the tool's answer

// FolderAccess admits a caller to the objects of one folder of its workspace.
type FolderAccess interface {
	// Authorize is nil when c may read the folder, and write it with write
	// set: ErrProjectNotFound when it may not read it or it is no folder of
	// c's workspace, ErrNotWritable when it reads it but may not write.
	Authorize(ctx context.Context, c authn.Caller, projectID string, write bool) error
	// FileURL is the API URL that downloads filePath, relative to the
	// folder, through the folder's own route.
	FileURL(ctx context.Context, c authn.Caller, projectID, filePath string) (string, error)
}
