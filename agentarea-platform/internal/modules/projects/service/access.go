package service

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/domain"
)

// A caller who reads the workspace's root project reads and writes every
// folder: nothing is asked of the graph for it. One who belongs by folders
// only reaches the folders the graph says it does, and a graph that cannot
// answer fails the call.

// Authorize admits the caller to the folder: read, or write when write is
// set. A folder the caller cannot read is not found; one it reads but may not
// change is domain.ErrNotWritable.
func (s *Service) Authorize(ctx context.Context, c authn.Caller, id uuid.UUID, write bool) error {
	if c.ReadsRoot() {
		return nil
	}
	subject := c.GraphSubject()
	object := id.String()
	ok, err := s.d.Graph.Check(ctx, subject, authz.CanRead, authz.TypeProject, object)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrProjectNotFound
	}
	if !write {
		return nil
	}
	ok, err = s.d.Graph.Check(ctx, subject, authz.CanWrite, authz.TypeProject, object)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrNotWritable
	}
	return nil
}

// ListFor is List as the caller reaches it.
func (s *Service) ListFor(ctx context.Context, c authn.Caller, limit, offset int32) ([]domain.Project, error) {
	if c.ReadsRoot() {
		return s.List(ctx, c.Workspace, limit, offset)
	}
	var all []uuid.UUID
	if err := s.read(ctx, c.Workspace, func(sess db.Session) error {
		var err error
		all, err = s.d.Store.IDs(ctx, sess)
		return err
	}); err != nil {
		return nil, err
	}
	candidates := make([]string, len(all))
	for i, id := range all {
		candidates[i] = id.String()
	}
	readable, err := authz.AllowedOf(ctx, s.d.Graph, c.GraphSubject(), authz.CanRead, authz.TypeProject, candidates)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(readable))
	for _, r := range readable {
		ids = append(ids, uuid.MustParse(r))
	}
	var out []domain.Project
	err = s.read(ctx, c.Workspace, func(sess db.Session) error {
		ps, err := s.d.Store.ListByIDs(ctx, sess, ids, limit, offset)
		if err != nil {
			return err
		}
		if err := s.withLinks(ctx, sess, ps); err != nil {
			return err
		}
		out = ps
		return nil
	})
	return out, err
}

// Rights are what the caller may do with each of ps, in order. A root reader
// may write every folder and manages those it created, and every one when it
// administers the workspace; a caller by folders is asked in one round trip.
func (s *Service) Rights(ctx context.Context, c authn.Caller, ps []domain.Project) ([]domain.Rights, error) {
	out := make([]domain.Rights, len(ps))
	if c.ReadsRoot() {
		admin := slices.Contains(c.AdminWorkspaces, c.Workspace.ID()) || c.Workspace.ID() == c.UserID
		for i, p := range ps {
			out[i] = domain.Rights{CanWrite: true, CanManage: admin || p.CreatedBy == c.UserID}
		}
		return out, nil
	}
	if len(ps) == 0 {
		return out, nil
	}
	subject := c.GraphSubject()
	items := make([]authz.CheckItem, 0, 2*len(ps))
	for _, p := range ps {
		items = append(items,
			authz.CheckItem{Subject: subject, Relation: authz.CanWrite, ObjectType: authz.TypeProject, ObjectID: p.ID},
			authz.CheckItem{Subject: subject, Relation: authz.CanManage, ObjectType: authz.TypeProject, ObjectID: p.ID})
	}
	answers, err := s.d.Graph.BatchCheck(ctx, items)
	if err != nil {
		return nil, err
	}
	for i := range ps {
		out[i] = domain.Rights{CanWrite: answers[2*i], CanManage: answers[2*i+1]}
	}
	return out, nil
}
