package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	ksecrets "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/secrets"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

// ConnectionView is a connection with who may call through it, and what
// the caller may do with it.
type ConnectionView struct {
	Connection domain.Connection
	Sharing    domain.Sharing
	Rights
}

// Rights are what the caller may do with a connection, asked of the graph in
// this request: CanEdit is the edit routes' relation (can_write), CanManage
// the delete route's (can_manage). Neither is ever true for a connection
// the platform manages.
type Rights struct {
	CanEdit, CanManage bool
}

// ErrCannotEditConnection refuses a change to a connection the caller may
// only view (403).
var ErrCannotEditConnection = &domain.Forbidden{Msg: "You can view this API connection but not change it. " +
	"Ask its creator or a manager of its folder for edit access."}

// ErrPlatformConnection refuses a change to a connection the platform
// manages: no one in a workspace may make it (403).
var ErrPlatformConnection = &domain.Forbidden{Msg: "This API connection is provided by the platform; " +
	"no one in this workspace can change it."}

// actor is the catalog's view of the caller.
func actor(c authn.Caller) ksecrets.Actor {
	return ksecrets.Actor{UserID: c.UserID, GraphSubject: c.GraphSubject()}
}

// ListConnections is one page of the connections the workspace sees.
func (s *Service) ListConnections(ctx context.Context, c authn.Caller, f ConnectionFilter, limit, offset int32) ([]ConnectionView, error) {
	var rows []domain.Connection
	err := s.read(ctx, c, func(sess db.Session) (err error) {
		rows, err = s.d.Connections.List(ctx, sess, f, limit, offset)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.views(ctx, c, rows)
}

// GetConnection is the connection id the workspace sees.
func (s *Service) GetConnection(ctx context.Context, c authn.Caller, id uuid.UUID) (ConnectionView, error) {
	var conn domain.Connection
	err := s.read(ctx, c, func(sess db.Session) error {
		got, ok, err := s.d.Connections.Get(ctx, sess, id)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrConnectionNotFound()
		}
		conn = got
		return nil
	})
	if err != nil {
		return ConnectionView{}, err
	}
	v, err := s.views(ctx, c, []domain.Connection{conn})
	if err != nil {
		return ConnectionView{}, err
	}
	return v[0], nil
}

// views attaches the sharing of each connection (sharing_of, one graph
// read per row in parallel): personal when the graph marks it so, and
// owned when the caller added it; and the caller's Rights on it.
func (s *Service) views(ctx context.Context, c authn.Caller, rows []domain.Connection) ([]ConnectionView, error) {
	ids := make([]string, len(rows))
	createdBy := make(map[string]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
		createdBy[r.ID] = r.CreatedBy
	}
	sharing, err := s.SharingOf(ctx, c, ids, createdBy)
	if err != nil {
		return nil, err
	}
	rights, err := s.rights(ctx, c, rows)
	if err != nil {
		return nil, err
	}
	out := make([]ConnectionView, 0, len(rows))
	for _, r := range rows {
		out = append(out, ConnectionView{Connection: r, Sharing: sharing[r.ID], Rights: rights[r.ID]})
	}
	return out, nil
}

// rights are the caller's Rights on each of rows: every row asked about
// itself in one batch check. A platform-managed row is never asked: no
// workspace may change it.
func (s *Service) rights(ctx context.Context, c authn.Caller, rows []domain.Connection) (map[string]Rights, error) {
	out := make(map[string]Rights, len(rows))
	subject := c.GraphSubject()
	var asked []string
	var items []authz.CheckItem
	for _, r := range rows {
		if r.PlatformManaged() {
			continue
		}
		asked = append(asked, r.ID)
		items = append(items,
			authz.CheckItem{Subject: subject, Relation: authz.CanWrite, ObjectType: authz.TypeResource, ObjectID: r.ID},
			authz.CheckItem{Subject: subject, Relation: authz.CanManage, ObjectType: authz.TypeResource, ObjectID: r.ID})
	}
	if len(items) == 0 {
		return out, nil
	}
	bc, ok := s.d.Graph.(authz.BatchChecker)
	if !ok {
		return nil, errNoGraphBatch
	}
	answers, err := bc.BatchCheck(ctx, items)
	if err != nil {
		return nil, err
	}
	for i, id := range asked {
		out[id] = Rights{CanEdit: answers[2*i], CanManage: answers[2*i+1]}
	}
	return out, nil
}

// RequireConnectionEdit is the edit check of a connection's writes: a
// refusal says what is missing and who can grant it.
func (s *Service) RequireConnectionEdit(ctx context.Context, c authn.Caller, id uuid.UUID) error {
	err := s.Require(ctx, c, "edit", "openapi_connection", id.String())
	if !errors.Is(err, authz.ErrDenied) {
		return err
	}
	var managed bool
	if err := s.read(ctx, c, func(sess db.Session) error {
		conn, ok, err := s.d.Connections.Get(ctx, sess, id)
		managed = ok && conn.PlatformManaged()
		return err
	}); err != nil {
		return err
	}
	if managed {
		return ErrPlatformConnection
	}
	return ErrCannotEditConnection
}

// DeleteConnection deletes a connection the workspace owns, its header, query
// and URL-variable secrets and the auth configs minted for it. A row the
// workspace does not own (the platform's) is 404 before any secret is touched.
func (s *Service) DeleteConnection(ctx context.Context, c authn.Caller, id uuid.UUID) error {
	var conn domain.Connection
	var owned []domain.AuthConfig
	err := s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		got, ok, err := s.d.Connections.Get(ctx, sess, id)
		if err != nil {
			return err
		}
		if !ok || (got.ManagedBy != nil && *got.ManagedBy == domain.ManagedByPlatform) {
			return domain.ErrConnectionNotFound()
		}
		conn = got
		owned, err = s.d.Auth.OwnedByConnection(ctx, sess, id)
		if err != nil {
			return err
		}
		m := s.d.Secrets.Manager(sess, c.UserID)
		for _, name := range conn.SecretNames() {
			if _, err := m.Delete(ctx, name); err != nil {
				return err
			}
		}
		for _, a := range owned {
			if a.SecretKey != nil {
				if _, err := m.Delete(ctx, *a.SecretKey); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, a := range owned {
		if err := s.d.Catalog(c.Workspace, actor(c)).ClearReferences(ctx, "mcp_auth_config", a.ID); err != nil {
			return err
		}
	}
	return s.d.DB.Write(ctx, c.Workspace, func(ctx context.Context, sess db.Session) error {
		ok, err := s.d.Connections.Delete(ctx, sess, id)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrConnectionNotFound()
		}
		return nil
	})
}
