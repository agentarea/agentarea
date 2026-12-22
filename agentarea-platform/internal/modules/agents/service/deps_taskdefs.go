package service

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
)

// TaskDefTriggers counts the triggers that run a saved task (streams module, TriggerRepository.count).
type TaskDefTriggers interface {
	CountByTaskDefinition(ctx context.Context, ws scope.Workspace, definitionID string) (int64, error)
}

// TaskDefRun is the run a saved task starts: RunCreate plus its provenance.
type TaskDefRun struct {
	DefinitionID string
	AgentID      string
	Description  string
	// Parameters are the saved ones with the call's merged over them.
	Parameters wirejson.Object
	// CreatedVia is "api" or "mcp".
	CreatedVia string
	// Acceptance is the check of the run's result; nil for none.
	Acceptance *TaskAcceptance
	// Steps run before AgentID; nil for none.
	Steps []api.ResolvedTaskStep
}

// TaskAcceptance is the saved task's check: the agent that reads the result and how many repairs the executor gets.
type TaskAcceptance = api.TaskAcceptance

// TaskDefRunner starts runs (runs module, TaskService.start_run).
type TaskDefRunner interface {
	// Start returns the TaskResponse body; its refusals are errors the module's
	// error mapping renders (404 agent, 422 policy or model, 409 archived).
	Start(ctx context.Context, c authn.Caller, run TaskDefRun) (any, error)
}

// TaskDefPorts are the task definition routes' own ports; a nil port answers 501 where it is needed.
type TaskDefPorts struct {
	Triggers TaskDefTriggers
	Runner   TaskDefRunner
}
