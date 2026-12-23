package workflows

import (
	"fmt"

	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

// scriptParallelCalls is how many of a script's calls run at once.
const scriptParallelCalls = 10

// scriptedCall is a tool call a script made, in the model's call that runs the script.
type scriptedCall struct {
	parent ToolCall
	script string
	n      int
	// refused is why the script gets an error the call's activity did not keep.
	refused string
}

// runCode runs the script of a code call. The script computes in an activity that calls
// nothing: each round answers with the tool calls the script waits for, and they are
// gated, approved, made, charged and logged here as the model's own calls are. The next
// round starts the script over with their answers, so a retry repeats no call.
func (r *agentRun) runCode(ctx workflow.Context, c ToolCall) error {
	args := parseArgs(c)
	allowed, _, err := r.gate(ctx, c)
	if err != nil || !allowed {
		return err
	}
	r.announce(ctx, c)
	if err := r.publish(ctx); err != nil {
		return err
	}
	started := workflow.Now(ctx).UTC()
	res, err := r.runScript(ctx, c, args)
	if err != nil && (isCancellation(err) || ctx.Err() != nil) {
		r.stoppedToolCalls = append(r.stoppedToolCalls, c)
	}
	return r.finishTool(ctx, c, args, res, err, started)
}

func (r *agentRun) runScript(ctx workflow.Context, c ToolCall, args map[string]any) (*ToolCallResult, error) {
	source, _ := args["code"].(string)
	req := RunScriptRequest{
		Principal: r.principal, TaskID: r.taskID, FilesTaskID: r.taskID, Script: r.ids.uuid(),
		Start: &ScriptStart{Source: source, Namespaces: r.cfg.Code, Now: workflow.Now(ctx).UTC()},
	}
	if t := r.sharedFilesTask(); t != "" {
		req.FilesTaskID = t
	}
	begun := workflow.Now(ctx)
	ended := func(success bool, result, failure string) *ToolCallResult {
		return &ToolCallResult{Success: success, Result: result, Error: failure, Duration: workflow.Now(ctx).Sub(begun), CostMetered: true, Source: "builtin"}
	}
	for {
		var out RunScriptResult
		if err := workflow.ExecuteActivity(activityCtx(ctx, api.ActivityRunScript, "", 0), api.ActivityRunScript, req).Get(ctx, &out); err != nil {
			return nil, err
		}
		if len(out.Pending) == 0 {
			return ended(out.Success, out.Result, out.Error), nil
		}
		if why := r.scriptOverLimit(req.Settled, len(out.Pending)); why != "" {
			return ended(false, "", why), nil
		}
		if r.paused {
			if err := workflow.Await(ctx, func() bool { return !r.paused }); err != nil {
				return nil, err
			}
		}
		r.toolCallsUsed += len(out.Pending)
		refused, err := r.scriptCalls(ctx, c, req.Script, out.Pending)
		if err != nil {
			return nil, err
		}
		req.Start, req.Settled, req.Refused = nil, req.Settled+len(out.Pending), append(req.Refused, refused...)
	}
}

// scriptOverLimit is why a script that made some calls may not make more, "" when it may.
func (r *agentRun) scriptOverLimit(made, more int) string {
	done := fmt.Sprintf(" %d calls were made and stay done.", made)
	if made+more > domain.MaxCodeCalls {
		return fmt.Sprintf("The script was stopped: it asked for more than the %d tool calls one script may make.%s Narrow the job or split it.", domain.MaxCodeCalls, done)
	}
	if total, ok := intLimit(policyExec(r.cfg.Policy).MaxToolCallsTotal); ok && r.toolCallsSpent()+more > total {
		return fmt.Sprintf("The script was stopped: its next %d calls would pass the %d tool calls this run may make.%s", more, total, done)
	}
	return ""
}

// scriptCalls makes the calls a script waits for and answers which of them have no answer kept.
func (r *agentRun) scriptCalls(ctx workflow.Context, parent ToolCall, script string, pending []ScriptCall) ([]ScriptRefusal, error) {
	calls := make([]ToolCall, len(pending))
	r.scripted = make(map[string]*scriptedCall, len(pending))
	defer func() { r.scripted = nil }()
	for i, p := range pending {
		calls[i] = ToolCall{ID: fmt.Sprintf("%s.%d", parent.ID, p.N), Name: p.Tool, Arguments: domain.PyDumps(p.Args)}
		r.scripted[calls[i].ID] = &scriptedCall{parent: parent, script: script, n: p.N}
	}
	for at := 0; at < len(calls); at += scriptParallelCalls {
		if err := r.executeRegular(ctx, calls[at:min(at+scriptParallelCalls, len(calls))]); err != nil {
			return nil, err
		}
	}
	var refused []ScriptRefusal
	for i, p := range pending {
		if why := r.scripted[calls[i].ID].refused; why != "" {
			refused = append(refused, ScriptRefusal{N: p.N, Tool: p.Tool, Error: why})
		}
	}
	return refused, nil
}

// toolRequest is a call as its activity gets it.
func (r *agentRun) toolRequest(c ToolCall, args map[string]any, granted bool) ToolCallRequest {
	req := ToolCallRequest{
		Principal: r.principal, TaskID: r.taskID, ExecutionID: r.executionID, ToolCallID: c.ID, ToolName: c.Name,
		Args: args, Binding: r.binding(c.Name), Policy: r.cfg.Policy, Counters: r.counters(),
		RunMetadata: r.metadata, PolicyApprovalGranted: granted,
	}
	if s := r.scripted[c.ID]; s != nil {
		req.Script, req.ScriptCall = s.script, s.n
	}
	return req
}

// callOffered: the model was offered the tool, or the script was.
func (r *agentRun) callOffered(c ToolCall) bool {
	if r.scripted[c.ID] != nil {
		return domain.CodeOffers(&r.cfg, c.Name)
	}
	return r.offered(c.Name)
}

// stopped is the call the conversation answers for c when the run stops: a script's
// call is not in it, the call that runs the script is.
func (r *agentRun) stopped(c ToolCall) ToolCall {
	if s := r.scripted[c.ID]; s != nil {
		return s.parent
	}
	return c
}
