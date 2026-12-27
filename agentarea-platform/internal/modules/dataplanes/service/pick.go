package service

import (
	"context"
	"fmt"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
)

// Candidates are the machines a workload that runs on any of its
// workspace's machines may go to (ADR-0077); see api.Machines.
func (s *Service) Candidates(ctx context.Context, workspaceID string) ([]api.Candidate, error) {
	if err := s.off(workspaceID); err != nil {
		return nil, fmt.Errorf("%w: %w", api.ErrNoMachine, err)
	}
	ws, err := scope.NewWorkspace(workspaceID, "")
	if err != nil {
		return nil, err
	}
	all, err := s.dataplanes(ctx, ws)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, d := range all {
		if d.Has(api.RoleMCP) && d.OwnerID == "" {
			ids = append(ids, d.ID)
		}
	}
	connected, err := s.d.Links.Connected(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("read data plane connections: %w", err)
	}
	var up []string
	for _, id := range ids {
		if connected[id] {
			up = append(up, id)
		}
	}
	if len(up) == 0 {
		return nil, fmt.Errorf("%w: none of the workspace's machines that run MCP servers is connected", api.ErrNoMachine)
	}
	allowed, err := authz.AllowedOf(ctx, s.d.Graph, workspaceSubject(ws.ID()), authz.RelWorkspace, authz.TypeDataplane, up)
	if err != nil {
		return nil, err
	}
	bound := make(map[string]bool, len(allowed))
	for _, id := range allowed {
		bound[id] = true
	}
	since := s.d.Now().Add(-s.d.CapacityFresh)
	var out []api.Candidate
	unreported, stale := 0, 0
	for _, d := range all {
		switch {
		case !bound[d.ID]:
		case d.Capacity == nil || d.CapacityAt == nil:
			unreported++
		case d.CapacityAt.Before(since):
			stale++
		default:
			out = append(out, api.Candidate{ID: d.ID, Name: d.Name, Capacity: *d.Capacity})
		}
	}
	switch {
	case len(out) > 0:
		return out, nil
	case stale > 0:
		return nil, fmt.Errorf("%w: the connected machines have not reported their memory for over %s", api.ErrNoMachine, s.d.CapacityFresh)
	case unreported > 0:
		return nil, fmt.Errorf("%w: the connected machines report no memory; update them to this version", api.ErrNoMachine)
	}
	return nil, fmt.Errorf("%w: the graph binds none of the connected machines to the workspace", api.ErrNoMachine)
}
