package domain

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
)

func refused(msg string) error { return &api.ValidationError{Message: msg} }

// Layer is one scope of the stack Resolve folds: who set it (workspace,
// agent, user, task, ...) and its policy; a nil Policy is skipped.
type Layer struct {
	Scope  string
	Policy *api.Policy
}

// Resolve is PolicyResolver.resolve: the layers, highest first, folded into
// one monotonic policy. A lower layer that loosens a higher one is refused
// with the field, its value, the ceiling and the layers that set them.
func Resolve(layers []Layer, sourceIDs []string) (api.Policy, error) {
	var current api.Policy
	for i, l := range layers {
		if l.Policy == nil {
			continue
		}
		if v := loosens(current, *l.Policy); v != nil {
			return api.Policy{}, refused(v.say(l.Scope, origin(layers[:i], *l.Policy, v.key)))
		}
		current = merge(current, *l.Policy)
	}
	if sourceIDs == nil {
		sourceIDs = []string{}
	}
	current.SourcePolicyIDs = sourceIDs
	current.ResolverVersion = api.ResolverVersion
	return current, nil
}

// origin is the scope of the highest layer above whose fold already sets the
// ceiling l loosens: the first prefix l loosens with the same key.
func origin(above []Layer, l api.Policy, key string) string {
	var ceiling api.Policy
	for _, h := range above {
		if h.Policy == nil {
			continue
		}
		ceiling = merge(ceiling, *h.Policy)
		if v := loosens(ceiling, l); v != nil && v.key == key {
			return h.Scope
		}
	}
	return "higher-scope"
}

// LowerLimits is a layer with the lower of a's and b's token and execution
// limits, so it tightens both.
func LowerLimits(a, b api.Policy) api.Policy {
	return api.Policy{Tokens: mergeTokens(a.Tokens, b.Tokens), Execution: mergeExecution(a.Execution, b.Execution)}
}

// loosening is how a lower layer loosens a higher one: key is the field and
// the ceiling, say the refusal given the lower layer and the one that set it.
type loosening struct {
	key string
	say func(lower, origin string) string
}

func exceeded(field, value, ceiling string) *loosening {
	return &loosening{key: field + " " + ceiling, say: func(lower, origin string) string {
		return fmt.Sprintf("%s policy: %s %s exceeds the %s ceiling %s", lower, field, value, origin, ceiling)
	}}
}

type decimal[T any] interface {
	ordered[T]
	String() string
}

func overMoney[T decimal[T]](field string, h, l *T) *loosening {
	if h == nil || l == nil || (*l).Cmp(*h) <= 0 {
		return nil
	}
	return exceeded(field, (*l).String(), (*h).String())
}

func overInt(field string, h, l *int64) *loosening {
	if h == nil || l == nil || *l <= *h {
		return nil
	}
	return exceeded(field, itoa(*l), itoa(*h))
}

func disabled(field, verb string) *loosening {
	return &loosening{key: field, say: func(lower, origin string) string {
		return fmt.Sprintf("%s policy: %s cannot be disabled; the %s policy %s it", lower, field, origin, verb)
	}}
}

func first(vs ...*loosening) *loosening {
	for _, v := range vs {
		if v != nil {
			return v
		}
	}
	return nil
}

// personOverWorkspace is a person's monthly cap above the workspace's own, which would never be reached.
func personOverWorkspace(h, l *api.Budget) *loosening {
	if h == nil || l == nil || h.MonthlySpendCapUSD == nil {
		return nil
	}
	for _, c := range l.SpendCaps {
		if c.OwnUser && c.WholeSpend() && c.Currency == nil && c.AmountUSD.Cmp(*h.MonthlySpendCapUSD) > 0 {
			return exceeded("monthly_spend_cap_usd", c.AmountUSD.String(), h.MonthlySpendCapUSD.String())
		}
	}
	return nil
}

