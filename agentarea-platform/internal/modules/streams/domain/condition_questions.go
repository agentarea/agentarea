package domain

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// An LLM condition decided by a decision model may ask its own questions about the event
// (questions) and pass on a rule over their answers (pass). The answers then reach the task the
// trigger starts, so the agent reads what the model scored instead of asking again.
const (
	QuestionChoice = "choice"
	QuestionNoul   = "noul"
	QuestionScore  = "score"
)

// ConditionAnswersParameter is the task parameter that carries a condition's answers.
const ConditionAnswersParameter = "condition_answers"

// HasQuestions reports whether an LLM condition asks its own questions.
func HasQuestions(c map[string]any) bool {
	_, has := c["questions"]
	return has
}

// questionsErrors are the syntax errors of an LLM condition's questions and pass rule.
func questionsErrors(c map[string]any) ([]string, error) {
	qs, hasQ := c["questions"]
	pass, hasP := c["pass"]
	if !hasQ {
		if hasP {
			return []string{"An LLM condition with a 'pass' rule needs the 'questions' it passes on"}, nil
		}
		return nil, nil
	}
	m, ok := qs.(map[string]any)
	if !ok || len(m) == 0 {
		return []string{"questions must map each question's name to the question"}, nil
	}
	var errs []string
	for _, name := range sortedKeys(m) {
		errs = append(errs, questionErrors(name, m[name])...)
	}
	if !hasP {
		return append(errs, "An LLM condition with questions needs a 'pass' rule over their answers"), nil
	}
	rule, ok := pass.(map[string]any)
	if !ok {
		return append(errs, "pass must be a rule over the answers: its logic and rules"), nil
	}
	ruleErrs, err := ruleConditionErrors(rule)
	if err != nil {
		return nil, err
	}
	for _, e := range ruleErrs {
		errs = append(errs, "pass: "+e)
	}
	rules, _ := rule["rules"].([]any)
	for i, r := range rules {
		rm, _ := r.(map[string]any)
		field, _ := rm["field"].(string)
		if name, _, _ := strings.Cut(field, "."); field != "" {
			if _, asked := m[name]; !asked {
				errs = append(errs, fmt.Sprintf("pass: Rule %d reads '%s', which names no question", i, field))
			}
		}
	}
	return errs, nil
}

func questionErrors(name string, v any) []string {
	q, ok := v.(map[string]any)
	if !ok {
		return []string{fmt.Sprintf("Question '%s' must be a mapping", name)}
	}
	var errs []string
	for _, k := range sortedKeys(q) {
		if k != "type" && k != "instructions" && k != "criteria" {
			errs = append(errs, fmt.Sprintf("Question '%s' has '%s'; a question has type, instructions and criteria", name, k))
		}
	}
	kind, _ := q["type"].(string)
	if kind != QuestionChoice && kind != QuestionNoul && kind != QuestionScore {
		errs = append(errs, fmt.Sprintf("Question '%s' has type '%v'; it is choice, noul or score", name, q["type"]))
	}
	if s, _ := q["instructions"].(string); strings.TrimSpace(s) == "" {
		errs = append(errs, fmt.Sprintf("Question '%s' needs instructions", name))
	}
	criteria, has := q["criteria"]
	switch kind {
	case QuestionChoice:
		if c, ok := criteria.(map[string]any); !ok || len(c) < 2 {
			errs = append(errs, fmt.Sprintf("Choice question '%s' needs criteria: two or more options, each with what it means", name))
		}
	case QuestionScore:
		if c, ok := criteria.([]any); !ok || len(c) < 2 {
			errs = append(errs, fmt.Sprintf("Score question '%s' needs criteria: two or more levels, lowest first", name))
		}
	case QuestionNoul:
		if has {
			errs = append(errs, fmt.Sprintf("Noul question '%s' takes no criteria: its answer is the probability of yes", name))
		}
	}
	return errs
}

// QuestionsVerdict is the verdict of a condition that asked its own questions: its pass rule over
// the answers. The verdict carries the answers and names them in its reason.
func QuestionsVerdict(q LLMQuestion, answers map[string]map[string]any) (ConditionVerdict, error) {
	plain := make(map[string]map[string]any, len(answers))
	data := make(map[string]any, len(answers))
	for k, a := range answers {
		p, _ := plainNumbers(a).(map[string]any)
		plain[k], data[k] = p, p
	}
	v, err := evaluateRule(q.Pass, data)
	if err != nil {
		return ConditionVerdict{}, err
	}
	v.Answers = plain
	v.Reason = AnswersLine(plain) + "; pass " + v.Reason
	return v, nil
}

// AnswersLine is the answers on one line, each question by its value: "format=post, virality=0.72".
func AnswersLine(answers map[string]map[string]any) string {
	keys := make([]string, 0, len(answers))
	for k := range answers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		a := answers[k]
		kind, _ := a["type"].(string)
		switch v := a[kind].(type) {
		case float64:
			parts = append(parts, k+"="+strconv.FormatFloat(v, 'g', 3, 64))
		default:
			parts = append(parts, fmt.Sprintf("%s=%v", k, v))
		}
	}
	return strings.Join(parts, ", ")
}

// plainNumbers turns the json.Numbers a decision reply keeps into float64, so rules compare them.
func plainNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return f
		}
		return x.String()
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = plainNumbers(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = plainNumbers(e)
		}
		return out
	}
	return v
}
