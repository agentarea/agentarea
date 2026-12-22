package workflows

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

// stepCallName names a step's subtask in its events.
const stepCallName = "task_step"

// runnerSessionKey names, in task metadata, the CLI session a runner opened for the task.
const runnerSessionKey = "runner_session_id"

// ReasonStepFailed is why a run whose step did not finish failed.
const ReasonStepFailed = "step_failed"

// errNoRoom is the type of the error of a step refused because the workspace may start no more
// tasks now.
const errNoRoom = "NoRoom"

// stepRun is the steps of one run: which started, what the running ones may still spend.
type stepRun struct {
	steps    []api.TaskStep
	started  map[string]bool
	running  map[int]*delegation
	finished workflow.Channel
	failed   []string
	// full: a step was refused for want of room; none starts until a running one ends.
	full bool
	// ended counts the steps that ran and ended, endedBefore what it was when each step started.
	ended       int
	endedBefore map[int]int
}

// waitsForRoom puts a step refused for want of room back among those not started, false when no
// other step of the task can make any.
func (s *stepRun) waitsForRoom(i int, err error) bool {
	if appErrorType(err) != errNoRoom || (len(s.running) == 0 && s.ended == s.endedBefore[i]) {
		return false
	}
	delete(s.started, s.steps[i].Key)
	s.full = s.ended == s.endedBefore[i]
	return true
}

func (s *stepRun) reserved() money.Decimal {
	total := money.Zero()
	for _, i := range sortedIndexes(s.running) {
		total = total.Add(s.running[i].budget)
	}
	return total
}

func sortedIndexes(m map[int]*delegation) []int {
	out := make([]int, 0, len(m))
	for i := range m {
		out = append(out, i)
	}
	slices.Sort(out)
	return out
}

// stepsLeft are the task's steps, nil when none is left to run. A run that goes on from an
// earlier one takes over how far that one got; once a person writes into a stopped task, what is
// left of its steps is theirs to ask for. The steps leave the run's metadata, which goes with
// every tool call.
func (r *agentRun) stepsLeft(req AgentRunRequest) ([]api.TaskStep, error) {
	if req.Continued != nil {
		return nil, nil
	}
	steps, err := api.StepsOf(r.metadata)
	if err != nil {
		return nil, nonRetryable("the task's steps cannot be read: "+err.Error(), ErrInvalidExecutionSnapshot)
	}
	if len(steps) == 0 {
		return nil, nil
	}
	state := domain.StepsState{}
	v, ok := r.metadata[domain.StepsStateMetadataKey]
	delete(r.metadata, api.StepsMetadataKey)
	delete(r.metadata, domain.StepsStateMetadataKey)
	if ok && req.Resume != nil {
		raw, err := json.Marshal(v)
		if err == nil {
			err = json.Unmarshal(raw, &state)
		}
		if err != nil {
			return nil, nonRetryable("how far the task's steps got cannot be read: "+err.Error(), ErrInvalidExecutionSnapshot)
		}
	}
	if state.Complete || (req.Resume != nil && !req.Resume.Retry) {
		r.stepsOver(state.Done)
		if session, _ := r.metadata[runnerSessionKey].(string); r.runner.on && session == "" {
			r.tellRunner(steps, state.Done)
		}
		return nil, nil
	}
	if state.Done == nil {
		state.Done = map[string]domain.StepOutcome{}
	}
	r.steps = &state
	return steps, nil
}

// stepsOver: no step of the task starts again.
func (r *agentRun) stepsOver(done map[string]domain.StepOutcome) {
	r.steps = &domain.StepsState{Complete: true}
	if r.runner.on {
		r.steps.Done = done
	}
}

// tellRunner starts a runner that has no session of the task yet from the task and its steps'
// results: it never sees the task's conversation, which holds both.
func (r *agentRun) tellRunner(steps []api.TaskStep, done map[string]domain.StepOutcome) {
	content := domain.StepsDoneMessage(steps, done)
	if len(done) < len(steps) {
		content = domain.StepsStoppedMessage(steps, done, "The task goes on without the steps that did not finish.")
	}
	r.runner.retryMessage = nil
	r.queueFirst(r.goal.Description + "\n\n" + content)
}

