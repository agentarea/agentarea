package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

type toolGate struct {
	planGate
	err   error
	calls []ToolGateCall
}

func (g *toolGate) CheckToolCall(ctx context.Context, c ToolGateCall) (GateResult, error) {
	g.calls = append(g.calls, c)
	if g.err != nil {
		return GateResult{}, g.err
	}
	return g.planGate.CheckToolCall(ctx, c)
}

func TestAClientCallOnTheWorkspacesOwnKeyNeedsItsPlan(t *testing.T) {
	d := openDB(t)
	p, _ := seed(t, d)
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "")
	gate := &toolGate{planGate: planGate{action: "deny"}}
	bill := &fakeBilling{hold: money.HoldDecision{Allowed: true, HoldID: "h1"}}
	s := New(Deps{DB: d, Pricing: eurPricing{}, Log: quiet(), Entitlement: gate, Billing: bill,
		ToolCosts: fixedCosts{cost: &api.ToolCost{Payer: "workspace", Connector: "acme", Declaration: map[string]any{"source": "free"}}}})
	call := api.ClientToolCall{UserID: p.UserID, ClientID: uuid.NewString(), ToolName: "acme__search",
		Binding: api.ToolBinding{Source: "mcp", MCP: &api.MCPBinding{InstanceID: uuid.NewString(), RawName: "search"}}}
	ran := 0
	var audited []string
	hooks := api.ClientCallHooks{
		Audit: func(_ context.Context, refusal string) error { audited = append(audited, refusal); return nil },
		Invoke: func(context.Context) (api.ClientToolAnswer, error) {
			ran++
			return api.ClientToolAnswer{Success: true}, nil
		},
	}
	refusal, err := s.RunClientCall(context.Background(), ws, call, hooks)
	if err != nil || refusal != "no plan" || ran != 0 || len(audited) != 1 || audited[0] != refusal || len(bill.authed) != 0 {
		t.Fatalf("refusal %q %v, ran %d, audited %q, held %v", refusal, err, ran, audited, bill.authed)
	}
	if c := gate.calls[0]; c.WorkspaceID != p.WorkspaceID || c.UserID != p.UserID || c.ToolName != "acme__search" {
		t.Fatalf("the gate saw %+v", c)
	}
	gate.action = "allow"
	if refusal, err := s.RunClientCall(context.Background(), ws, call, hooks); err != nil || refusal != "" || ran != 1 {
		t.Fatalf("with a plan: %q %v, ran %d", refusal, err, ran)
	}
	gate.err = errors.New("the gate broke")
	if _, err := s.RunClientCall(context.Background(), ws, call, hooks); err == nil || ran != 1 {
		t.Fatalf("a broken gate let the call run: %v, ran %d", err, ran)
	}
}
