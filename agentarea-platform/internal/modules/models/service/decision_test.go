package service

import (
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
)

func TestADecisionAnswersEveryQuestionAndItsCostFollowsTheReportOrTheSpec(t *testing.T) {
	questions := map[string]any{"met": map[string]any{"type": "choice", "instructions": "x", "criteria": map[string]any{"true": "y"}}}
	if err := validateQuestions(questions); err != nil {
		t.Fatal(err)
	}
	if err := validateQuestions(map[string]any{"s": map[string]any{"type": "score", "instructions": "x"}}); err == nil ||
		err.Error() != "score question 's' needs a non-empty criteria list" {
		t.Fatalf("score without criteria = %v", err)
	}
	reported, err := decisionReply(api.ResolvedModel{}, questions, []byte(`{"answers": {"met": {"type": "choice", "choice": "true"}}, "usage": {"input_tokens": 10, "output_tokens": 2, "cost": 0.05}}`))
	if err != nil || reported.Answers["met"]["choice"] != "true" || !reported.CostUSD.Equal(money.MustParse("0.05")) {
		t.Fatalf("reported %+v %v", reported, err)
	}
	price := money.MustParse("0.01")
	priced, err := decisionReply(api.ResolvedModel{Prices: api.ModelPrices{Input: &price, Output: &price}}, questions,
		[]byte(`{"answers": {"met": {"type": "choice", "choice": "false"}}, "usage": {"input_tokens": 10, "output_tokens": 2}}`))
	if err != nil || !priced.CostUSD.Equal(money.MustParse("0.12")) {
		t.Fatalf("priced %+v %v", priced, err)
	}
	unknown, err := decisionReply(api.ResolvedModel{}, questions, []byte(`{"answers": {"met": {"type": "choice", "choice": "false"}}, "usage": {"input_tokens": 1, "output_tokens": 1}}`))
	if err != nil || unknown.CostUSD != nil {
		t.Fatalf("unknown %+v %v", unknown, err)
	}
	if _, err := decisionReply(api.ResolvedModel{}, questions, []byte(`{"answers": {"met": {"type": "score", "score": 1}}, "usage": {"input_tokens": 1, "output_tokens": 1}}`)); err == nil ||
		err.Error() != "decision returned no choice answer for question 'met'" {
		t.Fatalf("wrong answer type = %v", err)
	}
}

func TestAByokDecisionCostsWhatTheUpstreamProviderChargedElseTheSpec(t *testing.T) {
	questions := map[string]any{"met": map[string]any{"type": "choice", "instructions": "x", "criteria": map[string]any{"true": "y"}}}
	price := money.MustParse("0.01")
	model := api.ResolvedModel{Prices: api.ModelPrices{Input: &price, Output: &price}}
	upstream, err := decisionReply(model, questions, []byte(`{"answers": {"met": {"type": "choice", "choice": "true"}}, "usage": {"input_tokens": 10, "output_tokens": 2, "cost": 0, "is_byok": true, "cost_details": {"upstream_inference_input_cost": 0.03, "upstream_inference_output_cost": 0.02}}}`))
	if err != nil || upstream.CostUSD == nil || !upstream.CostUSD.Equal(money.MustParse("0.05")) {
		t.Fatalf("upstream %+v %v", upstream, err)
	}
	priced, err := decisionReply(model, questions, []byte(`{"answers": {"met": {"type": "choice", "choice": "true"}}, "usage": {"input_tokens": 10, "output_tokens": 2, "cost": 0, "is_byok": true}}`))
	if err != nil || priced.CostUSD == nil || !priced.CostUSD.Equal(money.MustParse("0.12")) {
		t.Fatalf("priced %+v %v", priced, err)
	}
}

func TestANoulQuestionIsAskedWithoutCriteriaAndAnsweredByAProbability(t *testing.T) {
	questions := map[string]any{"viral": map[string]any{"type": "noul", "instructions": "Will this post spread?"}}
	if err := validateQuestions(questions); err != nil {
		t.Fatal(err)
	}
	reply, err := decisionReply(api.ResolvedModel{}, questions, []byte(`{"answers": {"viral": {"type": "noul", "noul": 0.72}}, "usage": {"input_tokens": 1, "output_tokens": 1}}`))
	if err != nil || reply.Answers["viral"]["noul"] == nil {
		t.Fatalf("noul reply %+v %v", reply, err)
	}
}
