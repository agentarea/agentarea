package domain

import "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"

// TasksTarget is the target of a cap on how many tasks an agent starts.
const TasksTarget = "tasks"

// TaskQuotaOf reads a cap rule on the tasks target (api.TaskQuotaOf).
func TaskQuotaOf(ruleID string, params any) (api.TaskQuota, error) {
	return api.TaskQuotaOf(ruleID, params)
}
