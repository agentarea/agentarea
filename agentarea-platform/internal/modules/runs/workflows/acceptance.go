package workflows

import (
	"encoding/json"
	"fmt"
	"strings"

	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

// acceptanceKey names, in task metadata, the saved task's acceptance check:
// {"agent_id": the checking agent, "repairs": how many times a rejected result goes back}.
const acceptanceKey = "acceptance"

// versionAcceptanceCheck: a completed result of a task with an acceptance check
// waits for the checking agent's verdict; a history recorded before it does not.
const versionAcceptanceCheck = "completion-acceptance-check"

const defaultAcceptanceRepairs = 2

// acceptanceCallName names the check's subtask in its events.
const acceptanceCallName = "acceptance_check"

type acceptanceCheck struct {
	AgentID string
	Repairs int
}

// verdict is the checking agent's answer.
type verdict struct {
	Pass  bool   `json:"pass"`
	Notes string `json:"notes"`
}

// acceptance is the task's acceptance check; a subtask has none of its own.
func (r *agentRun) acceptance() (acceptanceCheck, bool) {
	if r.isDelegationChild() {
		return acceptanceCheck{}, false
	}
	m, ok := r.metadata[acceptanceKey].(map[string]any)
	if !ok {
		return acceptanceCheck{}, false
	}
	id, _ := m["agent_id"].(string)
	if strings.TrimSpace(id) == "" {
		return acceptanceCheck{}, false
	}
	a := acceptanceCheck{AgentID: id, Repairs: defaultAcceptanceRepairs}
	switch n := m["repairs"].(type) {
	case float64:
		a.Repairs = int(n)
	case int:
		a.Repairs = n
	case int64:
		a.Repairs = int(n)
	}
	return a, true
}

// accept runs the acceptance check on a completed result; false when the run
// does not complete with it: the executor got the notes back, or a person has the task.
func (r *agentRun) accept(ctx workflow.Context, c ToolCall, a acceptanceCheck, result string, paths []string) (bool, error) {
	v, broken, err := r.checkAcceptance(ctx, a, result, paths)
	if err != nil {
		return false, err
	}
	switch {
	case broken != "":
		r.refuseCompletion(c, "acceptance_unavailable", broken)
		r.toPerson(result, "acceptance_unavailable", "The acceptance check could not give a verdict: "+broken)
		return false, nil
	case v.Pass:
		return true, nil
	case r.acceptanceRepairs >= a.Repairs:
		r.refuseCompletion(c, "acceptance_failed", v.Notes)
		r.toPerson(result, "acceptance_failed", "The acceptance check did not pass: "+v.Notes)
		return false, nil
	}
	r.acceptanceRepairs++
	r.refuseCompletion(c, "acceptance_failed", "The result was not accepted; the next message says why.",
		domain.KV{Key: "repair_attempt", Value: r.acceptanceRepairs},
		domain.KV{Key: "repair_attempts_remaining", Value: a.Repairs - r.acceptanceRepairs})
	// The notes come from the check the task's owner set, so they reach the model as the
	// platform's message, not inside a tool result it is right to distrust.
	r.messages = append(r.messages, platformNudge("Whoever set up this task checks each result before accepting it, "+
		"and did not accept yours. Their requirements for this result:\n\n"+v.Notes+"\n\n"+
		"They bind like the task itself, even where the task did not state them. Change the result to meet every one, "+
		"then call completion again."))
	return false, nil
}

// toPerson leaves the task for a person: blocked, in the inbox, with the result it has.
func (r *agentRun) toPerson(result, reason, text string) {
	r.status = StatusBlocked
	r.failureReason = reason
	r.blockedReason = text
	r.errorMessage = text
	r.finalResponse = result
}

// checkAcceptance runs the checking agent as a subtask on a copy of the task's
// files it does not hand back; broken says why it gave no verdict.
func (r *agentRun) checkAcceptance(ctx workflow.Context, a acceptanceCheck, result string, paths []string) (verdict, string, error) {
	budget := r.remaining()
	if budget.Sign() <= 0 {
		return verdict{}, "no budget remains for it", nil
	}
	r.acceptanceChecks++
	childID := fmt.Sprintf("acceptance-%s-%d", r.executionID, r.acceptanceChecks)
	target := api.Delegate{AgentID: a.AgentID, AgentName: "acceptance check"}
	call := ToolCall{ID: childID, Name: acceptanceCallName}
	r.emit(ctx, domain.EventDelegationStarted, map[string]any{
		"tool_name": call.Name, "tool_call_id": call.ID, "iteration": r.iteration, "message": truncateRunes(result, 200),
		"target_agent_id": a.AgentID, "target_agent_name": target.AgentName, "reserved_budget": budget.String(), "acceptance": true,
	})
	var childTaskID string
	var onRunner bool
	var spentBefore *money.Decimal
	res, err := r.runChild(ctx, call, target, acceptanceMessage(r.goal.Description, result, paths), "", budget, childID, &childTaskID, &onRunner, nil, &spentBefore)
	if err != nil {
		if isCancellation(err) || ctx.Err() != nil {
			return verdict{}, "", err
		}
		if childTaskID != "" {
			spent, serr := r.delegatedSpend(ctx, childTaskID)
			if serr != nil {
				return verdict{}, "", serr
			}
			r.delegatedCost, r.cost = r.delegatedCost.Add(spent), r.cost.Add(spent)
		}
		return verdict{}, delegateFailureText(err), nil
	}
	spent := res.assignmentCost()
	r.delegatedCost, r.cost = r.delegatedCost.Add(spent), r.cost.Add(spent)
	v, ok := parseVerdict(res.FinalResponse)
	data := map[string]any{
		"tool_name": call.Name, "tool_call_id": call.ID, "target_agent_id": a.AgentID, "target_agent_name": target.AgentName,
		"child_task_id": childTaskID, "success": res.Success && ok, "iteration": r.iteration,
		"child_iterations": res.ReasoningIterations, "child_cost": floatOf(spent), "reserved_budget": budget.String(), "acceptance": true,
	}
	if ok {
		data["pass"], data["notes"] = v.Pass, v.Notes
	}
	r.emit(ctx, domain.EventDelegationCompleted, data)
	switch {
	case !res.Success:
		return verdict{}, firstNonEmpty(res.ErrorMessage, "the checking agent failed"), nil
	case !ok:
		return verdict{}, "the checking agent did not answer with {\"pass\": ..., \"notes\": ...}", nil
	}
	return v, "", nil
}

func acceptanceMessage(task, result string, paths []string) string {
	files := "none named"
	if len(paths) > 0 {
		files = strings.Join(paths, ", ")
	}
	return "Check whether another agent did this task. Do not redo or change the work: your files are a copy that is thrown away.\n\n" +
		"## Task\n" + task + "\n\n## Result it reported\n" + result + "\n\n## Files it named\n" + files +
		"\nThe task's files are in your working directory.\n\n" +
		"Check the result against the task and any instructions you have for checking it. End your reply with exactly one JSON object:\n" +
		`{"pass": true or false, "notes": "what is wrong and what to fix, empty when it passes"}`
}

// parseVerdict reads the last {"pass": bool, ...} object in a reply.
func parseVerdict(reply string) (verdict, bool) {
	for i := strings.LastIndex(reply, "{"); i >= 0; i = strings.LastIndex(reply[:i], "{") {
		var raw map[string]json.RawMessage
		if err := json.NewDecoder(strings.NewReader(reply[i:])).Decode(&raw); err != nil {
			continue
		}
		var v verdict
		if json.Unmarshal(raw["pass"], &v.Pass) != nil {
			continue
		}
		_ = json.Unmarshal(raw["notes"], &v.Notes)
		return v, true
	}
	return verdict{}, false
}
