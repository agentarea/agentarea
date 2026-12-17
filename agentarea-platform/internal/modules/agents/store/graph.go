package store

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
)

// GraphAgent is an agent as a graph migration reads it: its workspace and stored tools.
type GraphAgent struct {
	ID, WorkspaceID string
	Tools           []byte
}

// AllForGraph is every workspace's agents with their stored tools.
func (Agents) AllForGraph(ctx context.Context, q db.Querier) ([]GraphAgent, error) {
	rows, err := New(q).AllAgentsForGraph(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]GraphAgent, len(rows))
	for i, r := range rows {
		out[i] = GraphAgent{ID: r.ID.String(), WorkspaceID: r.WorkspaceID, Tools: r.Tools}
	}
	return out, nil
}
