package api

import (
	"context"
	"fmt"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
)

// WorkspaceArchivedEvent is the outbox event archiving a workspace queues; runs cancels what the
// workspace has not finished.
const (
	WorkspaceArchivedEvent = "workspace.archived"
	WorkspaceAggregate     = "workspace"
)

// WorkspaceArchivedData is the event data of workspaceID archived by userID.
func WorkspaceArchivedData(workspaceID, userID string) map[string]any {
	return map[string]any{
		"workspace_id": workspaceID, "archived_by": userID,
		"aggregate_id": workspaceID, "aggregate_type": WorkspaceAggregate,
	}
}

// ArchivedWorkspaceOf is the workspace a WorkspaceArchivedEvent names.
func ArchivedWorkspaceOf(e events.Envelope) (string, error) {
	ws, _ := e.Data["workspace_id"].(string)
	if ws == "" {
		return "", fmt.Errorf("%s %s: workspace_id is required", WorkspaceArchivedEvent, e.EventID)
	}
	return ws, nil
}

// WorkspaceArchive says whether a workspace is archived now, read on the caller's querier.
type WorkspaceArchive interface {
	Archived(ctx context.Context, q db.Querier, workspaceID string) (bool, error)
}
