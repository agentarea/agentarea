package service

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
)

// FolderReach is, of the connections ids names, those a caller who reaches
// the workspace by folders only may call, as ProxyAccess decides it, in one
// round trip: true for one it may call only the read-only tools of.
func (s *Service) FolderReach(ctx context.Context, c authn.Caller, ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	bc, ok := s.d.Graph.(authz.BatchChecker)
	if !ok {
		return nil, errNoGraphBatch
	}
	subject := c.GraphSubject()
	items := make([]authz.CheckItem, 0, 2*len(ids))
	for _, id := range ids {
		items = append(items,
			authz.CheckItem{Subject: subject, Relation: authz.ConnectionsToolsCall, ObjectType: authz.TypeResource, ObjectID: id},
			authz.CheckItem{Subject: subject, Relation: authz.ConnectionsToolsCallReadOnly, ObjectType: authz.TypeResource, ObjectID: id})
	}
	answers, err := bc.BatchCheck(ctx, items)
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
