package service

import (
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

func TestAPersonsCapCountsWhatTheySpentOnModelsAndTools(t *testing.T) {
	budget := &api.BudgetPolicy{SpendCaps: []api.SpendCap{{Amount: money.MustParse("1000"), OwnUser: true}}}
	models := modelCallCaps(budget, modelCall{TaskID: "t1", Model: "m"}, Principal{UserID: "u1", AgentID: "a1"}, "RUB")
	tools := toolSpendCaps(budget, toolCallScope{TaskID: "t1", AgentID: "a1", UserID: "u1"}, "RUB")
	for what, caps := range map[string][]spendCap{"model": models, "tool": tools} {
		if len(caps) != 1 || caps[0].Scope.UserID != "u1" || caps[0].Scope.AgentID != "" || caps[0].PerRun {
			t.Errorf("%s caps = %+v", what, caps)
		}
	}
	if len(models) == 1 && models[0].Label != "person's monthly spend cap" {
		t.Errorf("label = %q", models[0].Label)
	}
	if got := modelCallCaps(budget, modelCall{Model: "m"}, Principal{AgentID: "a1"}, "RUB"); len(got) != 0 {
		t.Errorf("a run with no person fell under one's cap: %+v", got)
	}
}
