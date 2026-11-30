package service

import (
	"context"
	"errors"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	governanceapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
	modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

func TestAFinishedVideoIsChargedFromTheSpecWhenTheProviderReportsNoCost(t *testing.T) {
	perSecond := money.MustParse("0.05")
	reported := money.MustParse("0.7")
	ten := 10
	tests := []struct {
		name     string
		reported *money.Decimal
		prices   modelsapi.ModelPrices
		seconds  *int
		amount   string
		estimate bool
		unknown  bool
	}{
		{name: "reported cost", reported: &reported, prices: modelsapi.ModelPrices{VideoSecond: &perSecond}, seconds: &ten, amount: "0.7"},
		{name: "estimate from spec", prices: modelsapi.ModelPrices{VideoSecond: &perSecond}, seconds: &ten, amount: "0.5", estimate: true, unknown: true},
		{name: "no duration stays unknown", prices: modelsapi.ModelPrices{VideoSecond: &perSecond}, amount: "0", estimate: true, unknown: true},
		{name: "no price stays unknown", seconds: &ten, amount: "0", estimate: true, unknown: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := New(Deps{Pricing: eurPricing{}, Log: quiet()})
			c, err := mediaTools{s: s}.charge(context.Background(), funding{modelID: "v", modelName: "video"}, tc.reported, videoEstimate(tc.prices, tc.seconds))
			if err != nil {
				t.Fatal(err)
			}
			if c.Amount.Cmp(money.MustParse(tc.amount)) != 0 || c.Estimate != tc.estimate || c.CostUnknown != tc.unknown {
				t.Fatalf("line = %s estimate %v unknown %v", c.Amount, c.Estimate, c.CostUnknown)
			}
		})
	}
}

func TestAnUnpricedModelIsRefusedOnlyWhereASpendCapApplies(t *testing.T) {
	cap := money.MustParse("10")
	run, tool := "run", "agentarea/media"
	tests := []struct {
		name     string
		budget   *governanceapi.Budget
		frozen   *api.BudgetPolicy
		unpriced bool
		refused  bool
	}{
		{name: "unpriced with a monthly cap", budget: &governanceapi.Budget{MonthlySpendCapUSD: &cap}, unpriced: true, refused: true},
		{name: "unpriced with an agent cap", budget: &governanceapi.Budget{AgentMonthlySpendCapUSD: &cap}, unpriced: true, refused: true},
		{name: "unpriced with a per-run cap on its tool", budget: &governanceapi.Budget{}, frozen: &api.BudgetPolicy{SpendCaps: []api.SpendCap{{Amount: cap, Tool: tool, Period: run}}}, unpriced: true, refused: true},
		{name: "unpriced without a cap", budget: &governanceapi.Budget{}, unpriced: true},
		{name: "priced with a cap", budget: &governanceapi.Budget{MonthlySpendCapUSD: &cap}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := New(Deps{Pricing: eurPricing{}, Log: quiet(), Caps: fixedBudget{b: tc.budget}})
			err := s.refuseUnpricedUnderCap(context.Background(), testPrincipal(), tc.frozen, modelCall{TaskID: "t", Model: "m", Tool: tool}, modelsapi.ResolvedModel{ModelID: "m"}, tc.unpriced)
			if !tc.refused {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var app *durable.ApplicationError
			if !errors.As(err, &app) || app.Type != "GovernanceDeniedError" {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestASpendCapCountsAnEstimatedVideoLine(t *testing.T) {
	d := openDB(t)
	p, _ := seed(t, d)
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	perSecond := money.MustParse("0.5")
	seconds := 10
	cap := money.MustParse("1")
	s := New(Deps{DB: d, Pricing: usdPricing{}, Log: quiet(), Caps: fixedBudget{b: &governanceapi.Budget{MonthlySpendCapUSD: &cap}}})
	if err := s.refuseAtSpendCap(context.Background(), p, nil, modelCall{Model: "video"}); err != nil {
		t.Fatalf("before the video: %v", err)
	}
	c, err := mediaTools{s: s}.charge(context.Background(), funding{modelID: "v", modelName: "video"}, nil, videoEstimate(modelsapi.ModelPrices{VideoSecond: &perSecond}, &seconds))
	if err != nil {
		t.Fatal(err)
	}
	who := api.ModelCallFor{UserID: p.UserID, AgentID: p.AgentID, Purpose: "test"}
	if err := s.recordOneShot(context.Background(), ws, who, modelsapi.ResolvedModel{ModelName: "video"}, c, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.refuseAtSpendCap(context.Background(), p, nil, modelCall{Model: "video"}); err == nil {
		t.Fatal("the cap did not count the estimated video line")
	}
}

func TestADecisionOnAnUnpricedModelIsNotRefusedUnderACap(t *testing.T) {
	d := openDB(t)
	p, _ := seed(t, d)
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	cap := money.MustParse("500")
	s := New(Deps{DB: d, Pricing: usdPricing{}, Log: quiet(), Caps: fixedBudget{b: &governanceapi.Budget{MonthlySpendCapUSD: &cap}},
		Describer: describedModels{"decision": {ModelID: "decision", ModelName: "s1", DisplayName: modelsapi.KindDecision}},
		Decider:   fakeDecider{reply: modelsapi.DecisionReply{Answers: map[string]map[string]any{"q": {"type": "choice", "choice": "true"}}}}})
	who := api.ModelCallFor{UserID: p.UserID, AgentID: p.AgentID, Purpose: "trigger_condition"}
	if _, err := s.Decide(context.Background(), ws, who, api.DecideOnce{ModelID: "decision", State: map[string]any{}, Questions: map[string]any{"q": map[string]any{}}}); err != nil {
		t.Fatalf("decide: %v", err)
	}
}

type usdPricing struct{}

func (usdPricing) Currency() money.Currency { return "USD" }
