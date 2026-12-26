package workflows

import (
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
)

func cappedRun() (*fakeRun, AgentRunRequest) {
	f := newFakeRun()
	zero := money.Zero()
	f.monthlySpend = MonthlySpendCapResult{Exceeded: true, MonthToDate: zero, Cap: &zero, Currency: "USD"}
	req := request(nil)
	req.Policy.Budget.MonthlySpendCap = &zero
	return f, req
}

func TestAReachedMonthlyCapStopsARunOnAPaidModel(t *testing.T) {
	f, req := cappedRun()
	f.llm[parentTask] = turns(text("The answer is 42."))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	if f.llmCalls[parentTask] != 0 {
		t.Fatalf("%d model calls past the cap", f.llmCalls[parentTask])
	}
	contains(t, statusesOf(f, parentTask), StatusFailed)
}

func TestAReachedMonthlyCapDoesNotStopARunOnASubscription(t *testing.T) {
	f, req := cappedRun()
	f.cfg.Model.Provider = modelsapi.ProviderProfile{Auth: modelsapi.AuthChatGPT}
	f.llm[parentTask] = turns(text("The answer is 42."))
	env := newEnv(t, f)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	if res := result(t, env); !res.Success {
		t.Fatalf("result = %+v", res)
	}
}

func TestAReachedMonthlyCapDoesNotStopARunOnAClient(t *testing.T) {
	f, req := cappedRun()
	env, runner := runnerEnv(t, f, req)
	env.ExecuteWorkflow(AgentExecutionWorkflow, req)
	if res := result(t, env); !res.Success || len(runner.turns) != 1 {
		t.Fatalf("result = %+v, turns %d", res, len(runner.turns))
	}
}
