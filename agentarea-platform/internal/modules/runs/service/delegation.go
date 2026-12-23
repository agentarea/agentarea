package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	governanceapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
)

// DelegationInput asks for a child task of a run (task_state.py create_delegation_task_activity).
type DelegationInput struct {
	ParentTaskID    string
	TargetAgentID   string
	TargetAgentName string
	Message         string
	ParentPolicy    api.Policy
	RunBudget       *money.Decimal
	ExecutionID     string
	// WorkspaceTaskID is the task whose files the child works on, the parent's.
	WorkspaceTaskID string
	// OwnFiles: the child has files of its own, handed over from WorkspaceTaskID; a child on a
	// runner still delivers into WorkspaceTaskID.
	OwnFiles bool
	// Acceptance: the child checks the parent's result for its saved task; the run's starter,
	// who started that task, must be allowed to run it, not the parent agent.
	Acceptance bool
	// Step: the child is this step of the parent task. It too runs on the starter's grant,
	// with the step's own parameters and check.
	Step *api.TaskStep
	// SavedTask: Step is a saved task the parent's agent called as a tool, on that agent's own grant.
	SavedTask bool
	// Steps are what the saved task is made of; nil for a task its agent does alone.
	Steps []api.TaskStep
}

// DelegationOutput: Status created with TaskID and Policy, or failed with Error.
// RunnerClientID is the client whose runner runs the child's turns, if any.
type DelegationOutput struct {
	Status         string
	TaskID         string
	Policy         api.Policy
	Error          string
	RunnerClientID string
	// NoRoom: the child was refused because the workspace may start no more tasks now.
	NoRoom bool
}

// runnerClientKey names, in task metadata, the client whose runner runs the task's turns.
const runnerClientKey = "runner_client_id"

