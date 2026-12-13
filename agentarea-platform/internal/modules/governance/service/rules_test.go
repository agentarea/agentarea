package service

import (
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"testing"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
	. "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/domain"
)

func mkRule(target, effect string, params ...wirejson.Member) Rule {
	return Rule{SubjectType: "workspace", SubjectID: "ws-a", Target: target, Effect: effect, Enabled: true, Params: wirejson.Object(params)}
}

func param(k string, v any) wirejson.Member { return wirejson.Member{Key: k, Value: v} }

func TestParseTarget(t *testing.T) {
	for in, want := range map[string][3]string{"tool:send_email": {"tool", "send_email", "y"}, "tool:*": {"tool", "*", "y"}, "spend": {"spend", "", ""}, "*": {"all", "", ""}, "content": {"content", "", ""}} {
		kind, value, has, err := ParseTarget(in)
		if err != nil || kind != want[0] || value != want[1] || has != (want[2] == "y") {
			t.Errorf("ParseTarget(%q) = %q %q %v %v", in, kind, value, has, err)
		}
	}
	for _, bad := range []string{"", "garbage", "bogus:thing", ":x", "tool:"} {
		if _, _, _, err := ParseTarget(bad); err == nil {
			t.Errorf("ParseTarget(%q) accepted", bad)
		}
	}
}

func TestAssertEnforceable(t *testing.T) {
	ok := []Rule{
		mkRule("spend", "cap", param("amount_usd", "500.00"), param("period", "month")),
		mkRule("*", "approval", param("approvers", []any{"user:alice"})),
		mkRule("tool:send_email", "deny"),
		mkRule("tool:conn:crm:create_*", "deny"),
		mkRule("tool:mcpserver_status", "deny"),
		mkRule("content", "safety", param("prompt_injection", true)),
	}
	for _, r := range ok {
		if err := AssertEnforceable(r); err != nil {
			t.Errorf("%s/%s refused: %v", r.Target, r.Effect, err)
		}
	}
	bad := map[string]Rule{
		"#198":                          mkRule("tool:send_email", "approval", param("approvers", []any{"role:admin"})),
		"spend":                         mkRule("spend", "cap", param("amount_usd", "abc")),
		"not a wildcard 'tool:*'":       mkRule("tool:*", "deny"),
		"conditions (CEL)":              func() Rule { r := mkRule("tool:x", "deny"); c := "true"; r.Condition = &c; return r }(),
		"group subjects":                func() Rule { r := mkRule("tool:x", "deny"); r.SubjectType = "group"; return r }(),
		"caps apply to spend":           mkRule("tool:x", "cap"),
		"approval is enforceable on":    mkRule("tool", "approval"),
		"only enforceable on a content": mkRule("tool:x", "safety"),
		"tool:conn:<connection id or name>:<tool>":              mkRule("tool:mcp:crm:create_*", "deny"),
		"name it tool:conn:<connection id or name>:<tool>":      mkRule("tool:openapi:pets:list", "approval", param("approvers", []any{"user:a"})),
		"'tool:mcp*' names a connection's tool by its kind":     mkRule("tool:mcp*", "deny"),
		"'tool:openapi[a-z]*' names a connection's tool by its": mkRule("tool:openapi[a-z]*", "deny"),
	}
	for want, r := range bad {
		err := AssertEnforceable(r)
		if !errors.Is(err, ErrNotEnforceable) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", want, err)
		}
	}
	r := mkRule("tool:x", "deny")
	r.TargetNull = true
	if err := AssertEnforceable(r); !errors.Is(err, ErrNotEnforceable) {
		t.Errorf("null target: %v", err)
	}
	r = mkRule("tool:x", "")
	if err := AssertEnforceable(r); err == nil || errors.Is(err, ErrNotEnforceable) {
		t.Errorf("null effect must fail as a server error, got %v", err)
	}
}

func TestModelAndLLMToolSpendCaps(t *testing.T) {
	for _, r := range []Rule{
		mkRule("spend", "cap", param("amount_usd", "5"), param("model", "gemini-4-argon")),
		mkRule("spend", "cap", param("amount_usd", "1"), param("period", "run"), param("model", "gemini-4-argon")),
		mkRule("spend", "cap", param("amount_usd", "2"), param("tool", "llm_call")),
		mkRule("spend", "cap", param("amount_usd", "2"), param("period", "run"), param("tool", "llm_decide")),
	} {
		if err := AssertEnforceable(r); err != nil {
			t.Errorf("%v refused: %v", r.Params, err)
		}
	}
	for _, c := range []struct {
		want string
		r    Rule
	}{
		{"a model spend cap", mkRule("spend", "cap", param("amount_usd", "5"), param("model", "m"), param("category", "llm"))},
		{"a model spend cap", mkRule("spend", "cap", param("amount_usd", "5"), param("model", "m"), param("tool", "llm_call"))},
		{"names the connection_id", mkRule("spend", "cap", param("amount_usd", "5"), param("tool", "search"))},
	} {
		if err := AssertEnforceable(c.r); !errors.Is(err, ErrNotEnforceable) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: got %v", c.r.Params, err)
		}
	}
	doc, err := RulesToDocument([]Rule{mkRule("spend", "cap", param("amount_usd", "5"), param("model", "gemini-4-argon"))}, slog.Default())
	if err != nil || doc.Budget.MonthlySpendCapUSD != nil || len(doc.Budget.SpendCaps) != 1 || *doc.Budget.SpendCaps[0].Model != "gemini-4-argon" {
		t.Fatalf("budget %+v %v", doc.Budget, err)
	}
}

