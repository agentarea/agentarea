package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/domain"
)

// LastActivity is when a file of each project last changed, by project id,
// for the projects with any change.
func (s *Service) LastActivity(ctx context.Context, ws scope.Workspace, ps []domain.Project) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	if s.d.Activity == nil || len(ps) == 0 {
		return out, nil
	}
	prefixes := make([]string, 0, len(ps))
	byPrefix := map[string]string{}
	for _, p := range ps {
		id, err := uuid.Parse(p.ID)
		if err != nil {
			return nil, err
		}
		prefix := projectPath(id, "")
		prefixes = append(prefixes, prefix)
		byPrefix[prefix] = p.ID
	}
	changes, err := s.d.Activity.LastChanges(ctx, ws, prefixes)
	if err != nil {
		return nil, err
	}
	for prefix, at := range changes {
		out[byPrefix[prefix]] = at
	}
	return out, nil
}
