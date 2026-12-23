package workflows

import (
	"errors"
	"time"

	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

const (
	delegationStopped = "The run was stopped while the delegated agent was running."
	// workspaceTaskKey names, in a subtask's metadata, the task whose files it works on.
	workspaceTaskKey = "workspace_task_id"
	// versionDelegateChargesSpend: a delegate that fails or is stopped charges what the
	// ledger says it spent; before it, the whole share it was given.
	versionDelegateChargesSpend = "delegate-charges-its-spend"
	// versionSubtaskOwnFiles: a subtask works on files of its own, handed its parent's at the
	// start and delivering its outputs/ back at the end; before it, on its parent's.
	versionSubtaskOwnFiles = "subtask-own-files"
	// versionDelegateChargesAssignment: a subtask charges its parent what its assignment cost,
	// a continued one what it spent since it was continued; before it, its running total.
	versionDelegateChargesAssignment = "delegate-charges-its-assignment"
	// versionCloseStoppedChild: a delegation that ends in an error closes the subtask when its
	// own run left it open; before it, such a subtask stayed submitted or running.
	versionCloseStoppedChild = "close-stopped-child"
	// versionResumeCommandReceived: a message that reopens a closed task is recorded as a
	// command.received; before it, only as message.queued. The event takes an id from the
	// run's counter, so runs recorded before it must replay without it.
	versionResumeCommandReceived = "resume-command-received"
	// versionChildRowSettles: the activity that stores a subtask finishes even when the
	// delegating run is stopped meanwhile, so the subtask is known and closed; before it, a
	// stop left the row it may have stored open.
	versionChildRowSettles = "child-row-settles"
)

// delegation is one call handed to another agent: a local one runs as a child run, a
// remote one as a RemoteDelegationWorkflow.
type delegation struct {
	call    ToolCall
	message string
	// continues is the child task a call to a local delegate continues; "" starts a new one.
	continues string
	local     *api.Delegate
	budget    money.Decimal
	remote    *api.RemoteAgentBinding
	req       ToolCallRequest
	// step is the step of the run's saved task the child does; nil for a call of the model's.
	step *api.TaskStep
	// saved is the saved task the called tool runs; nil for any other delegation.
	saved *api.SavedTask
	// approval is the decision a step waits for before it starts; nil once it is made, or none is needed.
	approval *Escalation
	// keepsFiles: nothing the child writes comes into the run's workspace.
	keepsFiles bool

	childTaskID string
	// onRunner: the child runs on its client's runner, whose spend only the ledger knows.
	onRunner bool
	// spentBefore is what the ledger had a continued child spend before this assignment.
	spentBefore *money.Decimal
	// files is what the child delivered into the run's workspace.
	files  []DeliveredFile
	res    AgentRunResult
	answer RemoteDelegationResult
	err    error
	// content is the call's tool message once it settled.
	content string
	settled bool
}

// work is what the child is set to do of its own: a step of the run's task, or a saved task.
func (d *delegation) work() *api.TaskStep {
	if d.saved != nil {
		return &d.saved.Work
	}
	return d.step
}

func (r *agentRun) delegates(c ToolCall) bool {
	_, local := r.cfg.Delegates[c.Name]
	return local || r.cfg.Bindings[c.Name].Source == "remote_agent"
}

// delegateAll starts every delegation of a turn at once, each local one with an equal
// share of what the run has left, and answers them in the order they were made. Each
// result is announced as it arrives; only a stop or a failure to record ends the turn.
func (r *agentRun) delegateAll(ctx workflow.Context, calls []ToolCall) error {
	local := 0
	for _, c := range calls {
		if _, ok := r.cfg.Delegates[c.Name]; ok {
			local++
		}
	}
	var share money.Decimal
	if local > 0 {
		remaining := r.remaining()
		if remaining.Sign() <= 0 {
			return nonRetryable("no inference budget remains for agent delegation", ErrBudgetExceeded)
		}
		share = divInt(remaining, local)
	}
	var ds []*delegation
	for _, c := range calls {
		d, err := r.startDelegation(ctx, c, share)
		if err != nil {
			return err
		}
		if d != nil {
			ds = append(ds, d)
		}
	}
	if err := r.publish(ctx); err != nil || len(ds) == 0 {
		return err
	}
	finished := workflow.NewBufferedChannel(ctx, len(ds))
	for i, d := range ds {
		workflow.Go(ctx, func(ctx workflow.Context) {
			r.runDelegation(ctx, d)
			finished.Send(ctx, i)
		})
	}
	var first error
	answered := 0
	for range ds {
		var i int
		finished.Receive(ctx, &i)
		if err := r.settleDelegation(ctx, ds[i]); err != nil && first == nil {
			first = err
		}
		for ; answered < len(ds) && ds[answered].settled; answered++ {
			r.toolMessage(ds[answered].call, ds[answered].content)
		}
		if first == nil && ctx.Err() == nil {
			first = r.publish(ctx)
		}
	}
	return first
}

// startDelegation gates a call and announces it; nil when the gate refused it.
func (r *agentRun) startDelegation(ctx workflow.Context, c ToolCall, share money.Decimal) (*delegation, error) {
	allowed, granted, err := r.gate(ctx, c)
	if err != nil || !allowed {
		return nil, err
	}
	args := parseArgs(c)
	message, _ := args["message"].(string)
	d := &delegation{call: c, message: message}
	data := map[string]any{"tool_name": c.Name, "tool_call_id": c.ID, "iteration": r.iteration, "message": truncateRunes(message, 200)}
	if target, ok := r.cfg.Delegates[c.Name]; ok {
		d.local, d.budget, d.saved = &target, share, target.Saved
		data["target_agent_id"], data["target_agent_name"] = target.AgentID, target.AgentName
		data["reserved_budget"] = share.String()
		if id, _ := args["task_id"].(string); id != "" {
			d.continues = id
			data["child_task_id"], data["continued"] = id, true
		}
		if d.saved != nil {
			data["task_definition_id"], data["task_name"] = d.saved.Work.DefinitionID, d.saved.Work.Name
			if d.continues == "" {
				d.message = domain.SavedTaskMessage(d.saved.Work.Ask, message)
			}
		}
	} else {
		b := r.cfg.Bindings[c.Name]
		d.remote = b.RemoteAgent
		if d.remote == nil {
			d.remote = &api.RemoteAgentBinding{}
		}
		d.req = ToolCallRequest{
			Principal: r.principal, TaskID: r.taskID, ExecutionID: r.executionID, ToolCallID: c.ID, ToolName: c.Name,
			Args: args, Binding: b, Policy: r.cfg.Policy, Counters: r.counters(), RunMetadata: r.metadata, PolicyApprovalGranted: granted,
		}
		data["target_agent_id"], data["target_agent_name"], data["remote"] = nil, d.remote.AgentName, true
	}
	r.emit(ctx, domain.EventDelegationStarted, data)
	return d, nil
}

func (r *agentRun) childOptions(ctx workflow.Context, id string, timeout time.Duration) workflow.Context {
	return workflow.WithChildOptions(ctx, workflow.ChildWorkflowOptions{
		WorkflowID: id, TaskQueue: r.queue, WorkflowExecutionTimeout: timeout,
		ParentClosePolicy: enumspb.PARENT_CLOSE_POLICY_TERMINATE, WaitForCancellation: true,
	})
}

// runDelegation waits for the delegated agent; it touches nothing the turn records.
func (r *agentRun) runDelegation(ctx workflow.Context, d *delegation) {
	c := d.call
	if d.local != nil {
		d.res, d.err = r.runChild(ctx, d, "delegation-"+r.executionID+"-"+c.ID)
		return
	}
	req := RemoteDelegationRequest{Call: d.req, Deadline: r.remoteDeadline(ctx)}
	cctx := r.childOptions(ctx, "remote-delegation-"+r.executionID+"-"+c.ID, delegationTimeout)
	d.err = workflow.ExecuteChildWorkflow(cctx, api.WorkflowRemoteDelegation, req).Get(ctx, &d.answer)
}

// remoteDeadline is when a remote call stops waiting: the delegation limit, or sooner the
// last moment the run can still record its own end.
func (r *agentRun) remoteDeadline(ctx workflow.Context) time.Time {
	end := workflow.Now(ctx).UTC().Add(delegationTimeout - remoteDeadlineMargin)
	if hc := r.hardCap(ctx); hc != nil && hc.Before(end) {
		end = *hc
	}
	return end
}

func childStoppedAlone(ctx workflow.Context, err error) bool {
	_, child := errors.AsType[*temporal.ChildWorkflowExecutionError](err)
	return child && temporal.IsCanceledError(err) && ctx.Err() == nil
}

// named adds, to an event's data, the step the delegation does.
func (d *delegation) named(data map[string]any) map[string]any {
	if d.step != nil {
		data["step"], data["step_name"] = d.step.Key, d.step.Name
	}
	return data
}

func (d *delegation) settle(content domain.Ordered) {
	d.content, d.settled = domain.PyDumps(content), true
}

func (r *agentRun) settleDelegation(ctx workflow.Context, d *delegation) error {
	if d.local != nil {
		return r.settleLocal(ctx, d)
	}
	return r.settleRemote(ctx, d)
}

// settleLocal hands back a local delegate's answer.
func (r *agentRun) settleLocal(ctx workflow.Context, d *delegation) error {
	c, target, res, err := d.call, *d.local, d.res, d.err
	if err == nil {
		envelope := domain.Ordered{{Key: "status", Value: "completed"}, {Key: "agent", Value: target.AgentName}, {Key: "task_id", Value: d.childTaskID}}
		if res.Success {
			envelope = append(envelope, domain.KV{Key: "final_response", Value: firstNonEmpty(res.FinalResponse, "(Agent completed without response)")})
		} else {
			envelope[0].Value = "failed"
			envelope = append(envelope, domain.KV{Key: "error", Value: firstNonEmpty(res.ErrorMessage, "(Agent failed without details)")})
		}
		if len(d.files) > 0 {
			envelope = append(envelope, domain.KV{Key: "files", Value: deliveredFiles(d.files)})
		}
		spent := res.assignmentCost()
		envelope = append(envelope, domain.KV{Key: "iterations", Value: res.ReasoningIterations}, domain.KV{Key: "cost_usd", Value: floatOf(spent)})
		d.settle(envelope)
		r.emit(ctx, domain.EventDelegationCompleted, d.named(map[string]any{
			"tool_name": c.Name, "tool_call_id": c.ID, "target_agent_id": target.AgentID, "target_agent_name": target.AgentName,
			"child_task_id": d.childTaskID, "success": res.Success, "iteration": r.iteration,
			"child_iterations": res.ReasoningIterations, "child_cost": floatOf(spent), "reserved_budget": d.budget.String(),
		}))
		if spent.Sign() > 0 {
			r.delegatedCost = r.delegatedCost.Add(spent)
			r.cost = r.cost.Add(spent)
		}
		return nil
	}
	alone := childStoppedAlone(ctx, err)
	if isCancellation(err) || ctx.Err() != nil {
		r.closeStoppedChild(ctx, d, "cancelled", "The run that delegated this task was stopped.")
	} else {
		r.closeStoppedChild(ctx, d, "failed", delegateFailureText(err))
	}
	if (isCancellation(err) || ctx.Err() != nil) && !alone {
		if serr := r.recordStoppedDelegation(ctx, d, target); serr != nil {
			return errors.Join(err, serr)
		}
		return err
	}
	var spent *money.Decimal
	if d.childTaskID != "" {
		s := d.budget
		if alone || workflow.GetVersion(ctx, versionDelegateChargesSpend, workflow.DefaultVersion, 1) == 1 {
			var serr error
			if s, serr = r.delegatedSpend(ctx, d.childTaskID); serr != nil {
				d.settle(domain.Ordered{{Key: "status", Value: "failed"}, {Key: "agent", Value: target.AgentName}, {Key: "error", Value: failureText(serr)}})
				return serr
			}
			s = since(s, d.spentBefore)
		}
		spent = &s
		r.delegatedCost = r.delegatedCost.Add(s)
		r.cost = r.cost.Add(s)
	}
	text, status := delegateFailureText(err), "failed"
	if alone {
		text, status = "The delegated agent's run was cancelled before it finished.", "cancelled"
	}
	d.settle(domain.Ordered{{Key: "status", Value: status}, {Key: "agent", Value: target.AgentName}, {Key: "error", Value: text}})
	data := map[string]any{
		"tool_name": c.Name, "tool_call_id": c.ID, "target_agent_id": target.AgentID, "target_agent_name": target.AgentName,
		"child_task_id": nullable(d.childTaskID), "error": text, "iteration": r.iteration, "reserved_budget": d.budget.String(),
	}
	if spent != nil {
		data["child_cost"] = floatOf(*spent)
	}
	if alone {
		data["cancelled"] = true
	}
	r.emit(ctx, domain.EventDelegationFailed, d.named(data))
	return nil
}

// settleRemote hands back a remote delegate's answer, and charges what its send cost.
func (r *agentRun) settleRemote(ctx workflow.Context, d *delegation) error {
	c, name := d.call, d.remote.AgentName
	data := map[string]any{
		"tool_name": c.Name, "tool_call_id": c.ID, "target_agent_id": nil, "target_agent_name": name, "remote": true, "iteration": r.iteration,
	}
	if d.err == nil {
		a := d.answer.Answer
		r.chargeTool(a)
		if a.ServiceCost.Sign() > 0 {
			r.serviceCostUsed = r.serviceCostUsed.Add(a.ServiceCost)
			r.enforceAgentSpendCap()
		}
		envelope := domain.Ordered{{Key: "status", Value: "completed"}, {Key: "agent", Value: name}, {Key: "task_id", Value: nullable(d.answer.TaskID)}}
		if a.Success {
			envelope = append(envelope, domain.KV{Key: "final_response", Value: firstNonEmpty(a.Result, "(Agent completed without response)")})
		} else {
			envelope[0].Value = "failed"
			envelope = append(envelope, domain.KV{Key: "error", Value: firstNonEmpty(a.Error, a.Result, "(Agent failed without details)")})
		}
		d.settle(envelope)
		mergeInto(data, map[string]any{
			"remote_task_id": nullable(d.answer.TaskID), "success": a.Success, "execution_time": a.Duration.Seconds(),
			"service_cost": a.ServiceCost.String(), "payment": paymentValue(a.Payments),
		})
		r.emit(ctx, domain.EventDelegationCompleted, data)
		return nil
	}
	alone := childStoppedAlone(ctx, d.err)
	if (isCancellation(d.err) || ctx.Err() != nil) && !alone {
		d.settle(domain.Ordered{{Key: "status", Value: "cancelled"}, {Key: "agent", Value: name}, {Key: "task_id", Value: nil}, {Key: "error", Value: delegationStopped}})
		mergeInto(data, map[string]any{"cancelled": true, "error": delegationStopped})
		r.emit(ctx, domain.EventDelegationFailed, data)
		return d.err
	}
	text, status := failureText(d.err), "failed"
	if alone {
		text, status = "The remote delegation was cancelled before it finished.", "cancelled"
		data["cancelled"] = true
	}
	d.settle(domain.Ordered{{Key: "status", Value: status}, {Key: "agent", Value: name}, {Key: "error", Value: text}})
	data["error"] = text
	r.emit(ctx, domain.EventDelegationFailed, data)
	return nil
}

// runChild runs a local delegation as the child workflow childID, noting in d the task it runs as.
func (r *agentRun) runChild(ctx workflow.Context, d *delegation, childID string) (AgentRunResult, error) {
	target, message, continues, budget := *d.local, d.message, d.continues, d.budget
	own := workflow.GetVersion(ctx, versionSubtaskOwnFiles, workflow.DefaultVersion, 1) == 1
	charges := workflow.GetVersion(ctx, versionDelegateChargesAssignment, workflow.DefaultVersion, 1) == 1
	var created CreateDelegationTaskResult
	var resume *RunResume
	rowCtx := ctx
	if workflow.GetVersion(ctx, versionChildRowSettles, workflow.DefaultVersion, 1) == 1 {
		var cancel workflow.CancelFunc
		rowCtx, cancel = workflow.NewDisconnectedContext(ctx)
		defer cancel()
	}
	if continues != "" {
		req := ContinueDelegationTaskRequest{
			Principal: r.principal, ParentTaskID: r.taskID, ChildTaskID: continues, TargetAgentID: target.AgentID,
			TargetAgentName: target.AgentName, ParentPolicy: r.cfg.Policy, RunBudget: &budget, ExecutionID: childID,
		}
		if d.saved != nil {
			req.DefinitionID = d.saved.Work.DefinitionID
		}
		var out ContinueDelegationTaskResult
		if err := workflow.ExecuteActivity(activityCtx(rowCtx, api.ActivityContinueDelegationTask, "", 0), api.ActivityContinueDelegationTask, req).Get(rowCtx, &out); err != nil {
			return AgentRunResult{}, err
		}
		if out.Created.Status != "created" || out.Created.TaskID == "" {
			return AgentRunResult{}, temporal.NewApplicationError("Failed to continue the delegated task: "+out.Created.Error, "ApplicationError")
		}
		created, resume = out.Created, &out.Resume
		d.childTaskID = created.TaskID
		resume.Message, resume.Sender = message, map[string]string{"type": "agent", "id": r.principal.AgentID}
		if charges {
			before, err := r.delegatedSpend(ctx, created.TaskID)
			if err != nil {
				return AgentRunResult{}, err
			}
			d.spentBefore = &before
		}
	} else {
		req := CreateDelegationTaskRequest{
			Principal: r.principal, ParentTaskID: r.taskID, TargetAgentID: target.AgentID, TargetAgentName: target.AgentName,
			Message: message, ParentPolicy: r.cfg.Policy, RunBudget: &budget, ExecutionID: childID,
			WorkspaceTaskID: r.filesTask(), OwnFiles: own, Acceptance: d.call.Name == acceptanceCallName, Step: d.work(),
		}
		if d.saved != nil {
			req.SavedTask, req.Steps = true, d.saved.Steps
		}
		if err := workflow.ExecuteActivity(activityCtx(rowCtx, api.ActivityCreateDelegationTask, "", 0), api.ActivityCreateDelegationTask, req).Get(rowCtx, &created); err != nil {
			return AgentRunResult{}, err
		}
		if created.Status != "created" || created.TaskID == "" {
			kind := "ApplicationError"
			if d.step != nil && created.NoRoom {
				kind = errNoRoom
			}
			return AgentRunResult{}, temporal.NewApplicationError("Failed to create delegation task: "+created.Error, kind)
		}
	}
	d.childTaskID = created.TaskID
	if err := ctx.Err(); err != nil {
		return AgentRunResult{}, err
	}
	child := AgentRunRequest{
		TaskID: created.TaskID, AgentID: target.AgentID, UserID: r.principal.UserID, WorkspaceID: r.principal.WorkspaceID,
		TaskQuery: message, Policy: created.Policy, Resume: resume,
		WorkflowMetadata: map[string]any{
			"source": "agent_delegation", "parent_execution_id": r.executionID,
			"parent_agent_id": r.principal.AgentID, "parent_task_id": r.taskID,
		},
	}
	if work := d.work(); work != nil {
		if d.step != nil {
			for _, k := range api.StepInheritedMetadata() {
				if v, ok := r.metadata[k]; ok {
					child.WorkflowMetadata[k] = v
				}
			}
		} else if len(d.saved.Steps) > 0 {
			steps, err := api.StepsMetadata(d.saved.Steps)
			if err != nil {
				return AgentRunResult{}, err
			}
			child.WorkflowMetadata[api.StepsMetadataKey] = steps
		}
		child.TaskParameters, child.Selections = work.Parameters, selectionsOf(work.Parameters, child.WorkflowMetadata)
		if work.Acceptance != nil {
			child.WorkflowMetadata[acceptanceKey] = work.Acceptance.Metadata()
		}
	}
	// A child on a runner delivers its outputs/ into the parent's files itself.
	handOver := own && created.RunnerClientID == ""
	if !handOver {
		child.WorkflowMetadata[workspaceTaskKey] = r.filesTask()
	}
	var base map[string]string
	if handOver {
		var h HandOverFilesResult
		req := HandOverFilesRequest{Principal: r.principal, ParentTaskID: r.filesTask(), ChildTaskID: created.TaskID}
		if err := workflow.ExecuteActivity(activityCtx(ctx, api.ActivityHandOverFiles, "", 0), api.ActivityHandOverFiles, req).Get(ctx, &h); err != nil {
			return AgentRunResult{}, err
		}
		base = h.Base
	}
	for _, k := range []string{"end_user_id", "app_metadata"} {
		if v, ok := r.metadata[k]; ok {
			child.WorkflowMetadata[k] = v
		}
	}
	if created.RunnerClientID != "" {
		child.WorkflowMetadata[runnerClientKey] = created.RunnerClientID // pragma: allowlist secret
		d.onRunner = true
	}
	var res AgentRunResult
	timeout := delegationTimeout
	if d.saved != nil && len(d.saved.Steps) > 0 {
		timeout = savedStepsTimeout
	}
	if err := workflow.ExecuteChildWorkflow(r.childOptions(ctx, childID, timeout), api.WorkflowAgentExecution, child).Get(ctx, &res); err != nil {
		return res, err
	}
	if handOver && res.Success && !d.keepsFiles {
		delivered, err := r.deliverFiles(ctx, created.TaskID, base)
		if err != nil {
			return res, err
		}
		d.files = delivered
	}
	if d.onRunner {
		var s DelegatedSpendResult
		req := DelegatedSpendRequest{Principal: r.principal, TaskID: created.TaskID}
		if err := workflow.ExecuteActivity(activityCtx(ctx, api.ActivityDelegatedTaskSpend, "", 0), api.ActivityDelegatedTaskSpend, req).Get(ctx, &s); err != nil {
			return res, err
		}
		res.TotalCost, res.AssignmentCost = s.Spent, nil
		if charges {
			res.AssignmentCost = ptr(since(s.Spent, d.spentBefore))
		}
	}
	if !charges {
		res.AssignmentCost = nil
	}
	return res, nil
}

// deliverFiles brings what a child changed under outputs/ into the run's files. Children that
// finish together deliver one at a time, so each sees what the one before it wrote.
func (r *agentRun) deliverFiles(ctx workflow.Context, childTaskID string, base map[string]string) ([]DeliveredFile, error) {
	if r.filesMu == nil {
		r.filesMu = workflow.NewMutex(ctx)
	}
	if err := r.filesMu.Lock(ctx); err != nil {
		return nil, err
	}
	defer r.filesMu.Unlock()
	var out DeliverFilesResult
	req := DeliverFilesRequest{Principal: r.principal, ChildTaskID: childTaskID, ParentTaskID: r.filesTask(), Base: base}
	err := workflow.ExecuteActivity(activityCtx(ctx, api.ActivityDeliverFiles, "", 0), api.ActivityDeliverFiles, req).Get(ctx, &out)
	return out.Files, err
}

// deliveredFiles is what a delegate's result says about the files it delivered.
func deliveredFiles(files []DeliveredFile) []any {
	out := make([]any, 0, len(files))
	for _, f := range files {
		if f.Wanted == "" {
			out = append(out, f.Path)
			continue
		}
		out = append(out, domain.Ordered{{Key: "path", Value: f.Path}, {Key: "note", Value: "this subtask's " + f.Wanted + ", saved under this name because " + f.Wanted + " holds another subtask's file; nothing was overwritten"}})
	}
	return out
}

// since is what the ledger's spend of a subtask grew by since before; all of it without before.
func since(spent money.Decimal, before *money.Decimal) money.Decimal {
	if before == nil {
		return spent
	}
	return maxDec(spent.Sub(*before), money.Zero())
}

// closeStoppedChild closes a subtask its own run left open: one whose run never started, or
// that Temporal ended (a timeout) before it recorded its end. A subtask that recorded its end
// is left as it is.
func (r *agentRun) closeStoppedChild(ctx workflow.Context, d *delegation, status, reason string) {
	if d.childTaskID == "" || workflow.GetVersion(ctx, versionCloseStoppedChild, workflow.DefaultVersion, 1) != 1 {
		return
	}
	dctx, cancel := workflow.NewDisconnectedContext(ctx)
	defer cancel()
	req := CloseStoppedTaskRequest{Principal: r.principal, TaskID: d.childTaskID, Status: status, Reason: reason}
	if err := workflow.ExecuteActivity(activityCtx(dctx, api.ActivityCloseStoppedTask, "", 0), api.ActivityCloseStoppedTask, req).Get(dctx, nil); err != nil {
		workflow.GetLogger(ctx).Error("closing a stopped subtask failed", "task_id", d.childTaskID, "error", err)
	}
}

// delegatedSpend is what a delegated task spent, as the ledger has it.
func (r *agentRun) delegatedSpend(ctx workflow.Context, taskID string) (money.Decimal, error) {
	var s DelegatedSpendResult
	req := DelegatedSpendRequest{Principal: r.principal, TaskID: taskID}
	err := workflow.ExecuteActivity(activityCtx(ctx, api.ActivityDelegatedTaskSpend, "", 0), api.ActivityDelegatedTaskSpend, req).Get(ctx, &s)
	return s.Spent, err
}

// recordStoppedDelegation charges a delegate stopped with its parent what it spent; the
// parent's context is done by then, so the ledger is read on a disconnected one.
func (r *agentRun) recordStoppedDelegation(ctx workflow.Context, d *delegation, target api.Delegate) error {
	d.settle(domain.Ordered{
		{Key: "status", Value: "cancelled"}, {Key: "agent", Value: target.AgentName},
		{Key: "task_id", Value: nullable(d.childTaskID)}, {Key: "error", Value: delegationStopped},
	})
	data := map[string]any{
		"tool_name": d.call.Name, "tool_call_id": d.call.ID, "target_agent_id": target.AgentID, "target_agent_name": target.AgentName,
		"child_task_id": nullable(d.childTaskID), "cancelled": true, "error": delegationStopped, "reserved_budget": d.budget.String(), "iteration": r.iteration,
	}
	if d.childTaskID != "" {
		spent := d.budget
		if workflow.GetVersion(ctx, versionDelegateChargesSpend, workflow.DefaultVersion, 1) == 1 {
			dctx, cancel := workflow.NewDisconnectedContext(ctx)
			defer cancel()
			var err error
			if spent, err = r.delegatedSpend(dctx, d.childTaskID); err != nil {
				return err
			}
			spent = since(spent, d.spentBefore)
		}
		r.delegatedCost = r.delegatedCost.Add(spent)
		r.cost = r.cost.Add(spent)
		data["child_cost"] = floatOf(spent)
	}
	r.emit(ctx, domain.EventDelegationFailed, d.named(data))
	return nil
}

// delegateFailureText is why a delegated run failed, in the words the run itself gave:
// the reason under Temporal's child and activity wrappers, which say only where it failed.
func delegateFailureText(err error) string {
	if a := appErr(err); a != nil && a.Message() != "" {
		return a.Message()
	}
	return failureText(err)
}
