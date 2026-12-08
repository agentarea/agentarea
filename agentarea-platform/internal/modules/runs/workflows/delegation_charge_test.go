package workflows

import (
	"testing"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

func continuedHelper(f *fakeRun) {
	f.cfg.Tools = append(f.cfg.Tools, api.ToolDefinition{Name: "delegate_to_helper", Parameters: map[string]any{"type": "object"}})
	f.cfg.Delegates = map[string]api.Delegate{"delegate_to_helper": {AgentID: "agent-2", AgentName: "helper"}}
	f.resume = &RunResume{Snapshot: ResumeSnapshot{NextSeq: 4, CurrentIteration: 1}, TotalCost: money.MustParse("0.5")}
	f.llm[parentTask] = turns(
		calls(ToolCall{ID: "d1", Name: "delegate_to_helper", Arguments: `{"message": "again", "task_id": "` + childTask + `"}`}),
		calls(complete("d2", "done")),
	)
}

// A parent that ran its delegation before subtasks reported their assignment's cost keeps
// charging what it charged then, so its replay does not diverge.
func TestAParentOnTheOlderVersionChargesTheSubtasksTotal(t *testing.T) {
	f := newFakeRun()
	continuedHelper(f)
	f.llm[childTask] = turns(calls(complete("c1", "one")))
	env := newEnv(t, f)
	env.OnGetVersion(versionDelegateChargesAssignment, workflow.DefaultVersion, 1).Return(workflow.DefaultVersion)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	// two parent model calls and the subtask's running total 0.5 + 0.01
	if res := result(t, env); !res.Success || res.TotalCost.String() != "0.53" {
		t.Fatalf("result = %+v", res)
	}
}

// A continued subtask on a runner charges its parent what the ledger says it spent on this
// assignment: its spend after the run less its spend before.
func TestAContinuedRunnerSubtaskChargesItsParentOnlyThisAssignment(t *testing.T) {
	f := newFakeRun()
	f.client = "client-1"
	continuedHelper(f)
	f.spends = []string{"0.5", "0.53"}
	runner := &fakeRunner{reply: func(int) (RunnerTurnResult, error) {
		return RunnerTurnResult{Status: "completed", Response: "Done again."}, nil
	}}
	env := newEnv(t, f)
	env.RegisterActivityWithOptions(runner.run, activity.RegisterOptions{Name: api.ActivityRunRunnerTurn})
	env.RegisterActivityWithOptions(runner.deliver, activity.RegisterOptions{Name: api.ActivityDeliverToRunner})
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if res := result(t, env); !res.Success || res.TotalCost.String() != "0.05" {
		t.Fatalf("result = %+v (the run's own 0.02 and the 0.03 its runner child spent on this assignment)", res)
	}
}

// A continued subtask that fails charges its parent this assignment's spend, not its total.
func TestAFailedContinuedSubtaskChargesItsParentOnlyThisAssignment(t *testing.T) {
	f := newFakeRun()
	continuedHelper(f)
	f.spends = []string{"0.5", "0.53"}
	f.llm[childTask] = func(LLMCallRequest, int32) (LLMCallResult, error) {
		return LLMCallResult{}, temporal.NewNonRetryableApplicationError("413 request too large", "BadRequest", nil)
	}
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))

	if res := result(t, env); !res.Success || res.TotalCost.String() != "0.05" {
		t.Fatalf("result = %+v", res)
	}
}
