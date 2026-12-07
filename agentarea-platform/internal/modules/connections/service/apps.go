package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
)

var _ api.Apps = (*Service)(nil)

// App is the MCP instance of ws with id as an app page renders it; an id that
// is not a UUID names nothing. The caller has decided who may see it.
func (s *Service) App(ctx context.Context, ws scope.Workspace, id string) (api.App, bool, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return api.App{}, false, nil
	}
	sess, release, err := s.d.DB.Read(ctx, ws)
	if err != nil {
		return api.App{}, false, err
	}
	defer release()
	inst, ok, err := s.d.Instances.Get(ctx, sess, parsed)
	if err != nil || !ok {
		return api.App{}, false, err
	}
	tools := inst.AvailableTools()
	if tools == nil {
		tools = []any{}
	}
	return api.App{
		ID: inst.ID, Name: inst.Name, Transport: inst.Transport,
		VerificationStatus: inst.Verification.Status, Tools: tools,
	}, true, nil
}