func TestRulesToDocument(t *testing.T) {
	doc, err := RulesToDocument([]Rule{
		mkRule("spend", "cap", param("amount_usd", "10.00"), param("period", "month")),
		mkRule("spend", "cap", param("amount_usd", "2"), param("period", "run")),
		mkRule("tokens", "cap", param("max_tokens", num(1000))),
		mkRule("tool:rm", "deny"),
		mkRule("tool:deploy", "approval", param("approvers", []any{"user:b"})),
		func() Rule { r := mkRule("tool:x", "deny"); r.Enabled = false; return r }(),
	}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	if doc.Budget == nil || doc.Budget.MonthlySpendCapUSD.String() != "10.00" || doc.Budget.RunBudgetUSD.Cmp(mustMoney(t, "2")) != 0 {
		t.Fatalf("budget %+v", doc.Budget)
	}
	if doc.Tokens == nil || *doc.Tokens.MaxTokens != 1000 {
		t.Fatalf("tokens %+v", doc.Tokens)
	}
	if doc.Tools == nil || len(doc.Tools.Denied) != 1 || doc.Tools.Denied[0] != "rm" {
		t.Fatalf("tools %+v", doc.Tools)
	}
	if doc.Approval == nil || len(doc.Approval.EscalationRules) != 1 || doc.Approval.EscalationRules[0] != "deploy" {
		t.Fatalf("approval %+v", doc.Approval)
	}
}

func num(n int) any { return json.Number(strconv.Itoa(n)) }

func mustMoney(t *testing.T, s string) money.Decimal {
	t.Helper()
	d, err := money.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestResolveRefusesLoosening(t *testing.T) {
	hi, lo := mustMoney(t, "10"), mustMoney(t, "20")
	got, err := Resolve([]Layer{{Scope: "workspace", Policy: &api.Policy{Budget: &api.Budget{RunBudgetUSD: &lo}}}, {Scope: "agent", Policy: nil}, {Scope: "task", Policy: &api.Policy{Budget: &api.Budget{RunBudgetUSD: &hi}}}}, []string{"a"})
	if err != nil || got.Budget.RunBudgetUSD.Cmp(hi) != 0 || got.SourcePolicyIDs[0] != "a" || got.ResolverVersion != api.ResolverVersion {
		t.Fatalf("got %+v %v", got, err)
	}
	turns := func(n int64) *api.Policy { return &api.Policy{Execution: &api.Execution{MaxModelTurns: &n}} }
	perTurn := func(n int64) *api.Policy { return &api.Policy{Execution: &api.Execution{MaxToolCallsPerTurn: &n}} }
	yes, no := true, false
	for want, layers := range map[string][]Layer{
		"agent policy: run_budget_usd 20 exceeds the workspace ceiling 10": {
			{Scope: "workspace", Policy: &api.Policy{Budget: &api.Budget{RunBudgetUSD: &hi}}}, {Scope: "agent", Policy: &api.Policy{Budget: &api.Budget{RunBudgetUSD: &lo}}}},
		"agent policy: max_tool_calls_per_turn 20 exceeds the workspace ceiling 10": {{Scope: "workspace", Policy: perTurn(10)}, {Scope: "agent", Policy: perTurn(20)}},
		"task policy: max_model_turns 80 exceeds the agent ceiling 50":              {{Scope: "workspace", Policy: turns(100)}, {Scope: "agent", Policy: turns(50)}, {Scope: "task", Policy: turns(80)}},
		"task policy: max_model_turns 80 exceeds the workspace ceiling 50":          {{Scope: "workspace", Policy: turns(50)}, {Scope: "agent", Policy: turns(50)}, {Scope: "task", Policy: turns(80)}},
		"agent policy: agent_monthly_spend_cap_usd 20 exceeds the workspace monthly_spend_cap_usd 10": {
			{Scope: "workspace", Policy: &api.Policy{Budget: &api.Budget{MonthlySpendCapUSD: &hi}}}, {Scope: "agent", Policy: &api.Policy{Budget: &api.Budget{AgentMonthlySpendCapUSD: &lo}}}},
		"agent policy: tools.allowed write is outside the workspace allowlist read_*": {
			{Scope: "workspace", Policy: &api.Policy{Tools: &api.Tools{Allowed: []string{"read_*"}}}}, {Scope: "agent", Policy: &api.Policy{Tools: &api.Tools{Allowed: []string{"write"}}}}},
		"user policy: requires_human_approval cannot be disabled; the workspace policy requires it": {
			{Scope: "workspace", Policy: &api.Policy{Approval: &api.Approval{RequiresHumanApproval: &yes}}}, {Scope: "user", Policy: &api.Policy{Approval: &api.Approval{RequiresHumanApproval: &no}}}},
		"agent policy: prompt_injection_detection_enabled cannot be disabled; the workspace policy enables it": {
			{Scope: "workspace", Policy: &api.Policy{ContentSafety: &api.ContentSafety{PromptInjectionDetectionEnabled: &yes}}},
			{Scope: "agent", Policy: &api.Policy{ContentSafety: &api.ContentSafety{PromptInjectionDetectionEnabled: &no}}}},
	} {
		_, err := Resolve(layers, nil)
		if !errors.Is(err, api.ErrPolicyRefused) || err.Error() != want {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}

func TestPatternIsWithin(t *testing.T) {
	for _, c := range []struct {
		child, parent string
		want          bool
	}{{"read_file", "read_*", true}, {"read_*", "read_*", true}, {"read_a*", "read_*", true}, {"write", "read_*", false}, {"*", "read_*", false}, {"x", "*", true}} {
		if got := PatternIsWithin(c.child, c.parent); got != c.want {
			t.Errorf("PatternIsWithin(%q, %q) = %v", c.child, c.parent, got)
		}
	}
}

func TestFetchSeenLinksOnlyIsAnOptInSafetyRule(t *testing.T) {
	ws, err := RulesToDocument([]Rule{mkRule("content", "safety", param("prompt_injection", true))}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	off, err := Resolve([]Layer{{Scope: "workspace", Policy: &ws}}, nil)
	if err != nil || off.ContentSafety.FetchSeenLinksOnly != nil {
		t.Fatalf("no rule turned it on, got %+v %v", off.ContentSafety, err)
	}
	rule := mkRule("content", "safety", param("fetch_seen_links_only", true))
	rule.SubjectType, rule.SubjectID = "agent", "a1"
	if err := AssertEnforceable(rule); err != nil {
		t.Fatal(err)
	}
	agent, err := RulesToDocument([]Rule{rule}, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	on, err := Resolve([]Layer{{Scope: "workspace", Policy: &ws}, {Scope: "agent", Policy: &agent}}, nil)
	if err != nil || on.ContentSafety.FetchSeenLinksOnly == nil || !*on.ContentSafety.FetchSeenLinksOnly {
		t.Fatalf("agent opt-in lost, got %+v %v", on.ContentSafety, err)
	}
	no := false
	_, err = Resolve([]Layer{{Scope: "agent", Policy: &agent}, {Scope: "task", Policy: &api.Policy{ContentSafety: &api.ContentSafety{FetchSeenLinksOnly: &no}}}}, nil)
	if !errors.Is(err, api.ErrPolicyRefused) || err.Error() != "task policy: fetch_seen_links_only cannot be disabled; the agent policy enables it" {
		t.Fatalf("a lower layer turned the opt-in off: %v", err)
	}
}

func TestATaskLimitIsACapOnTheTasksOfOneAgent(t *testing.T) {
	agentRule := func(params ...wirejson.Member) Rule {
		r := mkRule("tasks", "cap", params...)
		r.SubjectType, r.SubjectID = "agent", "a1"
		return r
	}
	byPlan := wirejson.Object{param("basic", json.Number("3")), param("pro", json.Number("10"))}
	ok := agentRule(param("per", "billingUserId"), param("plan", "plan"), param("max", byPlan), param("message", "Лимит смет исчерпан."))
	if err := AssertEnforceable(ok); err != nil {
		t.Fatalf("refused: %v", err)
	}
	q, err := TaskQuotaOf("r1", ok.Params)
	if err != nil || q.Per != "billingUserId" || q.Period != "month" || q.ByPlan["pro"] != 10 {
		t.Fatalf("%+v %v", q, err)
	}
	if owner, max, problem := q.Allowance(map[string]any{"billingUserId": "u1", "plan": "pro"}); owner != "u1" || max != 10 || problem != "" {
		t.Fatalf("allowance %q %d %q", owner, max, problem)
	}
	if _, _, problem := q.Allowance(map[string]any{"plan": "pro"}); problem == "" {
		t.Fatal("a task without the key the limit counts by is allowed")
	}
	if _, err := RulesToDocument([]Rule{ok}, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("a task limit breaks the run's policy: %v", err)
	}
	bad := map[string]Rule{
		"bind it to an agent":  mkRule("tasks", "cap", param("per", "u"), param("max", json.Number("1"))),
		"per is required":      agentRule(param("max", json.Number("1"))),
		"max is required":      agentRule(param("per", "u")),
		"greater than 0":       agentRule(param("per", "u"), param("max", json.Number("0"))),
		"needs plan":           agentRule(param("per", "u"), param("max", byPlan)),
		"month or forever":     agentRule(param("per", "u"), param("max", json.Number("1")), param("period", "week")),
		"unknown field window": agentRule(param("per", "u"), param("max", json.Number("1")), param("window", "x")),
	}
	for want, r := range bad {
		if err := AssertEnforceable(r); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
}
