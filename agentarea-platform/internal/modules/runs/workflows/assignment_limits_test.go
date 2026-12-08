package workflows

import (
	"testing"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

func search(id string) ToolCall {
	return ToolCall{ID: id, Name: "search", Arguments: `{"q": "` + id + `"}`}
}

// A subtask continued after earlier assignments used most of its turns gets the whole cap for the new one.
func TestAContinuedSubtaskGetsTheFullTurnCapForItsNewAssignment(t *testing.T) {
	f := newFakeRun()
	f.cfg.Tools = append(f.cfg.Tools, api.ToolDefinition{Name: "delegate_to_helper", Parameters: map[string]any{"type": "object"}})
	f.cfg.Delegates = map[string]api.Delegate{"delegate_to_helper": {AgentID: "agent-2", AgentName: "helper"}}
	f.resume = &RunResume{Snapshot: ResumeSnapshot{NextSeq: 40, CurrentIteration: 5, ToolCallsUsed: 18, TokensUsed: 900_000},
		TotalCost: money.MustParse("9.5"), LLMCost: money.MustParse("9.5")}
	f.llm[parentTask] = turns(
		calls(ToolCall{ID: "d1", Name: "delegate_to_helper", Arguments: `{"message": "спецификация", "task_id": "` + childTask + `"}`}),
		calls(complete("d2", "done")),
	)
	f.llm[childTask] = turns(calls(search("s1")), calls(search("s2")), calls(search("s3")), calls(complete("s4", "спецификация готова")))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if res := result(t, env); !res.Success {
		t.Fatalf("result = %+v", res)
	}
	if st := f.lastStatus(childTask); st.Status != "completed" || st.Response != "спецификация готова" {
		t.Fatalf("the continued subtask did not finish its assignment: %+v, child events %v", st, f.events(childTask))
	}
}

// A follow-up message starts a new assignment with the whole turn cap, however many turns the earlier ones took.
func TestAFollowUpGetsTheFullTurnCap(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(
		calls(search("a1")), calls(search("a2")), calls(complete("a3", "first answer")),
		calls(search("b1")), calls(search("b2")), calls(complete("b3", "second answer")),
	)
	env := newEnv(t, f)
	req := sessionRequest()
	req.Policy.Execution.MaxModelTurns = intp(3)
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(api.SignalWorkflowCommand, api.WorkflowCommandSignal{Command: api.CommandQueueMessage, Payload: map[string]any{"message": "and now the second"}})
	}, 10*time.Minute)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if res := result(t, env); !res.Success || res.FinalResponse != "second answer" || res.ReasoningIterations != 6 {
		t.Fatalf("result = %+v, events %v", res, f.events(parentTask))
	}
}

// Continuing one subtask twice charges the parent what each assignment spent, not the subtask's running total.
func TestAContinuedSubtaskChargesItsParentOnlyThisAssignment(t *testing.T) {
	f := newFakeRun()
	f.cfg.Tools = append(f.cfg.Tools, api.ToolDefinition{Name: "delegate_to_helper", Parameters: map[string]any{"type": "object"}})
	f.cfg.Delegates = map[string]api.Delegate{"delegate_to_helper": {AgentID: "agent-2", AgentName: "helper"}}
	f.resume = &RunResume{Snapshot: ResumeSnapshot{NextSeq: 4, CurrentIteration: 1}, TotalCost: money.MustParse("0.5"), LLMCost: money.MustParse("0.5")}
	f.llm[parentTask] = turns(
		calls(ToolCall{ID: "d1", Name: "delegate_to_helper", Arguments: `{"message": "first", "task_id": "` + childTask + `"}`}),
		calls(ToolCall{ID: "d2", Name: "delegate_to_helper", Arguments: `{"message": "second", "task_id": "` + childTask + `"}`}),
		calls(complete("d3", "done")),
	)
	f.llm[childTask] = turns(calls(complete("c1", "one")), calls(complete("c2", "two")))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	res := result(t, env)
	// three parent model calls and one per assignment, 0.01 each
	if !res.Success || res.TotalCost.String() != "0.05" {
		t.Fatalf("result = %+v", res)
	}
}

// A policy's LLM spend cap for a run is a governance control over the whole task: a
// follow-up does not get a fresh one.
func TestTheLLMRunCapCountsTheWholeTask(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(
		calls(search("a1")), calls(search("a2")), calls(complete("a3", "first answer")),
		calls(search("b1")), calls(search("b2")), calls(complete("b3", "second answer")),
	)
	env := newEnv(t, f)
	req := sessionRequest()
	req.Policy.Execution.MaxModelTurns = intp(20)
	req.Policy.Budget.SpendCaps = []api.SpendCap{{Amount: money.MustParse("0.045"), Category: "llm", Period: "run"}}
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(api.SignalWorkflowCommand, api.WorkflowCommandSignal{Command: api.CommandQueueMessage, Payload: map[string]any{"message": "and now the second"}})
	}, 10*time.Minute)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)

	if res := result(t, env); res.Success || res.FailureReason != ReasonLLMRunCap {
		t.Fatalf("result = %+v", res)
	}
}

// Lowering the run budget is checked against what the current assignment spent, the
// figure the budget now limits, not against the task's total.
func TestLoweringTheBudgetComparesWithTheAssignmentsSpend(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(
		calls(search("a1")), calls(search("a2")), calls(complete("a3", "first answer")),
		calls(complete("b1", "second answer")),
	)
	env := newEnv(t, f)
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(api.SignalWorkflowCommand, api.WorkflowCommandSignal{Command: api.CommandQueueMessage, Payload: map[string]any{"message": "and now the second"}})
	}, 10*time.Minute)
	env.RegisterDelayedCallback(func() {
		env.SignalWorkflow(api.SignalWorkflowCommand, api.WorkflowCommandSignal{Command: api.CommandUpdateBudget, Payload: map[string]any{"budget_usd": "0.025"}})
	}, 20*time.Minute)
	env.ExecuteWorkflow(AgentExecutionWorkflow, sessionRequest())

	result(t, env)
	if rejected := f.eventData(parentTask, "command.rejected"); len(rejected) != 0 {
		t.Fatalf("the lower budget was refused: %+v", rejected)
	}
	if updated := f.eventData(parentTask, "budget.updated"); len(updated) != 1 || updated[0]["new_limit"] != "0.025" {
		t.Fatalf("budget.updated = %+v", updated)
	}
}
