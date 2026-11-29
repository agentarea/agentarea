package store

import (
	"context"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
)

// NamedInstance is an MCP server instance carrying a name, as binding reads it.
type NamedInstance struct {
	ID        uuid.UUID
	CreatedBy string
	ManagedBy *string
}

// CreatedBy are the ids of the MCP server instances and OpenAPI connections userID added to the session's workspace.
func (Lookup) CreatedBy(ctx context.Context, s db.Session, userID string) ([]string, error) {
	ids, err := New(s.Q()).ConnectionsCreatedBy(ctx, ConnectionsCreatedByParams{WorkspaceID: s.Workspace().ID(), CreatedBy: userID})
	if err != nil {
		return nil, err
	}
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out, nil
}

// MCPInstancesNamed are the instances visible to the session's workspace named name, newest first.
func (Lookup) MCPInstancesNamed(ctx context.Context, s db.Session, name string) ([]NamedInstance, error) {
	rows, err := New(s.Q()).MCPInstancesNamed(ctx, MCPInstancesNamedParams{Name: name, WorkspaceID: s.Workspace().ID()})
	if err != nil {
		return nil, err
	}
	out := make([]NamedInstance, len(rows))
	for i, r := range rows {
		out[i] = NamedInstance{ID: r.ID, CreatedBy: r.CreatedBy, ManagedBy: fromText(r.ManagedBy)}
	}
	return out, nil
}
