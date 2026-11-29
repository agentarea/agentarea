package api

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
)

// WorkspaceOwners reads who owns a workspace (workspaces.owner_user_id).
type WorkspaceOwners interface {
	// Owner is the owner's user id; false when no such workspace exists.
	Owner(ctx context.Context, workspaceID string) (string, bool, error)
}

// Memberships reads from the database whether someone belongs to a workspace, through q: the
// caller's transaction, so a read never comes from a replica behind it.
type Memberships interface {
	// Belongs is whether userID owns workspaceID or holds a membership row in it: what a
	// removal ends and FinishRemoval checks before taking the membership out of the graph.
	Belongs(ctx context.Context, q db.Querier, workspaceID, userID string) (bool, error)
	// Ended is whether e still stands in s's workspace: the member has not come back, and e is
	// their latest removal from it. A removal's handler acts only then.
	Ended(ctx context.Context, s db.Session, e MembershipEnded) (bool, error)
}
