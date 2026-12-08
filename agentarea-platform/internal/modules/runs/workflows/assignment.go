package workflows

import (
	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
)

// versionAssignmentLimits makes the run's limits count from the start of its assignment.
const versionAssignmentLimits = "limits-count-per-assignment"

// Assignment is the run's counters as they stood when it took the message it now works on:
// a person's follow-up, a delegating agent's next message to its subtask, or a retry. The
// turn, tool-call, token and budget limits count from it; the totals stay the task's, and so
// does a policy's LLM spend cap for the run, a governance control over the whole task.
type Assignment struct {
	Iteration int           `json:"iteration"`
	ToolCalls int           `json:"tool_calls"`
	Tokens    int64         `json:"tokens"`
	Cost      money.Decimal `json:"cost"`
}

// startAssignment begins a new assignment at the run's current counters.
func (r *agentRun) startAssignment(ctx workflow.Context) {
	if workflow.GetVersion(ctx, versionAssignmentLimits, workflow.DefaultVersion, 1) == workflow.DefaultVersion {
		return
	}
	r.assignment = Assignment{Iteration: r.iteration, ToolCalls: r.toolCallsUsed, Tokens: r.tokensUsed, Cost: r.cost}
	r.budgetWarningSent = false
	r.loop = Loop{}
}

func (r *agentRun) turnsUsed() int      { return r.iteration - r.assignment.Iteration }
func (r *agentRun) toolCallsSpent() int { return r.toolCallsUsed - r.assignment.ToolCalls }
func (r *agentRun) tokensSpent() int64  { return r.tokensUsed - r.assignment.Tokens }

// spent is what the current assignment cost, its subtasks included.
func (r *agentRun) spent() money.Decimal { return maxDec(r.cost.Sub(r.assignment.Cost), money.Zero()) }

// assignmentCost is what a subtask's run charges the agent that delegated to it: what its
// assignment cost, or, from a run that did not say, its total.
func (res AgentRunResult) assignmentCost() money.Decimal {
	if res.AssignmentCost != nil {
		return *res.AssignmentCost
	}
	return res.TotalCost
}
