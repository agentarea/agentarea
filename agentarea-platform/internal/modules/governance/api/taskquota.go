package api

import (
	"context"
	"fmt"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
)

// TaskQuota caps how many tasks an agent starts for one value of a task
// metadata key: a cap rule on the tasks target, bound to the agent.
type TaskQuota struct {
	RuleID string
	// Per is the metadata key whose value owns a count, as billingUserId.
	Per string
	// Period is month (a calendar month, UTC) or forever.
	Period string
	// Max is the cap when Plan is empty.
	Max int64
	// Plan is the metadata key naming the plan; the cap is then ByPlan[plan].
	Plan    string
	ByPlan  map[string]int64
	Message string
}

// TaskQuotas reads the task quotas an agent's rules set.
type TaskQuotas interface {
	TaskQuotas(ctx context.Context, ws scope.Workspace, agentID string) ([]TaskQuota, error)
}

// Allowance is whose count a task with this app metadata draws on and how
// many it allows; problem says why a task without what the quota needs
// cannot start.
func (q TaskQuota) Allowance(meta map[string]any) (owner string, max int64, problem string) {
	owner, ok := metaText(meta, q.Per)
	if !ok {
		return "", 0, fmt.Sprintf("the task's metadata has no %s, which the agent's task limit counts by", q.Per)
	}
	if q.Plan == "" {
		return owner, q.Max, ""
	}
	plan, ok := metaText(meta, q.Plan)
	if !ok {
		return "", 0, fmt.Sprintf("the task's metadata has no %s, which the agent's task limit takes the plan from", q.Plan)
	}
	max, ok = q.ByPlan[plan]
	if !ok {
		return "", 0, fmt.Sprintf("plan %q has no task limit for this agent", plan)
	}
	return owner, max, ""
}

// Since is when the period counting at now began; the zero time for forever.
func (q TaskQuota) Since(now time.Time) time.Time {
	if q.Period == "forever" {
		return time.Time{}
	}
	u := now.UTC()
	return time.Date(u.Year(), u.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// Refusal is what the delegating agent reads when the cap is reached.
func (q TaskQuota) Refusal(agent string, max int64) string {
	if q.Message != "" {
		return q.Message
	}
	when := "this month"
	if q.Period == "forever" {
		when = "in total"
	}
	return fmt.Sprintf("Usage limit reached: %s may run %d time(s) %s for this %s. Tell the user the limit is used up.", agent, max, when, q.Per)
}

func metaText(meta map[string]any, key string) (string, bool) {
	v, ok := meta[key]
	if !ok || v == nil {
		return "", false
	}
	s := fmt.Sprint(v)
	return s, s != ""
}
