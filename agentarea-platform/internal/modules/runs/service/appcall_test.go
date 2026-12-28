package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	governanceapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
	modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

type listedModels struct {
	modelsapi.Directory
	names []modelsapi.InstanceName
}

func (l listedModels) InstancesOfKind(context.Context, scope.Workspace, string) ([]modelsapi.InstanceName, error) {
	return l.names, nil
}

type resolvedModels map[string]modelsapi.ResolvedModel

func (r resolvedModels) Model(_ context.Context, _ modelsapi.Principal, id string) (modelsapi.ResolvedModel, error) {
	return r[id], nil
}

type perCallLimit struct {
	governanceapi.RunPolicies
	tokens int64
}

func (l perCallLimit) Resolve(context.Context, governanceapi.RunPrincipal, *governanceapi.Policy) (governanceapi.Policy, error) {
	return governanceapi.Policy{Tokens: &governanceapi.Tokens{MaxTokensPerCall: &l.tokens}}, nil
}

type planGate struct{ action string }

func (g planGate) CheckLLMCall(context.Context, LLMGateCall) (GateResult, error) {
	return GateResult{Action: g.action, InterceptorName: "plan", Reason: "no plan"}, nil
}

func (g planGate) CheckToolCall(context.Context, ToolGateCall) (GateResult, error) {
	return GateResult{Action: g.action, InterceptorName: "plan", Reason: "no plan"}, nil
}

func TestAnAppsModelIsFoundByIDOrNameAndTheFirstAddedWins(t *testing.T) {
	// Newest first, as the directory lists them.
	s := New(Deps{Log: quiet(), Directory: listedModels{names: []modelsapi.InstanceName{
		{ID: "new", Name: "Kimi EU", ModelName: "kimi"}, {ID: "plan", Name: "Codex", ModelName: "gpt", SignedIn: true}, {ID: "old", Name: "Kimi", ModelName: "kimi"},
	}}})
	ws, _ := scope.NewWorkspace("ws", "")
	for ref, want := range map[string]string{"new": "new", "Kimi EU": "new", "kimi": "old", "plan": "", "gpt": "", "nope": ""} {
		got, err := s.AppModel(context.Background(), ws, ref)
		if got.ID != want || (want == "") != errors.Is(err, modelsapi.ErrNotFound) {
			t.Errorf("%s: %+v %v", ref, got, err)
		}
	}
}

