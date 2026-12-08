package workflows

import (
	"testing"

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
