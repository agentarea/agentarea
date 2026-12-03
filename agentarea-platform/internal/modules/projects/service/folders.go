package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/api"
)

// Folders is api.Folders over the service.
type Folders struct{ S *Service }

var _ api.Folders = Folders{}

func (f Folders) Named(ctx context.Context, ws scope.Workspace, ids []string) (map[string]api.Folder, error) {
	out := map[string]api.Folder{}
	err := f.S.read(ctx, ws, func(sess db.Session) error {
		for _, id := range ids {
			u, err := uuid.Parse(id)
			if err != nil {
				continue
			}
			n, ok, err := f.S.d.Store.Node(ctx, sess, u)
			if err != nil {
				return err
			}
			if ok {
				out[u.String()] = api.Folder{ID: u.String(), Name: n.Name, ParentID: n.ParentProjectID}
			}
		}
		return nil
	})
	return out, err
}

func (f Folders) Ancestors(ctx context.Context, ws scope.Workspace, id string) ([]api.Folder, error) {
	var out []api.Folder
	err := f.S.read(ctx, ws, func(sess db.Session) error {
		seen := map[string]bool{}
		cur := id
		for {
			u, err := uuid.Parse(cur)
			if err != nil || seen[u.String()] {
				return nil
			}
			seen[u.String()] = true
			n, ok, err := f.S.d.Store.Node(ctx, sess, u)
			if err != nil || !ok || n.ParentProjectID == nil {
				return err
			}
			p, ok, err := f.S.d.Store.Node(ctx, sess, uuid.MustParse(*n.ParentProjectID))
			if err != nil || !ok {
				return err
			}
			out = append(out, api.Folder{ID: *n.ParentProjectID, Name: p.Name, ParentID: p.ParentProjectID})
			cur = *n.ParentProjectID
		}
	})
	return out, err
}