// CreateDelegationTask stores the child task with the parent's policy as
// upper bound and the allotted run budget; the parent starts it as a child
// workflow. A delegate that cannot run is reported, not raised.
func (s *Service) CreateDelegationTask(ctx context.Context, p Principal, in DelegationInput) (DelegationOutput, error) {
	ws, err := workspace(p)
	if err != nil {
		return DelegationOutput{}, err
	}
	if in.RunBudget == nil {
		return DelegationOutput{}, nonRetryable("ValueError", "delegation request is missing its allocated run budget", nil)
	}
	if s.d.Agents == nil || s.d.Policies == nil || s.d.Audit == nil || s.d.Graph == nil {
		return DelegationOutput{}, errors.New("delegation needs the agent definitions, the policy resolver, the audit writer and the authorization graph")
	}
	failed := func(err error) (DelegationOutput, error) {
		return DelegationOutput{Status: "failed", Error: err.Error()}, nil
	}
	authorize := s.mayDelegate
	if in.Acceptance || (in.Step != nil && !in.SavedTask) {
		authorize = s.starterMayRun
	}
	if err := authorize(ctx, p, in.TargetAgentID); errors.Is(err, authz.ErrDenied) {
		return failed(err)
	} else if err != nil {
		return DelegationOutput{}, err
	}
	def, agent, err := s.agent(ctx, p, in.TargetAgentID)
	switch {
	case errors.Is(err, ErrNotFound) || errors.Is(err, ErrRefused):
		return failed(fmt.Errorf("agent %s cannot be delegated to: %w", in.TargetAgentID, err))
	case err != nil:
		return DelegationOutput{}, err
	case def.Archived:
		return failed(fmt.Errorf("agent %s is archived", in.TargetAgentID))
	case in.Acceptance && def.ClientID != "":
		return failed(fmt.Errorf("agent %s runs on a client, which works in the task's own files; a check needs an agent the platform runs", in.TargetAgentID))
	case def.ClientID == "" && agent.ModelID == "" && !namesModel(in.Step):
		return failed(fmt.Errorf("agent %s has no model configured", in.TargetAgentID))
	}
	if err := admit(ctx, s.d.Admission, s.d.DB, ws); err != nil {
		if errors.Is(err, api.ErrTaskRefused) {
			return DelegationOutput{Status: "failed", Error: err.Error(), NoRoom: true}, nil
		}
		return DelegationOutput{}, err
	}
	quotas, err := s.d.Policies.TaskQuotas(ctx, ws, in.TargetAgentID)
	if err != nil {
		return DelegationOutput{}, err
	}
	taskID := uuid.NewString()
	policy, snapshot, err := s.d.Policies.Delegation(ctx, governanceapi.RunPrincipal{Workspace: ws, UserID: p.UserID, AgentID: p.AgentID}, governanceapi.DelegationRequest{
		TargetAgentID: in.TargetAgentID, UpperBound: fromRunPolicy(stepTurns(in.ParentPolicy, in.Step)), RunBudget: *in.RunBudget,
	})
	if errors.Is(err, governanceapi.ErrPolicyRefused) {
		return failed(err)
	}
	if err != nil {
		return DelegationOutput{}, err
	}
	var refusal string
	err = s.d.DB.Write(ctx, ws, func(ctx context.Context, tx db.Session) error {
		parent, err := s.store.Origin(ctx, tx, in.ParentTaskID)
		if err != nil {
			return err
		}
		if refusal, err = s.useQuotas(ctx, tx, quotas, parent.Metadata, in, taskID); err != nil || refusal != "" {
			return errors.Join(err, errQuotaRefused)
		}
		meta := map[string]any{
			"created_via": "agent_delegation", "parent_agent_id": p.AgentID, "parent_task_id": in.ParentTaskID,
			"agent_name": agent.Name, "requires_human_approval": false, "governance_snapshot": snapshot,
		}
		if def.ClientID != "" {
			meta[runnerClientKey] = def.ClientID
		}
		if in.WorkspaceTaskID != "" && (!in.OwnFiles || def.ClientID != "") {
			meta[WorkspaceTaskKey] = in.WorkspaceTaskID
		}
		for _, k := range []string{endUserIDKey, appMetadataKey} {
			if v, ok := parent.Metadata[k]; ok {
				meta[k] = v
			}
		}
		var definitionID string
		if in.Step != nil {
			definitionID = in.Step.DefinitionID
			if !in.SavedTask {
				for _, k := range api.StepInheritedMetadata() {
					if v, ok := parent.Metadata[k]; ok {
						meta[k] = v
					}
				}
			}
			if len(in.Steps) > 0 {
				if meta[api.StepsMetadataKey], err = api.StepsMetadata(in.Steps); err != nil {
					return err
				}
			}
			if in.Step.Acceptance != nil {
				meta[api.AcceptanceMetadataKey] = in.Step.Acceptance.Metadata()
			}
		}
		if err := s.store.CreateTask(ctx, tx, store.NewTask{
			ID: taskID, AgentID: in.TargetAgentID, Description: in.Message,
			Parameters: childParameters(p, in), TaskDefinitionID: definitionID,
			Status: "submitted", ExecutionID: in.ExecutionID, Metadata: jsonValue(meta), CreatedBy: p.UserID,
			OriginType: "agent", OriginID: in.ParentTaskID, CausationID: in.ParentTaskID, ParentTaskID: in.ParentTaskID,
			SourceIdentity: parent.SourceIdentity,
		}, s.now()); err != nil {
			return err
		}
		return s.d.Audit.RecordOnce(ctx, tx, taskCreated(taskID, p.UserID, nil))
	})
	if refusal != "" {
		return failed(errors.New(refusal))
	}
	if err != nil {
		return DelegationOutput{}, taskNotFound(err)
	}
	s.d.Log.InfoContext(ctx, "created delegation task", "task_id", taskID, "agent", in.TargetAgentName)
	return DelegationOutput{Status: "created", TaskID: taskID, Policy: toRunPolicy(policy), RunnerClientID: def.ClientID}, nil
}

// namesModel is whether a step's own parameters say which model runs it.
func namesModel(step *api.TaskStep) bool {
	return step != nil && truthy(step.Parameters[api.ParamModelOverride])
}

// childParameters are the child task's: a step's own, under what names its parent.
func childParameters(p Principal, in DelegationInput) map[string]any {
	out := map[string]any{}
	if in.Step != nil {
		for k, v := range in.Step.Parameters {
			if k != api.ParamMaxIterations {
				out[k] = v
			}
		}
	}
	out["source"], out["parent_agent_id"], out["parent_task_id"] = "agent_delegation", p.AgentID, in.ParentTaskID
	return out
}

