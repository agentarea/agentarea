package api

import (
	"context"
	"encoding/json"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
)

// TaskDef is task_definitions_toolset._output.
type TaskDef struct {
	ID          string
	Name        string
	Description string
	AgentID     string
	// Parameters is the stored parameters object.
	Parameters json.RawMessage
	CreatedBy  string
	UpdatedAt  time.Time
	// Acceptance is the check of each run's result; nil when the task has none.
	Acceptance *TaskAcceptance
}

// TaskAcceptance names the agent that checks a run's result and how many times the executor may
// continue after a failed check.
type TaskAcceptance struct {
	AgentID string `json:"agent_id"`
	Repairs int    `json:"repairs"`
}

// DecodeTaskAcceptance reads the stored acceptance; nil for none.
func DecodeTaskAcceptance(raw []byte) (*TaskAcceptance, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var a TaskAcceptance
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, err
	}
	return &a, nil
}

// TaskDefs is what the platform MCP task_definitions toolset
// (tools/task_definitions_toolset.py) calls; refusals are errors whose text
// is what the toolset reports.
type TaskDefs interface {
	List(ctx context.Context, c authn.Caller, agentID *string, limit int) ([]TaskDef, error)
	// Get returns ErrNotFound for an unknown saved task.
	Get(ctx context.Context, c authn.Caller, definitionID string) (TaskDef, error)
	// Create takes a TaskDefinitionCreate document.
	Create(ctx context.Context, c authn.Caller, taskDefinitionCreate json.RawMessage) (TaskDef, error)
	// Run starts a run (created_via "mcp") and returns the TaskResponse body the runs module made.
	Run(ctx context.Context, c authn.Caller, definitionID string, parameters json.RawMessage) (any, error)
}
