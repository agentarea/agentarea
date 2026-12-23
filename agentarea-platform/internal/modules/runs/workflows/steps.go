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

const stepCallName = domain.StepCallName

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
	// stopped is the error that ended the run while its steps were still going.
	stopped error
	// full: a step was refused for want of room; none starts until a running one ends.
	full bool
	// ended counts the steps that ran and ended, endedBefore what it was when each step started.
	ended       int
	endedBefore map[int]int
	// approved is what the person who approved a held step wrote, by its key: one put back to wait for
	// room is not asked about again.
	approved map[string]string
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
			r.tellRunner(steps, state.Done, state.Ask)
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

// tellRunner starts a runner that has no session of the task yet from the task, its steps' results
// and what it was asked before: it never sees the task's conversation, which holds them.
func (r *agentRun) tellRunner(steps []api.TaskStep, done map[string]domain.StepOutcome, asked string) {
	content := domain.StepsDoneMessage(steps, done)
	if len(done) < len(steps) {
		content = domain.StepsStoppedMessage(steps, done, "The task goes on without the steps that did not finish.")
	}
	if asked != "" {
		content += "\n\n" + asked
	}
	r.steps.Ask = strings.TrimSpace(asked + "\n\n" + joinContents(r.messageQueue))
	r.runner.retryMessage = nil
	r.queueFirst(r.task().text() + "\n\n" + content)
}

// runSteps does a task that has steps: each is a child run, started once the steps it comes after
// are done, and what the last ones give is the task's result. True when the task's agent has
// something to do: the task has no steps, its check sent the result back, or someone wrote. A step that did not finish fails the run, and a retry runs only the steps that are left.
func (r *agentRun) runSteps(ctx workflow.Context, req AgentRunRequest) (bool, error) {
	steps, err := r.stepsLeft(req)
	if err != nil || steps == nil {
		return err == nil, err
	}
	if done, err := r.doSteps(ctx, steps); err != nil || !done {
		return false, err
	}
	return r.finishSteps(ctx, steps)
}