func TestAnAppsCallIsHeldChargedCappedAndLedgeredToItsKey(t *testing.T) {
	d := openDB(t)
	p, _ := seed(t, d)
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	price, held, charged := money.MustParse("0.001"), money.MustParse("2"), money.MustParse("0.4")
	bill := &fakeBilling{hold: money.HoldDecision{Allowed: true, HoldID: "h1", Amount: &held, Currency: "EUR"}, quote: &charged}
	models := &fakeModels{reply: modelsapi.Reply{Content: "hey", Usage: modelsapi.Usage{Total: 10}, ProviderCostUSD: money.MustParse("0.3")}}
	s := New(Deps{DB: d, Pricing: eurPricing{}, Billing: bill, Models: models, Log: quiet(), Policies: perCallLimit{tokens: 100},
		Directory: listedModels{names: []modelsapi.InstanceName{{ID: "chat", ModelName: "gpt"}}},
		Resolver:  resolvedModels{"chat": {ModelID: "chat", ModelName: "gpt", ManagedBy: "platform", Prices: modelsapi.ModelPrices{Input: &price, Output: &price}}},
		Caps:      fixedBudget{b: &governanceapi.Budget{}}})
	key := uuid.NewString()
	who := api.ModelCallFor{UserID: p.UserID, APIKeyID: key}
	asked := 5000
	in := AppCall{Model: "chat", Messages: []modelsapi.Message{{Role: "user", Content: "hi"}}, MaxTokens: &asked}

	// A caller that left does not stop the call: what the provider bills is still charged.
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	reply, err := s.CallModel(gone, ws, who, in)
	if err != nil || reply.Content != "hey" || !models.calls[0].Funded || models.calls[0].MaxTokens != 100 {
		t.Fatalf("%+v %v", reply, err)
	}
	lines := `SELECT count(*) FROM cost_entries WHERE task_id IS NULL AND agent_id IS NULL AND created_by = '` + p.UserID + `' AND subject_id = 'chat'
		AND evidence->>'purpose' = 'app' AND evidence->>'api_key_id' = $1 AND evidence->>'hold_id' = 'h1'`
	if n := count(t, d, p, lines+` AND amount = 0.4 AND payer = 'platform'`, key); n != 1 {
		t.Fatalf("%d lines", n)
	}

	// An answer cut off before its usage is no answer: nothing is charged, the hold is let go.
	models.reply = modelsapi.Reply{Content: "he"}
	if _, err := s.CallModel(context.Background(), ws, who, in); !errors.Is(err, ErrNoUsage) || len(bill.voided) != 1 {
		t.Fatalf("a cut answer: %v, voided %v", err, bill.voided)
	}
	if n := count(t, d, p, lines, key); n != 1 {
		t.Fatalf("%d lines after a cut answer", n)
	}
	models.reply = modelsapi.Reply{Content: "hey", Usage: modelsapi.Usage{Total: 10}, ProviderCostUSD: money.MustParse("0.3")}

	// The workspace's rule for each agent is not a cap on a call no agent makes.
	perAgent := money.MustParse("0.1")
	s.d.Caps = fixedBudget{b: &governanceapi.Budget{AgentMonthlySpendCapUSD: &perAgent}}
	if _, err := s.CallModel(context.Background(), ws, who, in); err != nil {
		t.Fatalf("an agent's cap refused an app: %v", err)
	}

	models.err = errors.New("down")
	if _, err := s.CallModel(context.Background(), ws, who, in); err == nil || len(bill.voided) != 2 {
		t.Fatalf("a failed call kept its hold: %v %v", err, bill.voided)
	}

	called := len(models.calls)
	refusedAs := func(typ string) {
		t.Helper()
		_, err := s.CallModel(context.Background(), ws, who, in)
		var app *durable.ApplicationError
		if !errors.As(err, &app) || app.Type != typ || len(models.calls) != called {
			t.Fatalf("want %s, got %v", typ, err)
		}
	}
	s.d.Entitlement = planGate{action: "deny"}
	refusedAs("GovernanceDeniedError")
	s.d.Entitlement = planGate{action: "allow"}
	cap := money.MustParse("0.1")
	s.d.Caps = fixedBudget{b: &governanceapi.Budget{MonthlySpendCapUSD: &cap}}
	refusedAs("SpendCapReachedError")
}

func TestAnAppsHoldCountsItsSchemaAndImagesNotTheirURLs(t *testing.T) {
	one := money.FromInt(1)
	prices := modelsapi.ModelPrices{Input: &one, Output: &one}
	of := func(url string, schema map[string]any) money.Decimal {
		in := AppCall{Messages: []modelsapi.Message{{Role: "user", Parts: []modelsapi.ContentPart{{Type: "image_url", ImageURL: url}}}}, ResponseSchema: schema}
		return *estimateAppCall(in, 10, api.ModelPrices(prices))
	}
	remote, inline := of("https://x.test/a.png", nil), of("data:image/png;base64,"+strings.Repeat("A", 100_000), nil)
	if remote.Cmp(inline) != 0 || remote.Cmp(money.FromInt(imageTokens)) < 0 {
		t.Fatalf("remote %s, inline %s", remote, inline)
	}
	if with := of("https://x.test/a.png", map[string]any{"description": strings.Repeat("a", 400)}); with.Cmp(remote.Add(money.FromInt(90))) < 0 {
		t.Fatalf("the schema is not held: %s", with)
	}
	if estimateAppCall(AppCall{}, 10, api.ModelPrices{}) != nil {
		t.Fatal("an unpriced model has an estimate")
	}
}
