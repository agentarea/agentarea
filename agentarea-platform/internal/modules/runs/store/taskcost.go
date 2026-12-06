package store

import (
	"context"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
)

// CostLine is what one kind of thing cost a task: a model or a tool, by who paid.
// Branch is the task itself, or the direct subtask whose tree the line came from.
type CostLine struct {
	Branch string
	Kind   string
	Name   string
	Payer  string
	// SubjectID is the model instance or the connection the line was paid for.
	SubjectID string
	Calls     int64
	Tokens    int64
	Amount    string
}

// TaskChild is a direct subtask.
type TaskChild struct {
	ID      string
	AgentID string
	Status  string
}

// TaskCost is the task's ledger in currency, subtasks included, grouped per
// branch, kind, name and payer. A superseded estimate is not counted.
func (Runs) TaskCost(ctx context.Context, s db.Session, taskID, currency string) ([]CostLine, error) {
	id, err := uuid.Parse(taskID)
	if err != nil {
		return nil, err
	}
	rows, err := New(s.Q()).TaskCostLines(ctx, TaskCostLinesParams{WorkspaceID: s.Workspace().ID(), Currency: text(currency), TaskID: id})
	if err != nil {
		return nil, err
	}
	out := make([]CostLine, len(rows))
	for i, r := range rows {
		out[i] = CostLine(r)
	}
	return out, nil
}

// TaskChildren lists the task's direct subtasks, oldest first.
func (Runs) TaskChildren(ctx context.Context, s db.Session, taskID string) ([]TaskChild, error) {
	id, err := nullUUID(taskID)
	if err != nil {
		return nil, err
	}
	rows, err := New(s.Q()).TaskChildren(ctx, TaskChildrenParams{TaskID: id, WorkspaceID: s.Workspace().ID()})
	if err != nil {
		return nil, err
	}
	out := make([]TaskChild, len(rows))
	for i, r := range rows {
		out[i] = TaskChild(r)
	}
	return out, nil
}

// ToolCalls is how often a tool ran in one branch, from the task's tool.result
// events: every call, paid or free.
type ToolCalls struct {
	Branch       string
	Tool         string
	Server       string
	ConnectionID string
	Calls        int64
	Failed       int64
}

// TaskToolCalls counts the tool calls of the task and its subtasks, grouped per
// branch as TaskCost groups its lines.
func (Runs) TaskToolCalls(ctx context.Context, s db.Session, taskID string) ([]ToolCalls, error) {
	id, err := uuid.Parse(taskID)
	if err != nil {
		return nil, err
	}
	rows, err := New(s.Q()).TaskToolCalls(ctx, TaskToolCallsParams{WorkspaceID: s.Workspace().ID(), TaskID: id})
	if err != nil {
		return nil, err
	}
	out := make([]ToolCalls, len(rows))
	for i, r := range rows {
		out[i] = ToolCalls(r)
	}
	return out, nil
}
