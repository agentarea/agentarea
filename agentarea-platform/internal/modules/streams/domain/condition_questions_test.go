package domain_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/streams/domain"
)

func postQuestions() map[string]any {
	return map[string]any{
		"icp_fit": map[string]any{"type": "score", "instructions": "How much does our ICP care?",
			"criteria": []any{"not at all", "somewhat", "a lot"}},
		"viral":  map[string]any{"type": "noul", "instructions": "Will this post spread?"},
		"format": map[string]any{"type": "choice", "instructions": "What do we write?", "criteria": map[string]any{"post": "our own post", "skip": "nothing"}},
	}
}

func passOn(rules ...any) map[string]any { return map[string]any{"logic": "and", "rules": rules} }

func TestAConditionThatAsksItsOwnQuestionsIsCheckedQuestionByQuestion(t *testing.T) {
	base := func(extra map[string]any) map[string]any {
		c := map[string]any{"type": "llm", "description": "worth a post", "model_id": "m"}
		for k, v := range extra {
			c[k] = v
		}
		return c
	}
	ok := base(map[string]any{"questions": postQuestions(),
		"pass": passOn(map[string]any{"field": "icp_fit.score", "operator": "gte", "value": 1.5})})
	if errs := domain.ConditionSyntaxErrors(ok); len(errs) != 0 {
		t.Fatalf("valid condition: %v", errs)
	}
	for name, tc := range map[string]struct {
		c    map[string]any
		want []string
	}{
		"no pass": {base(map[string]any{"questions": postQuestions()}),
			[]string{"An LLM condition with questions needs a 'pass' rule over their answers"}},
		"pass alone": {base(map[string]any{"pass": passOn()}),
			[]string{"An LLM condition with a 'pass' rule needs the 'questions' it passes on"}},
		"bad questions": {base(map[string]any{
			"questions": map[string]any{
				"a": map[string]any{"type": "rate", "instructions": "x"},
				"b": map[string]any{"type": "choice", "instructions": "x", "criteria": map[string]any{"only": "one"}},
				"c": map[string]any{"type": "noul", "instructions": "", "criteria": []any{"x", "y"}},
			},
			"pass": passOn(map[string]any{"field": "d.noul", "operator": "gt", "value": 0.5}),
		}), []string{
			"Question 'a' has type 'rate'; it is choice, noul or score",
			"Choice question 'b' needs criteria: two or more options, each with what it means",
			"Question 'c' needs instructions",
			"Noul question 'c' takes no criteria: its answer is the probability of yes",
			"pass: Rule 0 reads 'd.noul', which names no question",
		}},
	} {
		if got := domain.ConditionSyntaxErrors(tc.c); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

func TestADecisionModelIsAskedTheConditionsOwnQuestionsAndItsPassRuleDecides(t *testing.T) {
	q := domain.LLMQuestion{Description: "worth a post", Event: map[string]any{"text": "hi"}, Questions: postQuestions(),
		Pass: passOn(map[string]any{"field": "icp_fit.score", "operator": "gte", "value": 1.5},
			map[string]any{"field": "format.choice", "operator": "ne", "value": "skip"})}
	state, asked := domain.ConditionDecision(q, nil)
	if state["condition"] != "worth a post" || !reflect.DeepEqual(asked, postQuestions()) {
		t.Fatalf("state %v asked %v", state, asked)
	}
	answers := map[string]map[string]any{
		"icp_fit": {"type": "score", "score": json.Number("1.8")},
		"viral":   {"type": "noul", "noul": json.Number("0.72")},
		"format":  {"type": "choice", "choice": "post"},
	}
	v, err := domain.QuestionsVerdict(q, answers)
	if err != nil || !v.Met || v.Reason != "format=post, icp_fit=1.8, viral=0.72; pass rule (AND): 2 of 2 rules matched" ||
		v.Answers["viral"]["noul"] != 0.72 {
		t.Fatalf("met = %+v %v", v, err)
	}
	answers["format"] = map[string]any{"type": "choice", "choice": "skip"}
	if v, err = domain.QuestionsVerdict(q, answers); err != nil || v.Met {
		t.Fatalf("skip = %+v %v", v, err)
	}
}
