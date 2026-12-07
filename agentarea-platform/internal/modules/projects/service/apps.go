package service

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	connectionsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/domain"
)

// An app is an MCP instance linked to a folder. Linking does not share it:
// its manager shares it into the folder (resource#shared_in), and then
// whoever holds an app role on the folder may open it (ADR-0066).

var errNoApps = errors.New("projects: no apps port to read MCP instances through")

func errAppNotFound() error { return &domain.NotFoundError{Label: "App"} }

// appAccess is what subject may do with each of ids, in one round trip.
func (s *Service) appAccess(ctx context.Context, subject string, ids []string) ([]string, error) {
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
	out := make([]string, len(ids))
	for i := range ids {
		switch {
		case answers[2*i]:
			out[i] = domain.AppFull
		case answers[2*i+1]:
			out[i] = domain.AppReadOnly
		default:
			out[i] = domain.AppNone
		}
	}
	return out, nil
}

// WithAppAccess sets on each MCP instance linked to p whether it is shared
// into p and what the caller may do with it.
func (s *Service) WithAppAccess(ctx context.Context, c authn.Caller, p *domain.Project) error {
	if len(p.MCPInstances) == 0 {
		return nil
	}
	shared, err := authz.SharedIntoFolder(ctx, s.d.Graph, p.ID)
	if err != nil {
		return err
	}
	ids := make([]string, len(p.MCPInstances))
	for i, r := range p.MCPInstances {
		ids[i] = r.ID
	}
	access, err := s.appAccess(ctx, c.GraphSubject(), ids)
	if err != nil {
		return err
	}
	for i := range p.MCPInstances {
		p.MCPInstances[i].App = &domain.AppAccess{Shared: shared[ids[i]], Access: access[i]}
	}
	return nil
}

// linked reports whether the folder links the MCP instance.
func (s *Service) linked(ctx context.Context, c authn.Caller, projectID, instanceID uuid.UUID) (bool, error) {
	var ok bool
	err := s.read(ctx, c.Workspace, func(sess db.Session) error {
		links, err := s.d.Store.Links(ctx, sess, []uuid.UUID{projectID})
		if err != nil {
			return err
		}
		l := links[projectID.String()]
		ok = l != nil && slices.Contains(l.MCPInstances, instanceID.String())
		return nil
	})
	return ok, err
}

// ShareApp shares an MCP instance linked to the folder into it, or takes the
// share back. The caller manages the folder and the instance; a personal
// connection is shared only by whoever added it, a workspace admin included.
func (s *Service) ShareApp(ctx context.Context, c authn.Caller, projectID, instanceID uuid.UUID, shared bool) error {
	if err := s.Authorize(ctx, c, projectID, false); err != nil {
		return err
	}
	subject := c.GraphSubject()
	manages, err := s.d.Graph.Check(ctx, subject, authz.CanManage, authz.TypeProject, projectID.String())
	if err != nil {
		return err
	}
	if !manages {
		return domain.ErrCannotManageFolder
	}
	id := instanceID.String()
	exists, err := s.d.Connections.MCPInstanceExists(ctx, c.Workspace, id)
	if err != nil {
		return err
	}
	if !exists {
		return &domain.NotFoundError{Label: domain.LinkMCPInstance.Label()}
	}
	personal, err := authz.PersonalConnectionIDs(ctx, s.d.Graph, []string{id})
	if err != nil {
		return err
	}
	var may bool
	if _, ok := personal[id]; ok {
		may, err = authz.IsConnectionOwner(ctx, s.d.Graph, subject, id)
	} else {
		may, err = s.d.Graph.Check(ctx, subject, authz.CanManage, authz.TypeResource, id)
	}
	if err != nil {
		return err
	}
	if !may {
		return domain.ErrCannotShareApp
	}
	if !shared {
		return authz.UnshareFromFolder(ctx, s.d.Graph, id, projectID.String())
	}
	ok, err := s.linked(ctx, c, projectID, instanceID)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrAppNotLinked
	}
	return authz.ShareIntoFolder(ctx, s.d.Graph, id, projectID.String())
}

// FolderApp is an MCP instance linked to the folder as its app page renders
// it, and what the caller may do with it. The caller reads the folder and
// holds connections.get on the instance; a folder guest holds it through an
// app role once the instance is shared into a folder. Anything else is not found.
func (s *Service) FolderApp(ctx context.Context, c authn.Caller, projectID, instanceID uuid.UUID) (connectionsapi.App, string, error) {
	if s.d.Apps == nil {
		return connectionsapi.App{}, "", errNoApps
	}
	if err := s.Authorize(ctx, c, projectID, false); err != nil {
		return connectionsapi.App{}, "", err
	}
	ok, err := s.linked(ctx, c, projectID, instanceID)
	if err != nil {
		return connectionsapi.App{}, "", err
	}
	if !ok {
		return connectionsapi.App{}, "", errAppNotFound()
	}
	id := instanceID.String()
	subject := c.GraphSubject()
	visible, err := s.d.Graph.Check(ctx, subject, authz.ConnectionsGet, authz.TypeResource, id)
	if err != nil {
		return connectionsapi.App{}, "", err
	}
	if !visible {
		return connectionsapi.App{}, "", errAppNotFound()
	}
	access, err := s.appAccess(ctx, subject, []string{id})
	if err != nil {
		return connectionsapi.App{}, "", err
	}
	app, found, err := s.d.Apps.App(ctx, c.Workspace, id)
	if err != nil {
		return connectionsapi.App{}, "", err
	}
	if !found {
		return connectionsapi.App{}, "", errAppNotFound()
	}
	return app, access[0], nil
}
