package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
)

// TaskDefStepOfError refuses a change to a saved task that others have as a step (a 409).
type TaskDefStepOfError struct {
	Tasks []string
	What  string
}

func (e *TaskDefStepOfError) Error() string {
	return fmt.Sprintf("this saved task is a step of %s; take it out of there before you %s", strings.Join(e.Tasks, ", "), e.What)
}

// resolveSteps are the stored steps with what they run now.
func resolveSteps(ctx context.Context, sess db.Session, raw []byte) ([]api.ResolvedTaskStep, error) {
	steps, err := api.DecodeTaskSteps(raw)
	if err != nil || len(steps) == 0 {
		return nil, err
	}
	return resolvedSteps(ctx, sess, steps, false)
}

// stepIDs are the saved tasks and the agents the steps name.
func stepIDs(steps []api.TaskStep) (saved, agents []uuid.UUID, err error) {
	for _, s := range steps {
		own := s.AgentID != "" || s.Description != "" || len(s.Parameters) > 0 || s.Acceptance != nil
		switch {
		case s.TaskDefinitionID != "" && own:
			return nil, nil, &TaskDefInvalidError{Msg: fmt.Sprintf("step '%s' runs a saved task, which has its own agent, description, parameters and acceptance; "+
				"leave them out, or leave out task_definition_id", s.Key)}
		case s.TaskDefinitionID != "":
			id, err := uuid.Parse(s.TaskDefinitionID)
			if err != nil {
				return nil, nil, &TaskDefInvalidError{Msg: fmt.Sprintf("step '%s': task_definition_id must be a saved task id", s.Key)}
			}
			saved = append(saved, id)
		case s.AgentID == "" || strings.TrimSpace(s.Description) == "":
			return nil, nil, &TaskDefInvalidError{Msg: fmt.Sprintf("step '%s' needs agent_id and description, or the task_definition_id of a saved task", s.Key)}
		default:
			id, err := uuid.Parse(s.AgentID)
			if err != nil {
				return nil, nil, &TaskDefInvalidError{Msg: fmt.Sprintf("step '%s': agent_id must be an agent id", s.Key)}
			}
			agents = append(agents, id)
		}
	}
	return saved, agents, nil
}

// resolvedSteps refuses a step whose saved task is gone or has steps of its own, whose agent is gone
// and, when checking, whose agent is archived; a run reports that agent itself.
func resolvedSteps(ctx context.Context, sess db.Session, steps []api.TaskStep, checking bool) ([]api.ResolvedTaskStep, error) {
	saved, named, err := stepIDs(steps)
	if err != nil {
		return nil, err
	}
	defs, err := taskDefStore().WithAgents(ctx, sess, saved)
	if err != nil {
		return nil, err
	}
	agents, err := taskDefStore().StepAgents(ctx, sess, named)
	if err != nil {
		return nil, err
	}
	out := make([]api.ResolvedTaskStep, len(steps))
	for i, s := range steps {
		var status string
		if s.TaskDefinitionID == "" {
			a, ok := agents[uuid.MustParse(s.AgentID)]
			if !ok {
				return nil, &TaskDefInvalidError{Msg: fmt.Sprintf("step '%s': agent %s does not exist in this workspace", s.Key, s.AgentID)}
			}
			s.AgentID, status = a.ID.String(), a.Status
			out[i] = api.ResolvedTaskStep{TaskStep: s, Name: s.Key, Description: s.Description, AgentID: s.AgentID, AgentName: a.Name,
				Parameters: s.Parameters, Acceptance: s.Acceptance}
		} else {
			id := uuid.MustParse(s.TaskDefinitionID)
			d, ok := defs[id]
			if !ok {
				return nil, &TaskDefInvalidError{Msg: fmt.Sprintf("step '%s': saved task %s does not exist in this workspace", s.Key, id)}
			}
			if len(d.Steps) > 0 {
				return nil, &TaskDefInvalidError{Msg: fmt.Sprintf("step '%s': saved task '%s' has steps of its own; a step is a task without steps", s.Key, d.Name)}
			}
			acceptance, err := api.DecodeTaskAcceptance(d.Acceptance)
			if err != nil {
				return nil, err
			}
			s.TaskDefinitionID, status = id.String(), d.AgentStatus
			out[i] = api.ResolvedTaskStep{TaskStep: s, Name: d.Name, Description: d.Description, AgentID: d.AgentID.String(), AgentName: d.AgentName,
				Parameters: d.Parameters, Acceptance: acceptance}
		}
		if checking && status == domain.StatusArchived {
			return nil, &TaskDefInvalidError{Msg: fmt.Sprintf("step '%s': agent %s is archived; restore it first", s.Key, out[i].AgentID)}
		}
	}
	return out, nil
}