// stepTurns is the parent's policy with the turns a step's own max_iterations allows, when fewer.
func stepTurns(parent api.Policy, step *api.TaskStep) api.Policy {
	if step == nil || parent.Execution == nil {
		return parent
	}
	n, ok := step.Parameters[api.ParamMaxIterations].(float64)
	if !ok || n < 1 || (parent.Execution.MaxModelTurns != nil && int(n) >= *parent.Execution.MaxModelTurns) {
		return parent
	}
	turns, execution := int(n), *parent.Execution
	execution.MaxModelTurns = &turns
	parent.Execution = &execution
	return parent
}

var errQuotaRefused = errors.New("task limit refused the delegation")

// mayDelegate asks the graph whether the run's agent may invoke the agent it
// hands work to (ADR-0046): configuring the delegate granted it, removing it
// took it away. A refusal wraps authz.ErrDenied; a graph that cannot answer is
// an error, retried.
func (s *Service) mayDelegate(ctx context.Context, p Principal, targetAgentID string) error {
	if p.AgentID == "" {
		return nonRetryable("ValueError", "a delegation names no delegating agent", nil)
	}
	ok, err := s.d.Graph.Check(ctx, authz.AgentSubject(p.AgentID), authz.CanInvoke, authz.TypeResource, targetAgentID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("agent %s may not delegate to agent %s: %w", p.AgentID, targetAgentID, authz.ErrDenied)
	}
	return nil
}

// starterMayRun is the graph's word that the run's starter may run an agent their task
// names: the one that checks the result, or a step's.
func (s *Service) starterMayRun(ctx context.Context, p Principal, targetAgentID string) error {
	if p.UserID == "" {
		return nonRetryable("ValueError", "a run with steps or a check names no user who started it", nil)
	}
	ok, err := s.d.Graph.Check(ctx, authz.UserSubject(p.UserID), authz.CanInvoke, authz.TypeResource, targetAgentID)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("user %s may not run agent %s: %w", p.UserID, targetAgentID, authz.ErrDenied)
	}
	return nil
}

// useQuotas counts the child's start against each task limit of its agent,
// by the parent's app metadata; refusal is what the delegating agent reads
// when one has no room or the metadata lacks what one counts by.
func (s *Service) useQuotas(ctx context.Context, tx db.Session, quotas []governanceapi.TaskQuota, parentMeta map[string]any, in DelegationInput, taskID string) (refusal string, err error) {
	app, _ := parentMeta[appMetadataKey].(map[string]any)
	key := in.ExecutionID
	if key == "" {
		key = taskID
	}
	for _, q := range quotas {
		owner, max, problem := q.Allowance(app)
		if problem != "" {
			return "Cannot start " + in.TargetAgentName + ": " + problem + ".", nil
		}
		_, ok, err := s.store.UseQuota(ctx, tx, store.QuotaUse{RuleID: q.RuleID, Owner: owner, ExecutionID: key, TaskID: taskID,
			Since: q.Since(s.now()), Max: max}, s.now())
		if err != nil {
			return "", err
		}
		if !ok {
			return q.Refusal(in.TargetAgentName, max), nil
		}
	}
	return "", nil
}

// ContinueInput asks to continue a child task of a run: the parent answers its
// question or corrects it, and the child goes on with its conversation.
type ContinueInput struct {
	ParentTaskID    string
	ChildTaskID     string
	TargetAgentID   string
	TargetAgentName string
	ParentPolicy    api.Policy
	RunBudget       *money.Decimal
	// DefinitionID is the saved task whose tool was called; the child must be a run of it.
	DefinitionID string
	// ExecutionID is the child workflow the task continues in; empty keeps the
	// one it has (a run recorded before the id was passed).
	ExecutionID string
}

// ContinueOutput is CreateDelegationTask's answer for a continued child, with
// where its conversation resumes.
type ContinueOutput struct {
	DelegationOutput
	Resume ResumeSpec
}

// definitionOf is the saved task t runs, "" for none.
func definitionOf(t Task) string {
	if t.Provenance.TaskDefinitionID == nil {
		return ""
	}
	return *t.Provenance.TaskDefinitionID
}

