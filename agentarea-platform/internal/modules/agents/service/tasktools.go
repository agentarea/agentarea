package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
)

// taskToolID is the id of the saved task a tool runs, as the run names it to the policy.
func taskToolID(t domain.Tool) string {
	if t.Settings == nil {
		return ""
	}
	raw := str(t.Settings.TaskDefinitionID)
	if id, err := uuid.Parse(raw); err == nil {
		return id.String()
	}
	return raw
}

// validateTaskTools refuses a task tool whose saved task is not in the workspace or whose agent is
// archived, and two that run one task. It writes in each the agent its task runs, which
// syncDelegates lets the tool's owner invoke.
func (s *Service) validateTaskTools(ctx context.Context, ws scope.Workspace, tools []domain.Tool) error {
	refuse := func(format string, a ...any) error {
		return &domain.InvalidError{Code: domain.CodeInvalidTaskTool, Detail: fmt.Sprintf(format, a...)}
	}
	seen, ids := map[uuid.UUID]string{}, map[int]uuid.UUID{}
	for i, t := range tools {
		if t.Type != domain.ToolTask {
			continue
		}
		id, err := uuid.Parse(taskToolID(t))
		if err != nil {
			return refuse("Task '%s': settings.task_definition_id must be the id of a saved task.", t.Name)
		}
		if other, dup := seen[id]; dup {
			return refuse("Tasks '%s' and '%s' are one saved task; keep one of them.", other, t.Name)
		}
		seen[id], ids[i] = t.Name, id
	}
	if len(ids) == 0 {
		return nil
	}
	all := make([]uuid.UUID, 0, len(ids))
	for id := range seen {
		all = append(all, id)
	}
	return s.read(ctx, ws, func(sess db.Session) error {
		defs, err := taskDefStore().WithAgents(ctx, sess, all)
		if err != nil {
			return err
		}
		for i := range tools {
			id, ok := ids[i]
			if !ok {
				continue
			}
			def, ok := defs[id]
			switch {
			case !ok:
				return refuse("Task '%s': no saved task %s in this workspace.", tools[i].Name, id)
			case def.AgentStatus == domain.StatusArchived:
				return refuse("Task '%s': its agent %s is archived; restore it first.", tools[i].Name, def.AgentName)
			}
			st, definition, agent := *tools[i].Settings, id.String(), def.AgentID.String()
			st.TaskDefinitionID, st.AgentID = &definition, &agent
			tools[i].Settings = &st
		}
		return nil
	})
}

// keepTaskTools holds the saved tasks of tools as validateTaskTools read them until sess ends: one
// deleted or given to another agent since is refused.
func (s *Service) keepTaskTools(ctx context.Context, sess db.Session, tools []domain.Tool) error {
	var ids []uuid.UUID
	for _, t := range tools {
		if t.Type == domain.ToolTask {
			ids = append(ids, uuid.MustParse(taskToolID(t)))
		}
	}
	if len(ids) == 0 {
		return nil
	}
	if err := taskDefStore().Keep(ctx, sess, ids); err != nil {
		return err
	}
	defs, err := taskDefStore().WithAgents(ctx, sess, ids)
	if err != nil {
		return err
	}
	for _, t := range tools {
		if t.Type != domain.ToolTask {
			continue
		}
		if def, ok := defs[uuid.MustParse(taskToolID(t))]; !ok || def.AgentID.String() != str(t.Settings.AgentID) {
			return &domain.InvalidError{Code: domain.CodeInvalidTaskTool, Detail: fmt.Sprintf("Task '%s' was changed meanwhile; save again.", t.Name)}
		}
	}
	return nil
}