// requireStepAgents: whoever saves or starts a task with steps may run every step's agent and the
// agents that check them.
func (x *TaskDefs) requireStepAgents(ctx context.Context, c authn.Caller, steps []api.ResolvedTaskStep) error {
	asked := map[string]bool{}
	for _, s := range steps {
		agents := []string{s.AgentID}
		if s.Acceptance != nil {
			agents = append(agents, s.Acceptance.AgentID)
		}
		for _, agent := range agents {
			if asked[agent] {
				continue
			}
			asked[agent] = true
			id, err := uuid.Parse(agent)
			if err != nil {
				return &TaskDefInvalidError{Msg: fmt.Sprintf("step '%s': '%s' is not an agent id", s.Key, agent)}
			}
			if err := x.s.Require(ctx, c, "execute", id); err != nil {
				return err
			}
		}
	}
	return nil
}

// ownStepProblem is why a step's own text or parameters cannot run, "" when they can.
func ownStepProblem(s api.TaskStep) (string, error) {
	if utf8.RuneCountInString(s.Description) > TaskDefMaxDescription {
		return fmt.Sprintf("the description has more than %d characters", TaskDefMaxDescription), nil
	}
	if len(s.Parameters) == 0 {
		return "", nil
	}
	v, err := wirejson.Unmarshal(s.Parameters)
	if err != nil {
		return "", err
	}
	params, ok := v.(wirejson.Object)
	if !ok {
		return "parameters must be an object", nil
	}
	keys := make([]string, len(params))
	for i, m := range params {
		keys[i] = m.Key
	}
	return domain.TaskDefCheckParameters(keys, params.Get), nil
}

// checkedSteps are steps the caller may save or start now, each with what it runs.
func (x *TaskDefs) checkedSteps(ctx context.Context, c authn.Caller, sess db.Session, steps []api.TaskStep) ([]api.ResolvedTaskStep, error) {
	resolved, err := resolvedSteps(ctx, sess, steps, true)
	if err != nil {
		return nil, err
	}
	if err := x.requireStepAgents(ctx, c, resolved); err != nil {
		return nil, err
	}
	for i := range resolved {
		s := &resolved[i]
		msg, err := ownStepProblem(s.TaskStep)
		if err != nil {
			return nil, err
		}
		if msg != "" {
			return nil, &TaskDefInvalidError{Msg: fmt.Sprintf("step '%s': %s", s.Key, msg)}
		}
		if s.TaskStep.Acceptance == nil {
			continue
		}
		_, err = x.acceptanceJSON(ctx, c, sess, s.TaskStep.Acceptance)
		if invalid, ok := errors.AsType[*TaskDefInvalidError](err); ok {
			return nil, &TaskDefInvalidError{Msg: fmt.Sprintf("step '%s': %s", s.Key, invalid.Msg)}
		}
		if err != nil {
			return nil, err
		}
	}
	return resolved, nil
}

// ResolveSteps are the steps of a task the caller starts without saving it.
func (x *TaskDefs) ResolveSteps(ctx context.Context, c authn.Caller, steps []api.TaskStep) ([]api.ResolvedTaskStep, error) {
	if msg := api.TaskStepsProblem(steps); msg != "" {
		return nil, &TaskDefInvalidError{Msg: msg}
	}
	var out []api.ResolvedTaskStep
	err := x.s.read(ctx, c.Workspace, func(sess db.Session) (err error) {
		out, err = x.checkedSteps(ctx, c, sess, steps)
		return err
	})
	return out, err
}

// stepsJSON validates the steps of the saved task self and returns the JSON stored, nil for none. It
// runs in the transaction that stores them, which holds the steps as they were checked.
func (x *TaskDefs) stepsJSON(ctx context.Context, c authn.Caller, sess db.Session, self uuid.UUID, steps []api.TaskStep) ([]byte, error) {
	if len(steps) == 0 {
		return nil, nil
	}
	if msg := api.TaskStepsProblem(steps); msg != "" {
		return nil, &TaskDefInvalidError{Msg: msg}
	}
	saved, _, err := stepIDs(steps)
	if err != nil {
		return nil, err
	}
	if slices.Contains(saved, self) {
		return nil, &TaskDefInvalidError{Msg: "a task cannot be a step of itself"}
	}
	if err := taskDefStore().LockForSteps(ctx, sess, self, saved); err != nil {
		return nil, err
	}
	resolved, err := x.checkedSteps(ctx, c, sess, steps)
	if err != nil {
		return nil, err
	}
	stored := make([]api.TaskStep, len(resolved))
	for i, s := range resolved {
		stored[i] = s.TaskStep
	}
	if err := x.requireNoStep(ctx, sess, self, "give it steps"); err != nil {
		return nil, err
	}
	return json.Marshal(stored)
}

// requireNoStep refuses what while other saved tasks have id as a step.
func (x *TaskDefs) requireNoStep(ctx context.Context, sess db.Session, id uuid.UUID, what string) error {
	users, err := taskDefStore().UsingStep(ctx, sess, id)
	if err != nil {
		return err
	}
	if len(users) > 0 {
		names := make([]string, len(users))
		for i, u := range users {
			names[i] = u.Name
		}
		return &TaskDefStepOfError{Tasks: names, What: what}
	}
	return nil
}