func loosens(h, l api.Policy) *loosening {
	if h.Budget != nil && l.Budget != nil {
		if v := first(
			overMoney("monthly_spend_cap_usd", h.Budget.MonthlySpendCapUSD, l.Budget.MonthlySpendCapUSD),
			overMoney("agent_monthly_spend_cap_usd", h.Budget.AgentMonthlySpendCapUSD, l.Budget.AgentMonthlySpendCapUSD),
			overMoney("run_budget_usd", h.Budget.RunBudgetUSD, l.Budget.RunBudgetUSD),
			overMoney("service_budget_usd", h.Budget.ServiceBudgetUSD, l.Budget.ServiceBudgetUSD),
		); v != nil {
			return v
		}
		if h.Budget.MonthlySpendCapUSD != nil && l.Budget.AgentMonthlySpendCapUSD != nil &&
			l.Budget.AgentMonthlySpendCapUSD.Cmp(*h.Budget.MonthlySpendCapUSD) > 0 {
			value, ceiling := l.Budget.AgentMonthlySpendCapUSD.String(), h.Budget.MonthlySpendCapUSD.String()
			return &loosening{key: "agent_monthly_spend_cap_usd monthly_spend_cap_usd " + ceiling, say: func(lower, origin string) string {
				return fmt.Sprintf("%s policy: agent_monthly_spend_cap_usd %s exceeds the %s monthly_spend_cap_usd %s", lower, value, origin, ceiling)
			}}
		}
	}
	if v := personOverWorkspace(h.Budget, l.Budget); v != nil {
		return v
	}
	if h.Tokens != nil && l.Tokens != nil {
		if v := first(
			overInt("max_tokens", h.Tokens.MaxTokens, l.Tokens.MaxTokens),
			overInt("max_tokens_per_call", h.Tokens.MaxTokensPerCall, l.Tokens.MaxTokensPerCall),
		); v != nil {
			return v
		}
	}
	if h.Execution != nil && l.Execution != nil {
		if v := first(
			overInt("max_model_turns", h.Execution.MaxModelTurns, l.Execution.MaxModelTurns),
			overInt("max_tool_calls_per_turn", h.Execution.MaxToolCallsPerTurn, l.Execution.MaxToolCallsPerTurn),
			overInt("max_tool_calls_total", h.Execution.MaxToolCallsTotal, l.Execution.MaxToolCallsTotal),
		); v != nil {
			return v
		}
	}
	if h.Tools != nil && l.Tools != nil && h.Tools.Allowed != nil && l.Tools.Allowed != nil {
		for _, pattern := range l.Tools.Allowed {
			within := false
			for _, parent := range h.Tools.Allowed {
				if PatternIsWithin(pattern, parent) {
					within = true
					break
				}
			}
			if !within {
				allowlist := strings.Join(h.Tools.Allowed, ", ")
				return &loosening{key: "tools.allowed " + pattern + " " + allowlist, say: func(lower, origin string) string {
					return fmt.Sprintf("%s policy: tools.allowed %s is outside the %s allowlist %s", lower, pattern, origin, allowlist)
				}}
			}
		}
	}
	if h.Approval != nil && l.Approval != nil && isTrue(h.Approval.RequiresHumanApproval) && isFalse(l.Approval.RequiresHumanApproval) {
		return disabled("requires_human_approval", "requires")
	}
	if h.ContentSafety != nil && l.ContentSafety != nil &&
		isTrue(h.ContentSafety.PromptInjectionDetectionEnabled) && isFalse(l.ContentSafety.PromptInjectionDetectionEnabled) {
		return disabled("prompt_injection_detection_enabled", "enables")
	}
	if h.ContentSafety != nil && l.ContentSafety != nil &&
		isTrue(h.ContentSafety.FetchSeenLinksOnly) && isFalse(l.ContentSafety.FetchSeenLinksOnly) {
		return disabled("fetch_seen_links_only", "enables")
	}
	return nil
}

func isTrue(b *bool) bool  { return b != nil && *b }
func isFalse(b *bool) bool { return b != nil && !*b }

