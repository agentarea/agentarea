package service

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/domain"
)

func monthlyCap(subject, amount string) domain.Rule {
	return domain.Rule{ID: subject, SubjectType: subject, SubjectID: "x", Target: "spend", Effect: "cap", Enabled: true,
		Params: obj("amount_usd", amount, "period", "month")}
}

// A person's cap was merged into the workspace's, and so stopped them at what everyone had spent.
func TestAPersonsMonthlyCapCountsTheirOwnSpend(t *testing.T) {
	layer := func(subject, amount string) domain.Layer {
		doc, err := domain.RulesToDocument([]domain.Rule{monthlyCap(subject, amount)}, slog.Default())
		if err != nil {
			t.Fatal(err)
		}
		return domain.Layer{Scope: subject, Policy: &doc}
	}
	got, err := domain.Resolve([]domain.Layer{layer("workspace", "5000"), layer("user", "1000")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Budget.MonthlySpendCapUSD.String() != "5000" {
		t.Errorf("workspace cap = %s, want its own 5000", got.Budget.MonthlySpendCapUSD)
	}
	if caps := got.Budget.SpendCaps; len(caps) != 1 || !caps[0].OwnUser || caps[0].OwnAgent || caps[0].AmountUSD.String() != "1000" || !caps[0].WholeSpend() {
		t.Fatalf("caps = %+v", caps)
	}
	if _, err := domain.Resolve([]domain.Layer{layer("workspace", "500"), layer("user", "1000")}, nil); !errors.Is(err, api.ErrPolicyRefused) {
		t.Errorf("a person's cap above the workspace's: %v", err)
	}
}