// doSteps runs the steps that are left; false when they did not all finish.
func (r *agentRun) doSteps(ctx workflow.Context, steps []api.TaskStep) (bool, error) {
	r.status = StatusExecuting
	if err := r.checkMonthlySpendCap(ctx); err != nil {
		return false, err
	}
	if r.monthlyCapMessage != "" {
		r.recordUnsuccessfulTermination(ReasonMonthlyCap, r.monthlyCapMessage)
		return false, nil
	}
	s := &stepRun{steps: steps, started: map[string]bool{}, running: map[int]*delegation{}, finished: workflow.NewBufferedChannel(ctx, len(steps)),
		endedBefore: map[int]int{}, approved: map[string]string{}}
	for k := range r.steps.Done {
		s.started[k] = true
	}
	for {
		if s.stopped == nil && r.paused {
			s.stopped = workflow.Await(ctx, func() bool { return !r.paused })
		}
		if s.stopped == nil && len(s.failed) == 0 && !s.full {
			s.stopped = r.startReadySteps(ctx, s)
		}
		if len(s.running) == 0 {
			break
		}
		var i int
		s.finished.Receive(ctx, &i)
		if err := r.settleStep(ctx, s, i); err != nil && s.stopped == nil {
			s.stopped = err
		}
		if s.stopped == nil {
			s.stopped = ctx.Err()
		}
	}
	if s.stopped != nil {
		r.queueFirst(domain.StepsStoppedMessage(steps, r.steps.Done, "The run was s.stopped."))
		return false, s.stopped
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
	return true, nil
}

const (
	stepsRefused = acceptanceNotice + "\n\nIt did not accept the result the steps gave. The checking agent's notes:\n\n"
	stepsWritten = "What follows was written into the task while its steps ran, and none of them saw it. Revise the result to " +
		"meet it, doing yourself what that takes, and give the result in full."
)

// finishSteps ends the task with what its steps gave, once its check accepts that. The task's agent
// starts, and it answers true, only when the check sent the result back or someone wrote.
func (r *agentRun) finishSteps(ctx workflow.Context, steps []api.TaskStep) (toAgent bool, err error) {
	done := r.steps.Done
	result, files := domain.StepsResult(steps, done)
	r.runner.retryMessage = nil
	if r.runner.on {
		// A runner reads single messages: it is told when it has something to do.
		defer func() {
			if toAgent {
				r.conversationSeeded = true
				r.tellRunner(steps, done, "")
				return
			}
			r.steps.Ask = joinContents(r.messageQueue)
			r.queueFirst(domain.StepsDoneMessage(steps, done))
		}()
	} else if err := r.tellAgent(ctx, domain.StepsDoneMessage(steps, done)); err != nil {
		return false, err
	}
	if a, ok := r.acceptance(); ok && !r.written() {
		refused, err := r.accept(ctx, a, result, files)
		if err != nil {
			return false, err
		}
		if refused != nil {
			r.stepsOver(done)
			r.queueFirst(stepsRefused + refused.notes + "\n\nRevise the result yourself and give it in full.")
			if refused.blocked != "" {
				r.toPerson(result, refused)
			}
			return refused.blocked == "", nil
		}
	}
	r.stepsOver(done)
	if r.written() {
		r.queueFirst(stepsWritten)
		return true, nil
	}
	total, own, tokens := r.cost, r.ownCost(), r.tokensUsed
	r.success, r.finalResponse, r.status = true, result, StatusCompleted
	r.completedStatus = &TaskStatus{Status: "completed", Response: result, Artifacts: files, ValidationState: r.validationState,
		TotalCost: &total, OwnCost: &own, TokensUsed: &tokens}
	window, waits := r.followUpWindow()
	if r.awaitingInput = waits; waits {
		r.emit(ctx, domain.EventTaskAwaitingFollowUp, map[string]any{
			"state": "awaiting_follow_up", "timeout_seconds": int(window.Seconds()), "final_response": result,
		})
	}
	if err := r.publishAnswer(ctx); err != nil || !waits {
		return false, err
	}
	return r.nextAssignment(ctx)
}

// written: someone wrote into the task, or used a form of it, and nothing has answered yet.
func (r *agentRun) written() bool { return len(r.messageQueue) > 0 || len(r.a2uiQueue) > 0 }

// tellAgent puts what the steps gave into the conversation of the task's agent, which has taken no
// turn: what it is asked next finds it there.
func (r *agentRun) tellAgent(ctx workflow.Context, content string) error {
	first := r.iteration == 0
	r.seedConversation(ctx, first)
	if first {
		r.iteration, r.assignment.Iteration = 1, 1
	}
	r.messages = append(r.messages, QueuedMessage{Content: content, Sender: map[string]string{"type": api.SenderPlatform}}.message())
	return r.publish(ctx)
}

// startReadySteps starts every step that waits for nothing. Each gets an equal share of what the
// run has left, counting the steps still to come and the task's check, so no early step spends
// what a later one needs.
func (r *agentRun) startReadySteps(ctx workflow.Context, s *stepRun) error {
	ready := domain.ReadySteps(s.steps, s.started, r.steps.Done)
	if len(ready) == 0 {
		return nil
	}
	parts := len(s.steps) - len(s.started)
	if _, checked := r.acceptance(); checked {
		parts++
	}
	share := divInt(maxDec(r.remaining().Sub(s.reserved()), money.Zero()), parts)
	if share.Sign() <= 0 {
		s.failed = append(s.failed, fmt.Sprintf("Step '%s' did not start: no budget remains for it.", s.steps[ready[0]].Key))
		return nil
	}
	var params map[string]any
	if r.goal != nil {
		params = r.goal.Context
	}
	actions := make(map[int]domain.ToolAction, len(ready))
	for _, i := range ready {
		step := s.steps[i]
		actions[i] = r.stepAction(ctx, step)
		if _, ok := s.approved[step.Key]; ok && actions[i] == domain.ToolRequireApproval {
			actions[i] = domain.ToolAllow
		}
		switch {
		case actions[i] == domain.ToolDeny:
			s.failed = append(s.failed, fmt.Sprintf("Step '%s' did not start: not permitted by policy.", step.Key))
		case actions[i] == domain.ToolRequireApproval && !domain.StepApprovalsAllowed(params):
			s.failed = append(s.failed, fmt.Sprintf("Step '%s' did not start: it needs a person's approval, and this task has no one to ask.", step.Key))
		}
	}
	if len(s.failed) > 0 {
		return nil
	}
	var start, held []int
	for _, i := range ready {
		step := s.steps[i]
		d := &delegation{call: ToolCall{ID: "step-" + r.executionID + "-" + r.ids.uuid(), Name: stepCallName}, budget: share, step: &step,
			local:   &api.Delegate{AgentID: step.AgentID, AgentName: step.AgentName},
			message: domain.StepMessage(r.task().text(), step, s.steps, r.steps.Done)}
		s.started[step.Key], s.running[i] = true, d
		if actions[i] == domain.ToolRequireApproval {
			held = append(held, i)
			continue
		}
		r.announceStep(ctx, s, i)
		start = append(start, i)
	}
	err := r.holdSteps(ctx, s, held)
	if err == nil && len(start) > 0 {
		err = r.publish(ctx)
	}
	r.launchSteps(ctx, s, start, err)
	return err
}

// announceStep records that the step s.running has at i starts now.
func (r *agentRun) announceStep(ctx workflow.Context, s *stepRun, i int) {
	d := s.running[i]
	s.endedBefore[i] = s.ended
	if note := s.approved[d.step.Key]; note != "" {
		d.message += "\n\nThe person who approved this step added:\n\n" + note
	}
	r.emit(ctx, domain.EventDelegationStarted, d.named(map[string]any{
		"tool_name": d.call.Name, "tool_call_id": d.call.ID, "iteration": r.iteration, "message": truncateRunes(d.step.Ask, 200),
		"target_agent_id": d.step.AgentID, "target_agent_name": d.step.AgentName, "reserved_budget": d.budget.String(),
	}))
}

// launchSteps runs the announced steps at the indexes; with err, each ends with it instead.
func (r *agentRun) launchSteps(ctx workflow.Context, s *stepRun, indexes []int, err error) {
	for _, i := range indexes {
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
}

// settleStep records a step that ended, and how far the steps got, so a run that dies before its
// end does not pay for it twice; an error means the run itself was stopped.
func (r *agentRun) settleStep(ctx workflow.Context, s *stepRun, i int) error {
	d, key := s.running[i], s.steps[i].Key
	if d.approval != nil {
		return r.settleHeldStep(ctx, s, i)
	}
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
		o := domain.StepOutcome{Result: domain.CutStepResult(d.res.FinalResponse, s.steps[i], s.steps), TaskID: d.childTaskID}
		for _, f := range d.files {
			o.Files = append(o.Files, f.Path)
		}
		r.steps.Done[key] = o
	}
	return r.persistStatus(ctx, r.statusOnly(r.stepsStatus()))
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
