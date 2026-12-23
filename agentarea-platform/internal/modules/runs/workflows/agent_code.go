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
	// answer is how many bytes of answer the script will read.
	answer int
}

// scriptSpend is what a script used of its bounds.
type scriptSpend struct{ calls, args, answers int }

// maxRefusalChars is how much of a refusal the script reads: it goes with every later round.
const maxRefusalChars = 1000

// scriptFailed is all an event says of a failed script. Its log and errors can hold what
// its calls answered, so they are in the conversation, read with the task's authority.
const scriptFailed = "The code failed."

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
	if err == nil && !res.Success {
		return r.recordScriptFailure(ctx, c, args, *res)
	}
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
	var used scriptSpend
	for {
		var out RunScriptResult
		if err := workflow.ExecuteActivity(activityCtx(ctx, api.ActivityRunScript, "", 0), api.ActivityRunScript, req).Get(ctx, &out); err != nil {
			if used.calls == 0 || isCancellation(err) || ctx.Err() != nil {
				return nil, err
			}
			return ended(false, "", fmt.Sprintf("The platform could not finish the script: %s. Its %d calls were made and stay done: "+
				"do not make a change again.", failureText(err), used.calls)), nil
		}
		if len(out.Pending) == 0 {
			return ended(out.Success, out.Result, out.Error), nil
		}
		for _, p := range out.Pending {
			used.args += len(domain.PyDumpsCompact(p.Args))
		}
		if why := r.scriptOverLimit(used, len(out.Pending)); why != "" {
			return ended(false, "", why), nil
		}
		if r.paused {
			if err := workflow.Await(ctx, func() bool { return !r.paused }); err != nil {
				return nil, err
			}
		}
		r.toolCallsUsed += len(out.Pending)
		used.calls += len(out.Pending)
		refused, answers, err := r.scriptCalls(ctx, c, req.Script, req.Settled, out.Pending)
		if err != nil {
			return nil, err
		}
		used.answers += answers
		req.Start, req.Settled, req.Refused = nil, req.Settled+len(out.Pending), append(req.Refused, refused...)
	}
}

// scriptOverLimit is why a script may not make more calls, "" when it may. The policy's
// limit per turn bounds the calls of one model reply, not a script's; it bounds how many
// of them run at once.
func (r *agentRun) scriptOverLimit(used scriptSpend, more int) string {
	done := fmt.Sprintf(" %d calls were made and stay done.", used.calls)
	switch {
	case used.calls+more > domain.MaxCodeCalls:
		return fmt.Sprintf("The script was stopped: it asked for more than the %d tool calls one script may make.%s Narrow the job or split it.", domain.MaxCodeCalls, done)
	case used.args > domain.MaxCodeArgsChars:
		return fmt.Sprintf("The script was stopped: the arguments of its calls take more than %d MB together.%s Split the job, or send large content as files.", domain.MaxCodeArgsChars>>20, done)
	case used.answers > domain.MaxCodeAnswerBytes:
		return fmt.Sprintf("The script was stopped: the answers of its calls take more than %d MB together.%s Ask for less at once or split the job.", domain.MaxCodeAnswerBytes>>20, done)
	}
	if total, ok := intLimit(policyExec(r.cfg.Policy).MaxToolCallsTotal); ok && r.toolCallsSpent()+more > total {
		return fmt.Sprintf("The script was stopped: its next %d calls would pass the %d tool calls this run may make.%s", more, total, done)
	}
	return ""
}

// scriptCalls makes the calls a script waits for, numbered from first, and answers which
// of them have no answer kept and how many bytes the kept answers take.
func (r *agentRun) scriptCalls(ctx workflow.Context, parent ToolCall, script string, first int, pending []ScriptCall) ([]ScriptRefusal, int, error) {
	calls := make([]ToolCall, len(pending))
	r.scripted = make(map[string]*scriptedCall, len(pending))
	defer func() { r.scripted = nil }()
	for i, p := range pending {
		calls[i] = ToolCall{ID: fmt.Sprintf("%s.%d", parent.ID, first+i), Name: p.Tool, Arguments: domain.PyDumps(p.Args)}
		r.scripted[calls[i].ID] = &scriptedCall{parent: parent, script: script, n: first + i}
	}
	atOnce := scriptParallelCalls
	if perTurn, ok := intLimit(policyExec(r.cfg.Policy).MaxToolCallsPerTurn); ok && perTurn > 0 {
		atOnce = min(atOnce, perTurn)
	}
	for at := 0; at < len(calls); at += atOnce {
		if err := r.executeRegular(ctx, calls[at:min(at+atOnce, len(calls))]); err != nil {
			return nil, 0, err
		}
	}
	var refused []ScriptRefusal
	answers := 0
	for i, p := range pending {
		s := r.scripted[calls[i].ID]
		answers += s.answer
		if s.refused != "" {
			refused = append(refused, ScriptRefusal{N: first + i, Tool: p.Tool, Error: clipped(s.refused, maxRefusalChars)})
		}
	}
	return refused, answers, nil
}

// recordScriptFailure answers the model with why its script failed, and the log with that it did.
func (r *agentRun) recordScriptFailure(ctx workflow.Context, c ToolCall, args map[string]any, res ToolCallResult) error {
	r.toolMessage(c, "Tool failed: "+res.Error)
	r.emit(ctx, domain.EventToolResult, map[string]any{
		"tool_name": c.Name, "tool_call_id": c.ID, "success": false, "error": scriptFailed, "arguments": args,
		"execution_time": res.Duration.Seconds(), "iteration": r.iteration, "source": res.Source, "cost_metered": true,
	})
	return r.publish(ctx)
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

func clipped(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return string(r[:limit]) + "... [cut]"
	}
	return s
}
