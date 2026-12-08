package store

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
)

// CountRunning counts the tasks of the given workspaces that run or are
// about to: not one waiting on a person, scheduled for later or ended.
func CountRunning(ctx context.Context, q db.Querier, workspaceIDs []string) (int, error) {
	return db.CountOne(ctx, q, `SELECT count(*) FROM tasks
		WHERE workspace_id = ANY($1::text[]) AND status IN ('pending', 'submitted', 'running')`, workspaceIDs)
}
