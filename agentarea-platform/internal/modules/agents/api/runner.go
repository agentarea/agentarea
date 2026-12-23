package api

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
)

// RunnerClient is a client as its runner's socket reads it.
type RunnerClient struct {
	ID          string
	WorkspaceID string
	Kind        string
	// Runner: Kind is one a runner serves (RUNNER_KINDS).
	Runner       bool
	DefaultModel string
	AllowDomains []string
	Sandbox      bool
	// DataplaneID is the machine the client's turns run on; empty when none.
	DataplaneID string
	// DataplaneBoundBy is the graph subject that bound it there, whom every use asks the graph
	// about again: it must still manage the machine.
	DataplaneBoundBy string
}

// RunnerModel is one model a runner's CLI reported on hello.
type RunnerModel struct {
	Name             string   `json:"name"`
	ReasoningLevels  []string `json:"reasoning_levels"`
	DefaultReasoning *string  `json:"default_reasoning"`
}

// RunnerAgent is what a runner's turn takes from its agent: the reasoning
// level and the instructions (the agent's instruction, then each skill's SKILL.md).
type RunnerAgent struct {
	ReasoningEffort string
	Instructions    string
}

// RunnerClients is what the runs module's runner socket reads and writes of clients.
type RunnerClients interface {
	// Client is the workspace's client, false when it has none.
	Client(ctx context.Context, ws scope.Workspace, clientID string) (RunnerClient, bool, error)
	// RecordHello stores the models when models is not nil, and defaultModel
	// when it is set and the client has none.
	RecordHello(ctx context.Context, ws scope.Workspace, clientID string, models []RunnerModel, defaultModel string) error
	// Agent returns ErrNotFound when the workspace has no such agent.
	Agent(ctx context.Context, ws scope.Workspace, agentID string) (RunnerAgent, error)
	// OnMachine are the workspace's clients bound to machineID, oldest first.
	OnMachine(ctx context.Context, ws scope.Workspace, machineID string) ([]RunnerClient, error)
}

// MachineClients unbinds the clients bound to a machine its workspace revokes, in the revoke's transaction.
type MachineClients interface {
	// UnbindMachine returns the ids of the clients it unbound.
	UnbindMachine(ctx context.Context, s db.Session, machineID string) ([]string, error)
}