// ContinueDelegationTask reopens a closed child task of the parent run for a
// new run of the same agent, under the parent's policy and the allotted run
// budget. It starts no new task, so the agent's task limit counts nothing.
// A child that is not the parent's, is another agent's or still runs is
// reported, not raised.
func (s *Service) ContinueDelegationTask(ctx context.Context, p Principal, in ContinueInput) (ContinueOutput, error) {
	ws, err := workspace(p)
	if err != nil {
		return ContinueOutput{}, err
	}
	if in.RunBudget == nil {
		return ContinueOutput{}, nonRetryable("ValueError", "delegation request is missing its allocated run budget", nil)
	}
	if s.d.Policies == nil || s.d.Graph == nil {
		return ContinueOutput{}, errors.New("continuing a delegation needs the policy resolver and the authorization graph")
	}
	failed := func(msg string) (ContinueOutput, error) {
		return ContinueOutput{DelegationOutput: DelegationOutput{Status: "failed", Error: msg}}, nil
	}
	if err := s.mayDelegate(ctx, p, in.TargetAgentID); errors.Is(err, authz.ErrDenied) {
		return failed(err.Error())
	} else if err != nil {
		return ContinueOutput{}, err
	}
	t, ok, err := loadTask(ctx, s.d.DB, ws, in.ChildTaskID)
	if err != nil {
		return ContinueOutput{}, err
	}
	parent, _ := t.Metadata.Get("parent_task_id")
	switch {
	case !ok || parent != in.ParentTaskID:
		return failed(fmt.Sprintf("task %s is not a task this run delegated; omit task_id to start a new one", in.ChildTaskID))
	case t.AgentID != in.TargetAgentID:
		return failed(fmt.Sprintf("task %s is another agent's; continue it with that agent's tool", in.ChildTaskID))
	case definitionOf(t) != in.DefinitionID:
		return failed(fmt.Sprintf("task %s was started by another tool; continue it with that one", in.ChildTaskID))
	case !closedExecutionStatuses(t.Status):
		return failed(fmt.Sprintf("task %s is still %s; wait for its result", in.ChildTaskID, t.Status))
	}
	if err := admit(ctx, s.d.Admission, s.d.DB, ws); err != nil {
		if errors.Is(err, api.ErrTaskRefused) {
			return failed(err.Error())
		}
		return ContinueOutput{}, err
	}
	policy, snapshot, err := s.d.Policies.Delegation(ctx, governanceapi.RunPrincipal{Workspace: ws, UserID: p.UserID, AgentID: p.AgentID}, governanceapi.DelegationRequest{
		TargetAgentID: in.TargetAgentID, UpperBound: fromRunPolicy(in.ParentPolicy), RunBudget: *in.RunBudget,
	})
	if errors.Is(err, governanceapi.ErrPolicyRefused) {
		return failed(err.Error())
	}
	if err != nil {
		return ContinueOutput{}, err
	}
	snapshot.Revision = revisionOf(snapshotOf(t.Metadata)) + 1
	spec, err := conversationResume(ctx, s.d.DB, s.d.Log, string(s.d.Pricing.Currency()), ws, t)
	if err != nil {
		return ContinueOutput{}, err
	}
	err = s.d.DB.Write(ctx, ws, func(ctx context.Context, tx db.Session) error {
		ok, err := s.store.MergeMetadata(ctx, tx, t.ID, map[string]any{"governance_snapshot": snapshot.Stored()}, s.now())
		if err == nil && !ok {
			err = fmt.Errorf("task %s not found", t.ID)
		}
		if err != nil {
			return err
		}
		if in.ExecutionID == "" {
			_, err = store.SetSurfaceTaskStatus(ctx, tx, t.ID, "running", "", s.now())
			return err
		}
		_, err = store.Runs{}.ReopenDelegated(ctx, tx, t.ID, in.ExecutionID, s.now())
		return err
	})
	if err != nil {
		return ContinueOutput{}, err
	}
	s.d.Log.InfoContext(ctx, "continued delegation task", "task_id", t.ID, "agent", in.TargetAgentName)
	return ContinueOutput{DelegationOutput: DelegationOutput{Status: "created", TaskID: t.ID, Policy: toRunPolicy(policy)}, Resume: spec}, nil
}
