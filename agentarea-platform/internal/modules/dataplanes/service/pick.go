package service

import (
	"context"
	"fmt"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/domain"
)

// pickAttempts bounds re-reading the machines when another start took the
// memory of the one chosen first.
const pickAttempts = 3

// Pick is the machine a workload that runs on any of its workspace's
// machines goes to (ADR-0077); see api.Machines.
func (s *Service) Pick(ctx context.Context, workspaceID string, memoryBytes int64) (string, error) {
	ws, err := scope.NewWorkspace(workspaceID, "")
	if err != nil {
		return "", err
	}
	for range pickAttempts {
		d, need, err := s.fittest(ctx, ws, memoryBytes)
		if err != nil {
			return "", err
		}
		var reserved bool
		err = s.d.DB.Write(ctx, ws, func(ctx context.Context, ss db.Session) error {
			reserved, err = s.d.Store.Reserve(ctx, ss, d.ID, need)
			return err
		})
		if err != nil {
			return "", fmt.Errorf("reserve memory on data plane %s: %w", d.ID, err)
		}
		if reserved {
			return d.ID, nil
		}
	}
	return "", fmt.Errorf("%w: other MCP servers starting now took the free memory of the workspace's machines; try again", api.ErrNoMachine)
}

// fittest is the candidate with the most free memory that covers the
// workload's, and that memory.
func (s *Service) fittest(ctx context.Context, ws scope.Workspace, memoryBytes int64) (domain.Dataplane, int64, error) {
	all, err := s.dataplanes(ctx, ws)
	if err != nil {
		return domain.Dataplane{}, 0, err
	}
	var ids []string
	for _, d := range all {
		if s.d.Roles.Has(d, api.RoleMCP) {
			ids = append(ids, d.ID)
		}
	}
	connected, err := s.d.Links.Connected(ctx, ids)
	if err != nil {
		return domain.Dataplane{}, 0, fmt.Errorf("read data plane connections: %w", err)
	}
	var up []string
	for _, id := range ids {
		if connected[id] {
			up = append(up, id)
		}
	}
	if len(up) == 0 {
		return domain.Dataplane{}, 0, fmt.Errorf("%w: none of the workspace's machines that run MCP servers is connected", api.ErrNoMachine)
	}
	allowed, err := authz.AllowedOf(ctx, s.d.Graph, workspaceSubject(ws.ID()), authz.RelWorkspace, authz.TypeDataplane, up)
	if err != nil {
		return domain.Dataplane{}, 0, err
	}
	bound := make(map[string]bool, len(allowed))
	for _, id := range allowed {
		bound[id] = true
	}
	var best, most *domain.Dataplane
	var bestNeed, mostNeed int64
	unreported := 0
	for i := range all {
		d := &all[i]
		if !bound[d.ID] {
			continue
		}
		if d.Capacity == nil {
			unreported++
			continue
		}
		need := memoryBytes
		if need <= 0 {
			need = d.Capacity.DefaultMemoryBytes
		}
		if most == nil || d.Capacity.MemoryAvailableBytes > most.Capacity.MemoryAvailableBytes {
			most, mostNeed = d, need
		}
		if d.Capacity.MemoryAvailableBytes >= need && (best == nil || d.Capacity.MemoryAvailableBytes > best.Capacity.MemoryAvailableBytes) {
			best, bestNeed = d, need
		}
	}
	switch {
	case best != nil:
		return *best, bestNeed, nil
	case most != nil:
		return domain.Dataplane{}, 0, fmt.Errorf("%w: no connected machine has %s free; the most is %s, on %s", api.ErrNoMachine,
			gibibytes(mostNeed), gibibytes(most.Capacity.MemoryAvailableBytes), most.Name)
	case unreported > 0:
		return domain.Dataplane{}, 0, fmt.Errorf("%w: the connected machines report no memory; update them to this version", api.ErrNoMachine)
	}
	return domain.Dataplane{}, 0, fmt.Errorf("%w: the graph binds none of the connected machines to the workspace", api.ErrNoMachine)
}

func gibibytes(b int64) string { return fmt.Sprintf("%.1f GiB", float64(b)/(1<<30)) }
