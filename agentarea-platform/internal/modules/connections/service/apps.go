package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
)

var _ api.Apps = (*Service)(nil)

// App is the connection of ws with id, of either kind, as an app page renders
// it; an id that is not a UUID names nothing. The caller has decided who may
// see it.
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
	if err != nil {
		return api.App{}, false, err
	}
	if ok {
		tools := inst.AvailableTools()
		if tools == nil {
			tools = []any{}
		}
		return api.App{
			ID: inst.ID, Name: inst.Name, Kind: api.KindMCP, Transport: inst.Transport,
			VerificationStatus: inst.Verification.Status, Tools: tools,
		}, true, nil
	}
	conn, ok, err := s.d.Connections.Get(ctx, sess, parsed)
	if err != nil || !ok {
		return api.App{}, false, err
	}
	tools := make([]any, 0, len(conn.AvailableTools))
	for _, t := range conn.AvailableTools {
		tools = append(tools, map[string]any{"name": t.Name, "description": t.Description, "inputSchema": t.InputSchema})
	}
	return api.App{ID: conn.ID, Name: conn.Name, Kind: api.KindOpenAPI, Tools: tools}, true, nil
}
