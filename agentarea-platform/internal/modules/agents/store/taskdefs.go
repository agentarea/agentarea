package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
)

// TaskDefs is the task_definitions table.
type TaskDefs struct{}

// TaskDefRow is a task_definitions row; Parameters is the JSON as stored.
type TaskDefRow struct {
	ID          uuid.UUID
	CreatedAt   time.Time
	UpdatedAt   time.Time
	CreatedBy   string
	Name        string
	Description string
	AgentID     uuid.UUID
	Parameters  []byte
	// Acceptance is the stored JSON, nil when the definition has none.
	Acceptance []byte
	// Steps is the stored JSON, nil when the definition has none.
	Steps []byte
}

func taskDefRow(r TaskDefinition) TaskDefRow {
	return TaskDefRow{
		ID: r.ID, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time, CreatedBy: r.CreatedBy,
		Name: r.Name, Description: r.Description, AgentID: r.AgentID, Parameters: r.Parameters, Acceptance: r.Acceptance, Steps: r.Steps,
	}
}

// Insert writes a new definition.
func (TaskDefs) Insert(ctx context.Context, s db.Session, createdBy string, d TaskDefRow, now time.Time) error {
	return New(s.Q()).InsertTaskDef(ctx, InsertTaskDefParams{
		ID: d.ID, Now: naive(now), WorkspaceID: s.Workspace().ID(), CreatedBy: createdBy, Name: d.Name,
		Description: d.Description, AgentID: d.AgentID, Parameters: d.Parameters, Acceptance: d.Acceptance, Steps: d.Steps,
	})
}

// Get is the workspace's definition, false when it has none.
func (TaskDefs) Get(ctx context.Context, s db.Session, id uuid.UUID) (TaskDefRow, bool, error) {
	r, err := New(s.Q()).GetTaskDef(ctx, GetTaskDefParams{WorkspaceID: s.Workspace().ID(), ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return TaskDefRow{}, false, nil
	}
	if err != nil {
		return TaskDefRow{}, false, err
	}
	return taskDefRow(r), true, nil
}

// List is the workspace's definitions, newest first, of one agent when agent is set.
func (TaskDefs) List(ctx context.Context, s db.Session, agent *uuid.UUID, limit int32) ([]TaskDefRow, error) {
	var a uuid.NullUUID
	if agent != nil {
		a = uuid.NullUUID{UUID: *agent, Valid: true}
	}
	rows, err := New(s.Q()).ListTaskDefs(ctx, ListTaskDefsParams{WorkspaceID: s.Workspace().ID(), AgentID: a, RowLimit: limit})
	if err != nil {
		return nil, err
	}
	out := make([]TaskDefRow, len(rows))
	for i, r := range rows {
		out[i] = taskDefRow(r)
	}
	return out, nil
}

// Update writes the mutable columns of d.
func (TaskDefs) Update(ctx context.Context, s db.Session, d TaskDefRow, now time.Time) error {
	return New(s.Q()).UpdateTaskDef(ctx, UpdateTaskDefParams{
		Name: d.Name, Description: d.Description, AgentID: d.AgentID, Parameters: d.Parameters, Acceptance: d.Acceptance, Steps: d.Steps,
		Now: naive(now), WorkspaceID: s.Workspace().ID(), ID: d.ID,
	})
}

// TaskDefStepRow is a definition as a step of another runs it, with its agent's name and status.
type TaskDefStepRow = TaskDefsWithAgentsRow

// WithAgents are the workspace's definitions among ids, each with its agent.
func (TaskDefs) WithAgents(ctx context.Context, s db.Session, ids []uuid.UUID) (map[uuid.UUID]TaskDefStepRow, error) {
	rows, err := New(s.Q()).TaskDefsWithAgents(ctx, TaskDefsWithAgentsParams{WorkspaceID: s.Workspace().ID(), Ids: ids})
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]TaskDefStepRow, len(rows))
	for _, r := range rows {
		out[r.ID] = r
	}
	return out, nil
}

// TaskStepAgentRow is an agent a step names itself.
type TaskStepAgentRow = TaskStepAgentsRow

// StepAgents are the workspace's agents among ids.
func (TaskDefs) StepAgents(ctx context.Context, s db.Session, ids []uuid.UUID) (map[uuid.UUID]TaskStepAgentRow, error) {
	rows, err := New(s.Q()).TaskStepAgents(ctx, TaskStepAgentsParams{WorkspaceID: s.Workspace().ID(), Ids: ids})
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]TaskStepAgentRow, len(rows))
	for _, r := range rows {
		out[r.ID] = r
	}
	return out, nil
}

// LockForSteps keeps id, which changes, and steps, which it is about to name, as they are until the
// session ends: neither can be deleted or made of steps meanwhile.
func (TaskDefs) LockForSteps(ctx context.Context, s db.Session, id uuid.UUID, steps []uuid.UUID) error {
	if _, err := New(s.Q()).LockTaskDef(ctx, LockTaskDefParams{WorkspaceID: s.Workspace().ID(), ID: id}); err != nil {
		return err
	}
	if len(steps) == 0 {
		return nil
	}
	_, err := New(s.Q()).ShareTaskDefs(ctx, ShareTaskDefsParams{WorkspaceID: s.Workspace().ID(), Ids: steps})
	return err
}

// Keep holds the definitions as they are until the session ends.
func (TaskDefs) Keep(ctx context.Context, s db.Session, ids []uuid.UUID) error {
	_, err := New(s.Q()).ShareTaskDefs(ctx, ShareTaskDefsParams{WorkspaceID: s.Workspace().ID(), Ids: ids})
	return err
}

// TaskDefRef is a definition's id and name.
type TaskDefRef = TaskDefsUsingStepRow

// UsingStep are the workspace's definitions that have id as a step.
func (TaskDefs) UsingStep(ctx context.Context, s db.Session, id uuid.UUID) ([]TaskDefRef, error) {
	return New(s.Q()).TaskDefsUsingStep(ctx, TaskDefsUsingStepParams{WorkspaceID: s.Workspace().ID(), StepID: id.String()})
}

// ToolOf are the names of the workspace's agents that have the definition as a tool, archived ones
// among them when archived.
func (TaskDefs) ToolOf(ctx context.Context, s db.Session, id uuid.UUID, archived bool) ([]string, error) {
	return New(s.Q()).AgentsWithTaskTool(ctx, AgentsWithTaskToolParams{WorkspaceID: s.Workspace().ID(), DefinitionID: id.String(), Archived: archived})
}

// Delete removes the definition.
func (TaskDefs) Delete(ctx context.Context, s db.Session, id uuid.UUID) (bool, error) {
	n, err := New(s.Q()).DeleteTaskDef(ctx, DeleteTaskDefParams{WorkspaceID: s.Workspace().ID(), ID: id})
	return n > 0, err
}

// AgentStatus is the status of the workspace's agent, false when it has none.
func (TaskDefs) AgentStatus(ctx context.Context, s db.Session, agent uuid.UUID) (string, bool, error) {
	st, err := New(s.Q()).TaskDefAgentStatus(ctx, TaskDefAgentStatusParams{WorkspaceID: s.Workspace().ID(), ID: agent})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return st, err == nil, err
}
