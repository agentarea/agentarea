package service

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

// FolderReach is, of the connections ids names, those a caller who reaches
// the workspace by folders only may call, as ProxyAccess decides it, in one
// round trip: true for one it may call only the read-only tools of.
func (s *Service) FolderReach(ctx context.Context, c authn.Caller, ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	subject := c.GraphSubject()
	items := make([]authz.CheckItem, 0, 2*len(ids))
	for _, id := range ids {
		items = append(items,
			authz.CheckItem{Subject: subject, Relation: authz.ConnectionsToolsCall, ObjectType: authz.TypeResource, ObjectID: id},
			authz.CheckItem{Subject: subject, Relation: authz.ConnectionsToolsCallReadOnly, ObjectType: authz.TypeResource, ObjectID: id})
	}
	answers, err := s.d.Graph.BatchCheck(ctx, items)
	if err != nil {
		return nil, err
	}
	for i, id := range ids {
		switch {
		case answers[2*i]:
			out[id] = false
		case answers[2*i+1]:
			out[id] = true
		}
	}
	return out, nil
}

// Reach is which of instances and conns c may search and call: a member
// reads them through the graph (a platform-managed one always); a caller who
// reaches the workspace by folders only reaches those shared into its
// folders, true for one it may call only the read-only tools of.
func (s *Service) Reach(ctx context.Context, c authn.Caller, instances []domain.Instance, conns []domain.Connection) (map[string]bool, error) {
	if !c.ReadsRoot() {
		ids := make([]string, 0, len(instances)+len(conns))
		for _, inst := range instances {
			ids = append(ids, inst.ID)
		}
		for _, conn := range conns {
			ids = append(ids, conn.ID)
		}
		return s.FolderReach(ctx, c, ids)
	}
	ids := make([]string, 0, len(instances)+len(conns))
	for _, inst := range instances {
		ids = append(ids, inst.ID)
	}
	for _, conn := range conns {
		ids = append(ids, conn.ID)
	}
	readable, err := s.readableIDs(ctx, c, ids)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, inst := range instances {
		if readable[inst.ID] || inst.PlatformManaged() {
			out[inst.ID] = false
		}
	}
	for _, conn := range conns {
		if readable[conn.ID] || conn.PlatformManaged() {
			out[conn.ID] = false
		}
	}
	return out, nil
}
