package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
)

// SpendCapCode is the code a spend cap refusal carries.
const SpendCapCode = "spend_cap_reached"

func monthStart(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func (s *Service) sum(ctx context.Context, tx db.Session, since time.Time, currency string, scope store.SpendScope) (money.Decimal, error) {
	raw, err := s.store.SumSpendSince(ctx, tx, since, currency, scope)
	if err != nil {
		return money.Decimal{}, err
	}
	return money.Parse(raw)
}

type llmCapReached struct {
	spent, cap money.Decimal
	currency   string
	agent      bool
	person     bool
	whole      bool
}

// monthlyLLMCapReached is the first monthly cap on LLM spend, or on a person's whole spend, this month's lines reached.
func (s *Service) monthlyLLMCapReached(ctx context.Context, tx db.Session, caps []api.SpendCap, p Principal, billing string, now time.Time) (*llmCapReached, error) {
	for _, c := range caps {
		whole := c.OwnUser && c.WholeSpend()
		if !whole && (c.Category != "llm" || c.Period == "run") {
			continue
		}
		if (c.OwnAgent && p.AgentID == "") || (c.OwnUser && p.UserID == "") {
			continue
		}
		currency := c.Currency
		if currency == "" {
			currency = billing
		}
		scope := store.SpendScope{Category: domain.CostModel}
		if whole {
			scope.Category = ""
		}
		if c.OwnAgent {
			scope.AgentID = p.AgentID
		}
		if c.OwnUser {
			scope.UserID = p.UserID
		}
		spent, err := s.sum(ctx, tx, monthStart(now), currency, scope)
		if err != nil {
			return nil, err
		}
		if spent.Cmp(c.Amount) >= 0 {
			return &llmCapReached{spent: spent, cap: c.Amount, currency: currency, agent: c.OwnAgent, person: c.OwnUser, whole: whole}, nil
		}
	}
	return nil, nil
}

func (r *llmCapReached) message() string {
	scope := "Workspace"
	if r.agent {
		scope = "Agent"
	}
	if r.person {
		scope = "Person's"
	}
	kind := "LLM spend"
	if r.whole {
		kind = "spend"
	}
	return fmt.Sprintf("%s monthly %s cap reached (%s %s/%s %s)", scope, kind, r.spent, r.currency, r.cap, r.currency)
}

// SpendCapInput are the caps a run checks: frozen, or the ones set now.
type SpendCapInput struct {
	WorkspaceCap *money.Decimal
	AgentCap     *money.Decimal
	LLMCaps      []api.SpendCap
	CurrentCaps  bool
}

// SpendCapOutput is month-to-date spend against the caps.
type SpendCapOutput struct {
	Exceeded         bool
	MonthToDate      money.Decimal
	Cap              *money.Decimal
	Currency         string
	AgentExceeded    bool
	AgentMonthToDate *money.Decimal
	AgentCap         *money.Decimal
	LLMCapMessage    string
}

// CheckMonthlySpendCap reads month-to-date spend of the workspace and of the agent against their caps.
func (s *Service) CheckMonthlySpendCap(ctx context.Context, p Principal, in SpendCapInput) (SpendCapOutput, error) {
	ws, err := workspace(p)
	if err != nil {
		return SpendCapOutput{}, err
	}
	capWS, capAgent, llm := in.WorkspaceCap, in.AgentCap, in.LLMCaps
	if in.CurrentCaps {
		if s.d.Caps == nil {
			return SpendCapOutput{}, fmt.Errorf("current spend caps were asked for but no caps reader is wired")
		}
		budget, err := s.budget(ctx, p)
		if err != nil {
			return SpendCapOutput{}, err
		}
		capWS, capAgent, llm = nil, nil, nil
		if budget != nil {
			capWS, capAgent = budget.MonthlySpendCap, budget.AgentMonthlySpendCap
			for _, c := range budget.SpendCaps {
				if c.OwnUser && c.WholeSpend() || c.Category == "llm" && c.Period != "run" {
					llm = append(llm, c)
				}
			}
		}
	}
	currency := string(s.d.Pricing.Currency())
	now := s.now()
	out := SpendCapOutput{Cap: capWS, AgentCap: capAgent, Currency: currency}
	err = s.readSession(ctx, ws, func(tx db.Session) error {
		spent, err := s.sum(ctx, tx, monthStart(now), currency, store.SpendScope{})
		if err != nil {
			return err
		}
		out.MonthToDate = spent
		out.Exceeded = capWS != nil && spent.Cmp(*capWS) >= 0
		if capAgent != nil {
			agentSpent, err := s.sum(ctx, tx, monthStart(now), currency, store.SpendScope{AgentID: p.AgentID})
			if err != nil {
				return err
			}
			out.AgentMonthToDate = &agentSpent
			out.AgentExceeded = agentSpent.Cmp(*capAgent) >= 0
		}
		reached, err := s.monthlyLLMCapReached(ctx, tx, llm, p, currency, now)
		if err != nil {
			return err
		}
		if reached != nil {
			out.LLMCapMessage = reached.message()
		}
		return nil
	})
	return out, err
}

// DelegatedSpend is what a delegated agent's task has spent, every line of it.
func (s *Service) DelegatedSpend(ctx context.Context, p Principal, taskID string) (money.Decimal, error) {
	ws, err := workspace(p)
	if err != nil {
		return money.Decimal{}, err
	}
	var spent money.Decimal
	err = s.readSession(ctx, ws, func(tx db.Session) error {
		spent, err = s.sum(ctx, tx, time.Unix(0, 0), string(s.d.Pricing.Currency()), store.SpendScope{TaskID: taskID})
		return err
	})
	return spent, err
}

// modelCall is what of a model call its caps narrow by: the model's name, and
// the agentarea/llm tool that makes it. A Free call spends no money, so no cap refuses it.
type modelCall struct {
	TaskID, Model, Tool string
	Free                bool
}

func modelCallOf(m api.ResolvedModel, taskID, tool string) modelCall {
	return modelCall{TaskID: taskID, Model: m.ModelName, Tool: tool, Free: m.Provider.OnSubscription()}
}

// modelCallCaps are the caps on one model, on an agentarea/llm tool, or on a person's whole spend, a model call falls under.
func modelCallCaps(budget *api.BudgetPolicy, call modelCall, p Principal, billing string) []spendCap {
	if budget == nil {
		return nil
	}
	var caps []spendCap
	for _, c := range budget.SpendCaps {
		var on string
		var scope store.SpendScope
		switch {
		case c.Model != "" && c.Model == call.Model:
			on, scope = "model "+c.Model, store.SpendScope{Model: c.Model}
		case c.Tool != "" && c.ConnectionID == "" && c.Tool == call.Tool:
			on, scope = "tool "+c.Tool, store.SpendScope{Tool: c.Tool, Category: domain.CostModel}
		case c.OwnUser && c.WholeSpend():
		default:
			continue
		}
		perRun := c.Period == "run"
		if (perRun && call.TaskID == "") || (c.OwnAgent && p.AgentID == "") || (c.OwnUser && p.UserID == "") {
			continue
		}
		period := "monthly"
		if perRun {
			period, scope.TaskID = "run", call.TaskID
		}
		if c.OwnAgent {
			period, scope.AgentID = "agent "+period, p.AgentID
		}
		if c.OwnUser {
			period, scope.UserID = "person's "+period, p.UserID
		}
		currency := c.Currency
		if currency == "" {
			currency = billing
		}
		caps = append(caps, spendCap{Label: strings.TrimSuffix(period+" spend cap on "+on, " on "), Amount: c.Amount, Currency: currency, Scope: scope, PerRun: perRun})
	}
	return caps
}

// refuseAtSpendCap raises SpendCapReachedError when a monthly cap a model
// call falls under is reached, with the caps set now (refuse_model_call_at_spend_cap),
// or a cap on its model or agentarea/llm tool, monthly or of the run.
func (s *Service) refuseAtSpendCap(ctx context.Context, p Principal, frozen *api.BudgetPolicy, call modelCall) error {
	if s.d.Caps == nil || call.Free {
		return nil
	}
	live, err := s.budget(ctx, p)
	if err != nil {
		return err
	}
	budget := mergeBudget(live, frozen)
	if budget == nil {
		return nil
	}
	currency := string(s.d.Pricing.Currency())
	scoped := modelCallCaps(budget, call, p, currency)
	if !capsApply(budget, scoped) {
		return nil
	}
	ws, err := scope.NewWorkspace(p.WorkspaceID, "")
	if err != nil {
		return err
	}
	now := s.now()
	return s.readSession(ctx, ws, func(tx db.Session) error {
		if c := budget.MonthlySpendCap; c != nil {
			spent, err := s.sum(ctx, tx, monthStart(now), currency, store.SpendScope{})
			if err != nil {
				return err
			}
			if spent.Cmp(*c) >= 0 {
				return spendCapReached(fmt.Sprintf("Workspace monthly spend cap reached (%s %s/%s %s)", spent, currency, c, currency))
			}
		}
		if c := budget.AgentMonthlySpendCap; c != nil {
			spent, err := s.sum(ctx, tx, monthStart(now), currency, store.SpendScope{AgentID: p.AgentID})
			if err != nil {
				return err
			}
			if spent.Cmp(*c) >= 0 {
				return spendCapReached(fmt.Sprintf("Agent monthly spend cap reached (%s %s/%s %s)", spent, currency, c, currency))
			}
		}
		reached, err := s.monthlyLLMCapReached(ctx, tx, budget.SpendCaps, p, currency, now)
		if err != nil {
			return err
		}
		if reached != nil {
			return spendCapReached(reached.message())
		}
		for _, c := range scoped {
			since := monthStart(now)
			if c.PerRun {
				since = time.Unix(0, 0)
			}
			spent, err := s.sum(ctx, tx, since, c.Currency, c.Scope)
			if err != nil {
				return err
			}
			if spent.Cmp(c.Amount) >= 0 {
				return spendCapReached(fmt.Sprintf("%s reached (%s %s/%s %s)", c.Label, spent, c.Currency, c.Amount, c.Currency))
			}
		}
		return nil
	})
}

// capsApply is whether any cap counts a model call: the monthly ones, an llm cap, or one scoped to it.
func capsApply(budget *api.BudgetPolicy, scoped []spendCap) bool {
	return budget.MonthlySpendCap != nil || budget.AgentMonthlySpendCap != nil || hasLLMCap(budget.SpendCaps) || len(scoped) > 0
}

// refuseUnpricedUnderCap refuses, as billing refuses a platform call on an unpriced model, a call
// with no price to count against a cap that applies to it; with no cap it runs as before.
func (s *Service) refuseUnpricedUnderCap(ctx context.Context, p Principal, frozen *api.BudgetPolicy, call modelCall, model api.ResolvedModel, unpriced bool) error {
	if !unpriced || s.d.Caps == nil || call.Free {
		return nil
	}
	live, err := s.budget(ctx, p)
	if err != nil {
		return err
	}
	budget := mergeBudget(live, frozen)
	if budget == nil || !capsApply(budget, modelCallCaps(budget, call, p, string(s.d.Pricing.Currency()))) {
		return nil
	}
	return s.refuseCall("model_unpriced", fmt.Sprintf("model %s declares no price for this call, so a spend cap that applies to it could not count it", model.ModelID))
}

func hasLLMCap(caps []api.SpendCap) bool {
	for _, c := range caps {
		if c.Category == "llm" && c.Period != "run" {
			return true
		}
	}
	return false
}

// mergeBudget is current_budget: the monthly caps set now, the per-run limits frozen in the run.
func mergeBudget(live, frozen *api.BudgetPolicy) *api.BudgetPolicy {
	if live == nil && frozen == nil {
		return nil
	}
	out := &api.BudgetPolicy{}
	if frozen != nil {
		out.RunBudget, out.ServiceBudget = frozen.RunBudget, frozen.ServiceBudget
		for _, c := range frozen.SpendCaps {
			if c.Period == "run" {
				out.SpendCaps = append(out.SpendCaps, c)
			}
		}
	}
	if live != nil {
		out.MonthlySpendCap, out.AgentMonthlySpendCap = live.MonthlySpendCap, live.AgentMonthlySpendCap
		for _, c := range live.SpendCaps {
			if c.Period != "run" {
				out.SpendCaps = append(out.SpendCaps, c)
			}
		}
	}
	return out
}

func spendCapReached(reason string) error {
	return nonRetryable("SpendCapReachedError", reason, nil, map[string]any{"code": SpendCapCode, "reason": reason})
}