// runSteps runs the task's steps before its own agent starts, each as a child run once the steps
// it waits for are done, and hands their results to the agent. False when they did not all finish:
// the run ends failed, and a retry runs only the steps that are left.
func (r *agentRun) runSteps(ctx workflow.Context, req AgentRunRequest) (bool, error) {
	steps, err := r.stepsLeft(req)
	if err != nil || steps == nil {
		return err == nil, err
	}
	r.status = StatusExecuting
	if err := r.checkMonthlySpendCap(ctx); err != nil {
		return false, err
	}
	if r.monthlyCapMessage != "" {
		r.recordUnsuccessfulTermination(ReasonMonthlyCap, r.monthlyCapMessage)
		return false, nil
	}
	s := &stepRun{steps: steps, started: map[string]bool{}, running: map[int]*delegation{}, finished: workflow.NewBufferedChannel(ctx, len(steps)),
		endedBefore: map[int]int{}}
	for k := range r.steps.Done {
		s.started[k] = true
	}
	var stopped error
	for {
		if stopped == nil && r.paused {
			stopped = workflow.Await(ctx, func() bool { return !r.paused })
		}
		if stopped == nil && len(s.failed) == 0 && !s.full {
			stopped = r.startReadySteps(ctx, s)
		}
		if len(s.running) == 0 {
			break
		}
		var i int
		s.finished.Receive(ctx, &i)
		if err := r.settleStep(ctx, s, i); err != nil && stopped == nil {
			stopped = err
		}
		if stopped == nil {
			stopped = ctx.Err()
		}
	}
	if stopped != nil {
		r.queueFirst(domain.StepsStoppedMessage(steps, r.steps.Done, "The run was stopped."))
		return false, stopped
	}
	if len(s.failed) == 0 && len(r.steps.Done) < len(steps) {
		s.failed = append(s.failed, "The steps that are left wait for each other.")
	}
	if len(s.failed) > 0 {
		reason := strings.Join(s.failed, "\n")
		r.queueFirst(domain.StepsStoppedMessage(steps, r.steps.Done, reason))
		r.recordUnsuccessfulTermination(ReasonStepFailed, reason)
		return false, nil
	}
	r.queueFirst(domain.StepsDoneMessage(steps, r.steps.Done))
	r.stepsOver(r.steps.Done)
	return true, nil
}

// startReadySteps starts every step that waits for nothing. Each gets an equal share of what the
// run has left, counting the steps still to come and the task's own agent, so no early step
// spends what a later one needs.
func (r *agentRun) startReadySteps(ctx workflow.Context, s *stepRun) error {
	ready := domain.ReadySteps(s.steps, s.started, r.steps.Done)
	if len(ready) == 0 {
		return nil
	}
	share := divInt(maxDec(r.remaining().Sub(s.reserved()), money.Zero()), len(s.steps)-len(s.started)+1)
	if share.Sign() <= 0 {
		s.failed = append(s.failed, fmt.Sprintf("Step '%s' did not start: no budget remains for it.", s.steps[ready[0]].Key))
		return nil
	}
	for _, i := range ready {
		step := s.steps[i]
		childID := "step-" + r.executionID + "-" + r.ids.uuid()
		d := &delegation{call: ToolCall{ID: childID, Name: stepCallName}, budget: share, step: &step,
			local:   &api.Delegate{AgentID: step.AgentID, AgentName: step.AgentName},
			message: domain.StepMessage(r.goal.Description, step, s.steps, r.steps.Done)}
		s.started[step.Key], s.running[i], s.endedBefore[i] = true, d, s.ended
		r.emit(ctx, domain.EventDelegationStarted, d.named(map[string]any{
			"tool_name": d.call.Name, "tool_call_id": d.call.ID, "iteration": r.iteration, "message": truncateRunes(step.Ask, 200),
			"target_agent_id": step.AgentID, "target_agent_name": step.AgentName, "reserved_budget": share.String(),
		}))
	}
	err := r.publish(ctx)
	for _, i := range ready {
		d := s.running[i]
		workflow.Go(ctx, func(ctx workflow.Context) {
			if err != nil {
				d.err = err
			} else {
				d.res, d.err = r.runChild(ctx, d, d.call.ID)
			}
			s.finished.Send(ctx, i)
		})
	}
	return err
}

// settleStep records a step that ended, and how far the steps got, so a run that dies before its
// end does not pay for it twice; an error means the run itself was stopped.
func (r *agentRun) settleStep(ctx workflow.Context, s *stepRun, i int) error {
	d, key := s.running[i], s.steps[i].Key
	delete(s.running, i)
	if err := r.settleLocal(ctx, d); err != nil {
		return err
	}
	if s.waitsForRoom(i, d.err) {
		return nil
	}
	s.full = false
	s.ended++
	switch {
	case d.err != nil:
		s.failed = append(s.failed, fmt.Sprintf("Step '%s' did not finish: %s", key, delegateFailureText(d.err)))
	case !d.res.Success:
		s.failed = append(s.failed, fmt.Sprintf("Step '%s' did not finish: %s", key, firstNonEmpty(d.res.ErrorMessage, "its agent failed without details")))
	default:
		o := domain.StepOutcome{Result: domain.CutStepResult(d.res.FinalResponse, len(s.steps)), TaskID: d.childTaskID}
		for _, f := range d.files {
			o.Files = append(o.Files, f.Path)
		}
		r.steps.Done[key] = o
	}
	return r.persistStatus(ctx, r.statusOnly("running"))
}

// queueFirst puts a message of the run's own before whatever people wrote meanwhile. A turn a
// runner retries is part of it: the runner sends one message, and the queue comes first.
func (r *agentRun) queueFirst(content string) {
	if m := r.runner.retryMessage; m != nil {
		content = *m + "\n\n" + content
		r.runner.retryMessage = nil
	}
	r.messageQueue = slices.Insert(r.messageQueue, 0, QueuedMessage{ID: r.ids.uuid(), Content: content, Sender: map[string]string{"type": api.SenderPlatform}})
}
