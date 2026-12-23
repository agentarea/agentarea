package api

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
)

// Agent statuses (AgentStatus).
const (
	StatusActive   = "active"
	StatusArchived = "archived"
)

// Standing is what a module acting without a caller reads of an agent and its
// saved tasks: a trigger checks its agent still stands and loads its saved task.
// An id that is not a UUID names nothing.
type Standing interface {
	// AgentStatus is the status of the workspace's agent; false when it has none.
	AgentStatus(ctx context.Context, ws scope.Workspace, id string) (string, bool, error)
	// TaskDefinition is the workspace's saved task; false when it has none.
	TaskDefinition(ctx context.Context, ws scope.Workspace, id string) (TaskDef, bool, error)
}

// The platform tool that runs any saved task by its id.
const (
	TaskDefsToolset  = "agentarea/task_definitions"
	TaskDefsRun      = "run"
	TaskDefsRunCarry = "task_definitions_run"
)

// SavedTaskNames are the names a policy rule may give a call of the tool that runs saved tasks:
// task:<id> of the one it names and agent:<id> of the agent that runs it. The arguments are read as
// the tool reads them. None when they name no saved task of the workspace, which the tool refuses.
func SavedTaskNames(ctx context.Context, st Standing, ws scope.Workspace, args json.RawMessage) ([]string, error) {
	var in struct {
		DefinitionID string `json:"definition_id"`
	}
	if json.Unmarshal(args, &in) != nil {
		return nil, nil
	}
	id, err := uuid.Parse(in.DefinitionID)
	if err != nil {
		return nil, nil
	}
	d, ok, err := st.TaskDefinition(ctx, ws, id.String())
	if err != nil || !ok {
		return nil, err
	}
	return []string{"task:" + d.ID, "agent:" + d.AgentID}, nil
}