func merge(h, l api.Policy) api.Policy {
	return api.Policy{
		Budget:        mergeBudget(h.Budget, l.Budget),
		Tokens:        mergeTokens(h.Tokens, l.Tokens),
		Execution:     mergeExecution(h.Execution, l.Execution),
		Tools:         mergeTools(h.Tools, l.Tools),
		Approval:      mergeApproval(h.Approval, l.Approval),
		ContentSafety: mergeContentSafety(h.ContentSafety, l.ContentSafety),
	}
}

func mergeBudget(h, l *api.Budget) *api.Budget {
	if h == nil {
		return l
	}
	if l == nil {
		return h
	}
	var caps []api.SpendCap
	caps = append(append(caps, h.SpendCaps...), l.SpendCaps...)
	if len(caps) == 0 {
		caps = nil
	}
	return &api.Budget{
		MonthlySpendCapUSD:      minMoney(h.MonthlySpendCapUSD, l.MonthlySpendCapUSD),
		AgentMonthlySpendCapUSD: minMoney(h.AgentMonthlySpendCapUSD, l.AgentMonthlySpendCapUSD),
		RunBudgetUSD:            minMoney(h.RunBudgetUSD, l.RunBudgetUSD),
		ServiceBudgetUSD:        minMoney(h.ServiceBudgetUSD, l.ServiceBudgetUSD),
		SpendCaps:               caps,
	}
}

func mergeTokens(h, l *api.Tokens) *api.Tokens {
	if h == nil {
		return l
	}
	if l == nil {
		return h
	}
	return &api.Tokens{MaxTokens: minInt(h.MaxTokens, l.MaxTokens), MaxTokensPerCall: minInt(h.MaxTokensPerCall, l.MaxTokensPerCall)}
}

func mergeExecution(h, l *api.Execution) *api.Execution {
	if h == nil {
		return l
	}
	if l == nil {
		return h
	}
	return &api.Execution{
		MaxModelTurns:       minInt(h.MaxModelTurns, l.MaxModelTurns),
		MaxToolCallsPerTurn: minInt(h.MaxToolCallsPerTurn, l.MaxToolCallsPerTurn),
		MaxToolCallsTotal:   minInt(h.MaxToolCallsTotal, l.MaxToolCallsTotal),
	}
}

func mergeTools(h, l *api.Tools) *api.Tools {
	if h == nil {
		return l
	}
	if l == nil {
		return h
	}
	allowed := h.Allowed
	if l.Allowed != nil {
		allowed = l.Allowed
	}
	return &api.Tools{Allowed: allowed, Denied: Dedupe(append(append([]string{}, h.Denied...), l.Denied...))}
}

func mergeApproval(h, l *api.Approval) *api.Approval {
	if h == nil {
		return l
	}
	if l == nil {
		return h
	}
	required := isTrue(h.RequiresHumanApproval) || isTrue(l.RequiresHumanApproval)
	return &api.Approval{
		RequiresHumanApproval: &required,
		EscalationRules:       Dedupe(append(append([]string{}, h.EscalationRules...), l.EscalationRules...)),
		Approvers:             Dedupe(append(append([]string{}, h.Approvers...), l.Approvers...)),
		ApproversByTool:       mergeApproversByTool(h.ApproversByTool, l.ApproversByTool),
	}
}

func mergeApproversByTool(h, l []api.ToolApprovers) []api.ToolApprovers {
	out := make([]api.ToolApprovers, 0, len(h)+len(l))
	for _, e := range h {
		out = append(out, api.ToolApprovers{Tool: e.Tool, Refs: append([]string{}, e.Refs...)})
	}
	for _, e := range l {
		i := slices.IndexFunc(out, func(x api.ToolApprovers) bool { return x.Tool == e.Tool })
		if i < 0 {
			out = append(out, api.ToolApprovers{Tool: e.Tool, Refs: Dedupe(append([]string{}, e.Refs...))})
			continue
		}
		out[i].Refs = Dedupe(append(out[i].Refs, e.Refs...))
	}
	return out
}

