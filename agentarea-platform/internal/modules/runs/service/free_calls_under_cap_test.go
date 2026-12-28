package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	governanceapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
	modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

var signedIn = modelsapi.ProviderProfile{Auth: modelsapi.AuthChatGPT}

func zeroCap() *governanceapi.Budget {
	zero := money.Zero()
	return &governanceapi.Budget{MonthlySpendCapUSD: &zero}
}

func TestAReachedCapRefusesPaidModelCallsOnly(t *testing.T) {
	d := openDB(t)
	p, _ := seed(t, d)
	s := New(Deps{DB: d, Pricing: eurPricing{}, Log: quiet(), Caps: fixedBudget{b: zeroCap()}})
	if err := s.refuseAtSpendCap(context.Background(), p, nil, modelCallOf(modelsapi.ResolvedModel{ModelName: "m"}, "", "")); err == nil {
		t.Error("a paid model was called past the cap")
	}
	if err := s.refuseAtSpendCap(context.Background(), p, nil, modelCallOf(modelsapi.ResolvedModel{ModelName: "m", Provider: signedIn}, "", "")); err != nil {
		t.Errorf("a call on a subscription was refused: %v", err)
	}
}

func TestAReachedCapRefusesToolCallsWithAKnownCost(t *testing.T) {
	d := openDB(t)
	p, _ := seed(t, d)
	declared := func(c map[string]any) *api.ToolCost {
		return &api.ToolCost{Payer: "workspace", Connector: "acme", Declaration: c}
	}
	mcp := api.ToolBinding{Source: "mcp", MCP: &api.MCPBinding{InstanceID: uuid.NewString(), RawName: "search"}}
	for name, c := range map[string]struct {
		binding api.ToolBinding
		cost    *api.ToolCost
		refused string
		pays    bool
	}{
		"a tool of the platform":     {pays: true, binding: api.ToolBinding{Source: "code", Code: &api.CodeBinding{Namespace: "agentarea/messages", Method: "send_message"}}},
		"a connection declared free": {binding: mcp, cost: declared(map[string]any{"source": "free"})},
		"a priced connection": {binding: mcp, cost: declared(map[string]any{"source": "rate", "rate": map[string]any{"amount": "0.3", "currency": "EUR"}}),
			refused: "workspace monthly spend cap of 0 EUR reached"},
		"a connection on the workspace's key with no declared cost": {binding: mcp, cost: declared(map[string]any{"source": "unknown"})},
		"a connection that declares nothing":                        {binding: mcp},
		"a connection whose cost is read later": {binding: mcp, cost: declared(map[string]any{"source": "reported",
			"reported": map[string]any{"path": "$.cost", "currency": "EUR"}}), refused: "workspace monthly spend cap of 0 EUR reached"},
		"a platform tool that calls a model": {binding: api.ToolBinding{Source: "code", Code: &api.CodeBinding{Namespace: mediaToolset, Method: "generate_image"}},
			refused: "workspace monthly spend cap of 0 EUR reached"},
		"a remote agent": {binding: api.ToolBinding{Source: "remote_agent"}, refused: "workspace monthly spend cap of 0 EUR reached"},
	} {
		t.Run(name, func(t *testing.T) {
			tool := &payingTool{}
			s := New(Deps{DB: d, Pricing: eurPricing{}, Log: quiet(), Caps: fixedBudget{b: zeroCap()}, ToolCosts: fixedCosts{cost: c.cost},
				Tools: map[string]ToolCaller{"mcp": tool, "code": tool, "remote_agent": tool}})
			res, err := s.ExecuteTool(context.Background(), p, ToolCall{WorkflowID: "wf", RunID: "r", ActivityID: name, ToolCallID: "c1", ToolName: "search", Binding: c.binding})
			if err != nil {
				t.Fatal(err)
			}
			if c.refused == "" {
				if !res.Out.Success || len(tool.refs) != 1 {
					t.Fatalf("refused: %+v", res.Out)
				}
				if !c.pays && tool.refs[0] != "" {
					t.Fatal("past the cap the call may still pay from the agent's wallet")
				}
				return
			}
			if len(tool.refs) != 0 || !strings.Contains(res.Out.Error, c.refused) {
				t.Fatalf("ran %d, error %q", len(tool.refs), res.Out.Error)
			}
		})
	}
}

// payingTool records the call ref of each call: with one, a 402 is paid from the agent's wallet.
type payingTool struct{ refs []string }

func (c *payingTool) Call(_ context.Context, in ToolInvocation) (ToolOutput, error) {
	c.refs = append(c.refs, in.CallRef)
	return ToolOutput{Success: true, Result: "ok"}, nil
}

type cappedPolicies struct{ taskPolicies }

func (f *cappedPolicies) Task(ctx context.Context, p governanceapi.RunPrincipal, req governanceapi.TaskRequest) (governanceapi.Policy, governanceapi.Snapshot, error) {
	out, snap, err := f.taskPolicies.Task(ctx, p, req)
	out.Budget = zeroCap()
	return out, snap, err
}

func TestAReachedCapAdmitsTasksThatRunOnASubscription(t *testing.T) {
	const paid, plan = "paid", "plan"
	for name, c := range map[string]struct {
		def      agentsapi.Definition
		override string
		refused  bool
	}{
		"a paid model":                       {def: agentsapi.Definition{ModelID: paid}, refused: true},
		"a subscription":                     {def: agentsapi.Definition{ModelID: plan}},
		"a harness client":                   {def: agentsapi.Definition{ClientID: "client-1"}},
		"a paid model chosen for the task":   {def: agentsapi.Definition{ModelID: plan}, override: paid, refused: true},
		"a subscription chosen for the task": {def: agentsapi.Definition{ModelID: paid}, override: plan},
	} {
		t.Run(name, func(t *testing.T) {
			s, p, _, _, _, ctx := createSurface(t)
			c.def.ID, c.def.Name = p.AgentID, "Bot"
			s.d.Policies = &cappedPolicies{}
			s.d.Definitions = fakeDefinitions{p.AgentID: c.def}
			s.d.Models = resolvedModels{paid: {ModelID: paid}, plan: {ModelID: plan, Provider: signedIn}}
			req := CreateRequest{AgentID: p.AgentID, Description: "go", Parameters: map[string]any{}}
			if c.override != "" {
				req.Parameters[api.ParamModelOverride] = c.override
			}
			_, err := s.Create(ctx, req)
			var r *Refusal
			switch {
			case c.refused && (!errors.As(err, &r) || r.Status != http.StatusPaymentRequired):
				t.Fatalf("admitted past the cap: %v", err)
			case !c.refused && err != nil:
				t.Fatalf("refused: %v", err)
			}
		})
	}
}
