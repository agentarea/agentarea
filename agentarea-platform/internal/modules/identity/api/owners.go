package api

import "context"

// WorkspaceOwners reads who owns a workspace (workspaces.owner_user_id).
type WorkspaceOwners interface {
	// Owner is the owner's user id; false when no such workspace exists.
	Owner(ctx context.Context, workspaceID string) (string, bool, error)
}

// Memberships reads from the database whether someone belongs to a workspace.
type Memberships interface {
	// Belongs is whether userID owns workspaceID or holds a membership row in it: what a
	// removal ends and FinishRemoval checks before taking the membership out of the graph.
	Belongs(ctx context.Context, workspaceID, userID string) (bool, error)
}