func mergeContentSafety(h, l *api.ContentSafety) *api.ContentSafety {
	if h == nil {
		return l
	}
	if l == nil {
		return h
	}
	on := isTrue(h.PromptInjectionDetectionEnabled) || isTrue(l.PromptInjectionDetectionEnabled)
	check := l.AnswerCheck
	if check == nil {
		check = h.AnswerCheck
	}
	var seenLinks *bool
	if h.FetchSeenLinksOnly != nil || l.FetchSeenLinksOnly != nil {
		v := isTrue(h.FetchSeenLinksOnly) || isTrue(l.FetchSeenLinksOnly)
		seenLinks = &v
	}
	return &api.ContentSafety{PromptInjectionDetectionEnabled: &on, AnswerCheck: check, FetchSeenLinksOnly: seenLinks}
}

// Dedupe keeps the first of each value, in order (dict.fromkeys).
func Dedupe(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

type ordered[T any] interface{ Cmp(T) int }

func minMoney[T ordered[T]](a, b *T) *T {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if (*b).Cmp(*a) < 0 {
		return b
	}
	return a
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func minInt(a, b *int64) *int64 {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if *b < *a {
		return b
	}
	return a
}

// PatternIsWithin is _pattern_is_within: a lower scope's allowlist pattern
// admitted by a higher one's.
func PatternIsWithin(child, parent string) bool {
	if child == parent || parent == "*" {
		return true
	}
	if !strings.ContainsAny(child, "*?") {
		return api.Fnmatch(child, parent)
	}
	if strings.HasSuffix(parent, "*") && !strings.ContainsAny(parent[:len(parent)-1], "*?") {
		return strings.HasPrefix(child, parent[:len(parent)-1])
	}
	return false
}

// ValidateCallerApprovers refuses a caller layer naming an approver the
// ceiling does not admit: every named approver must be in each non-empty
// ceiling set.
func ValidateCallerApprovers(ceiling, caller api.Policy) error {
	if caller.Approval == nil || ceiling.Approval == nil {
		return nil
	}
	var sets [][]string
	if len(ceiling.Approval.Approvers) > 0 {
		sets = append(sets, ceiling.Approval.Approvers)
	}
	for _, e := range ceiling.Approval.ApproversByTool {
		if len(e.Refs) > 0 {
			sets = append(sets, e.Refs)
		}
	}
	if len(sets) == 0 {
		return nil
	}
	admitted := func(ref string) bool {
		for _, s := range sets {
			if !slices.Contains(s, ref) {
				return false
			}
		}
		return true
	}
	named := append([]string{}, caller.Approval.Approvers...)
	for _, e := range caller.Approval.ApproversByTool {
		named = append(named, e.Refs...)
	}
	var added []string
	for _, r := range named {
		if !admitted(r) && !slices.Contains(added, r) {
			added = append(added, r)
		}
	}
	if len(added) == 0 {
		return nil
	}
	sort.Strings(added)
	return refused("task policy cannot add approvers beyond the workspace policy: " + strings.Join(added, ", "))
}

// LimitCeilings is _limit_ceilings: what the policy allows for each limit a
// continuation grant raises, keyed by the failure reason; unbounded ones are left out.
func LimitCeilings(p api.Policy) []api.Ceiling {
	var out []api.Ceiling
	if p.Execution != nil && p.Execution.MaxModelTurns != nil {
		out = append(out, api.Ceiling{Reason: "iteration_limit", Value: itoa(*p.Execution.MaxModelTurns)})
	}
	if p.Execution != nil && p.Execution.MaxToolCallsTotal != nil {
		out = append(out, api.Ceiling{Reason: "tool_call_limit", Value: itoa(*p.Execution.MaxToolCallsTotal)})
	}
	if p.Tokens != nil && p.Tokens.MaxTokens != nil {
		out = append(out, api.Ceiling{Reason: "token_limit", Value: itoa(*p.Tokens.MaxTokens)})
	}
	if p.Budget != nil && p.Budget.RunBudgetUSD != nil {
		out = append(out, api.Ceiling{Reason: "budget_exceeded", Value: p.Budget.RunBudgetUSD.String()})
	}
	return out
}
