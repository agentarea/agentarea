package workflows

import (
	"fmt"

	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

// versionStepPolicy: a step starts by the word of the run's policy, as an agent's call does; before
// it, every step started.
const versionStepPolicy = "step-policy"

// stepAction is what the run's policy says of a step starting.
func (r *agentRun) stepAction(ctx workflow.Context, step api.TaskStep) domain.ToolAction {
	action := domain.DecideStepPolicy(r.cfg.Policy, step)
	if action != domain.ToolAllow && workflow.GetVersion(ctx, versionStepPolicy, workflow.DefaultVersion, 1) == workflow.DefaultVersion {
		return domain.ToolAllow
	}
	return action
}

// stepsStatus is the task's status while its steps run.
func (r *agentRun) stepsStatus() string {
	if len(r.escalations) > 0 {
		r.status = StatusWaitingForApproval
		return "waiting_for_approval"
	}
	r.status = StatusExecuting
	return "running"
}

// holdSteps asks a person about each step before it starts, showing what it will be asked and what
// the steps before it gave. The other steps go on meanwhile; one that fails ends the wait.
func (r *agentRun) holdSteps(ctx workflow.Context, s *stepRun, indexes []int) error {
	if len(indexes) == 0 {
		return nil
	}
	for _, i := range indexes {
		d, step := s.running[i], s.steps[i]
		names := domain.WorkNames(step)
		esc := &Escalation{EscalationID: r.ids.uuid(), ToolCallID: d.call.ID, ToolName: d.call.Name,
			ToolArgs:  domain.StepApprovalArgs(step, s.steps, r.steps.Done),
			Approvers: domain.ApproversForTool(r.cfg.Policy, d.call.Name, append(names.Aliases, names.Restricting...))}
		d.approval = esc
		r.escalations[esc.EscalationID] = esc
		r.escalationOrder = append(r.escalationOrder, esc.EscalationID)
		r.emit(ctx, domain.EventApprovalRequested, d.named(map[string]any{
			"escalation_id": esc.EscalationID, "tool_name": esc.ToolName, "tool_call_id": esc.ToolCallID, "iteration": r.iteration,
			"arguments": esc.ToolArgs, "approvers": orEmpty(esc.Approvers), "message": fmt.Sprintf("Step '%s' requires human approval", step.Name),
		}))
	}
	err := r.persistStatus(ctx, r.statusOnly(r.stepsStatus()))
	for _, i := range indexes {
		d, esc := s.running[i], s.running[i].approval
		workflow.Go(ctx, func(ctx workflow.Context) {
			if d.err = err; err == nil {
				d.err = workflow.Await(ctx, func() bool { return esc.Resolved || len(s.failed) > 0 || s.stopped != nil })
			}
			s.finished.Send(ctx, i)
		})
	}
	return err
}

// settleHeldStep starts a step a person approved, and fails the task when they refused it. A step
// still waiting when another failed is not started.
func (r *agentRun) settleHeldStep(ctx workflow.Context, s *stepRun, i int) error {
	d, key := s.running[i], s.steps[i].Key
	esc := d.approval
	if d.err != nil || s.stopped != nil {
		delete(s.running, i)
		return d.err
	}
	d.approval = nil
	r.dropEscalation(esc.EscalationID)
	comment := esc.Comment
	if !esc.Resolved {
		comment = "Not needed any more: another step of the task did not finish."
	}
	r.emit(ctx, domain.EventApprovalDecided, d.named(map[string]any{
		"escalation_id": esc.EscalationID, "tool_name": esc.ToolName, "tool_call_id": esc.ToolCallID, "iteration": r.iteration,
		"approved": esc.Approved, "approved_by": nullable(esc.ApprovedBy), "comment": nullable(comment),
	}))
	if esc.Resolved && !esc.Approved {
		s.failed = append(s.failed, fmt.Sprintf("Step '%s' did not start: a person refused it: %s", key, firstNonEmpty(esc.DenyComment, "no reason given")))
	}
	if err := r.persistStatus(ctx, r.statusOnly(r.stepsStatus())); err != nil {
		delete(s.running, i)
		return err
	}
	if esc.Approved && r.paused {
		if err := workflow.Await(ctx, func() bool { return !r.paused }); err != nil {
			delete(s.running, i)
			return err
		}
	}
	if esc.Approved && len(s.failed) == 0 {
		if err := r.checkMonthlySpendCap(ctx); err != nil {
			delete(s.running, i)
			return err
		}
		if r.monthlyCapMessage != "" {
			s.failed = append(s.failed, fmt.Sprintf("Step '%s' did not start: %s", key, r.monthlyCapMessage))
		}
	}
	if !esc.Approved || len(s.failed) > 0 {
		delete(s.running, i)
		return nil
	}
	s.approved[key] = comment
	r.announceStep(ctx, s, i)
	err := r.publish(ctx)
	r.launchSteps(ctx, s, []int{i}, err)
	return err
}
