package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
)

// TaskQuotaOf reads a cap rule on the tasks target:
//
//	{per: billingUserId, period: month, max: 3}
//	{per: billingUserId, plan: plan, max: {free: 1, basic: 3}, message: "..."}
func TaskQuotaOf(ruleID string, params any) (TaskQuota, error) {
	o, ok := params.(wirejson.Object)
	if !ok {
		return TaskQuota{}, errors.New("params must be a mapping")
	}
	q := TaskQuota{RuleID: ruleID, Period: "month"}
	var problems []string
	for _, m := range o {
		switch m.Key {
		case "per", "plan", "message":
			s, ok := m.Value.(string)
			if !ok || strings.TrimSpace(s) == "" {
				problems = append(problems, m.Key+" must be non-empty text")
				continue
			}
			switch m.Key {
			case "per":
				q.Per = s
			case "plan":
				q.Plan = s
			default:
				q.Message = s
			}
		case "period":
			if m.Value != "month" && m.Value != "forever" {
				problems = append(problems, "period must be month or forever")
				continue
			}
			q.Period = m.Value.(string)
		case "max":
			if plans, isMap := m.Value.(wirejson.Object); isMap {
				q.ByPlan = map[string]int64{}
				for _, p := range plans {
					n, ok := positiveCount(p.Value)
					if !ok {
						problems = append(problems, fmt.Sprintf("max.%s must be a whole number greater than 0", p.Key))
						continue
					}
					q.ByPlan[p.Key] = n
				}
				continue
			}
			n, ok := positiveCount(m.Value)
			if !ok {
				problems = append(problems, "max must be a whole number greater than 0, or a mapping of plan to one")
				continue
			}
			q.Max = n
		default:
			problems = append(problems, fmt.Sprintf("unknown field %s; a task limit takes per, period, max, plan and message", m.Key))
		}
	}
	switch {
	case len(problems) > 0:
	case q.Per == "":
		problems = append(problems, "per is required: the metadata key whose value owns the count")
	case q.ByPlan == nil && q.Max == 0:
		problems = append(problems, "max is required")
	case q.ByPlan != nil && q.Plan == "":
		problems = append(problems, "max by plan needs plan: the metadata key naming the plan")
	case q.ByPlan != nil && len(q.ByPlan) == 0:
		problems = append(problems, "max by plan names no plan")
	case q.ByPlan == nil && q.Plan != "":
		problems = append(problems, "plan needs max to be a mapping of plan to its limit")
	}
	if len(problems) > 0 {
		return TaskQuota{}, errors.New(strings.Join(problems, "; "))
	}
	return q, nil
}

func positiveCount(v any) (int64, bool) {
	switch x := v.(type) {
	case json.Number:
		n, err := strconv.ParseInt(string(x), 10, 64)
		return n, err == nil && n > 0
	case wirejson.Float:
		f := float64(x)
		return int64(f), f > 0 && f == math.Trunc(f) && f < math.MaxInt64
	case float64:
		return int64(x), x > 0 && x == math.Trunc(x) && x < math.MaxInt64
	case int:
		return int64(x), x > 0
	case int64:
		return x, x > 0
	}
	return 0, false
}
