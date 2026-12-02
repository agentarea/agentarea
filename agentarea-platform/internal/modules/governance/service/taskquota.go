package service

import (
	"context"
	"fmt"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/domain"
)

var _ api.TaskQuotas = (*Service)(nil)

// TaskQuotas is every enabled cap rule on the tasks target bound to the agent.
func (sv *Service) TaskQuotas(ctx context.Context, ws scope.Workspace, agentID string) ([]api.TaskQuota, error) {
	subjectType, target, effect, enabled := "agent", domain.TasksTarget, "cap", true
	var out []api.TaskQuota
	err := sv.read(ctx, ws, func(s db.Session) error {
		rules, err := sv.d.Policies.List(ctx, s, Filter{SubjectType: &subjectType, SubjectID: &agentID, Target: &target, Effect: &effect, Enabled: &enabled})
		if err != nil {
			return err
		}
		for _, r := range rules {
			q, err := domain.TaskQuotaOf(r.ID, r.Params)
			if err != nil {
				return fmt.Errorf("task limit %s: %w", r.ID, err)
			}
			out = append(out, q)
		}
		return nil
	})
	return out, err
}
