package workflows

import (
	"testing"

	modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
)

// A call on a subscription plan costs no money; the log keeps the plan's quota
// the provider reported instead, so a run's use of the plan can be counted.
func TestTheLogKeepsTheSubscriptionPlansQuota(t *testing.T) {
	minutes := int64(300)
	f := newFakeRun()
	r := text("done")
	r.Quota = &modelsapi.PlanQuota{Limit: "codex", Primary: &modelsapi.QuotaWindow{UsedPercent: 64, WindowMinutes: &minutes}}
	f.llm[parentTask] = turns(r)
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	result(t, env)

	completed := f.eventData(parentTask, domain.EventLLMCompleted)
	if len(completed) == 0 {
		t.Fatal("no llm.call.completed")
	}
	q, _ := completed[0]["plan_quota"].(map[string]any)
	primary, _ := q["primary"].(map[string]any)
	if q["limit"] != "codex" || primary["used_percent"] != float64(64) || primary["window_minutes"] != float64(300) {
		t.Fatalf("plan_quota = %#v", completed[0]["plan_quota"])
	}
}

func TestAPaidCallLogsNoPlanQuota(t *testing.T) {
	f := newFakeRun()
	f.llm[parentTask] = turns(text("done"))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, request(nil))
	result(t, env)

	completed := f.eventData(parentTask, domain.EventLLMCompleted)
	if _, has := completed[0]["plan_quota"]; has {
		t.Fatalf("plan_quota = %#v", completed[0]["plan_quota"])
	}
}
