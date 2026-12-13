package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
)

// Item is one connection of either kind as /connections shows it (ADR-0071:
// one entity): the kind's own view, and what the caller may do with it.
// Instance is set for an MCP server, API for an API connection.
type Item struct {
	Kind     string
	Instance *InstanceView
	API      *ConnectionView
	Rights
}

// ID is the connection's id.
func (i Item) ID() string {
	if i.Instance != nil {
		return i.Instance.Instance.ID
	}
	return i.API.Connection.ID
}

// Rights are what the caller may do with a connection, asked of the graph in
// this request: CanEdit is the edit routes' relation (can_write), CanManage
// the delete route's (can_manage). Neither is ever true for a connection the
// platform manages: no workspace may change it.
type Rights struct {
	CanEdit, CanManage bool
}

// ErrCannotEditConnection refuses a change to a connection the caller may
// only view (403).
var ErrCannotEditConnection = &domain.Forbidden{Msg: "You can view this connection but not change it. " +
	"Ask its creator or a manager of its folder for edit access."}

// ErrPlatformConnection refuses a change to a connection the platform
// manages: no one in a workspace may make it (403).
var ErrPlatformConnection = &domain.Forbidden{Msg: "This connection is provided by the platform; " +
	"no one in this workspace can change it."}

// errUnknownKind is a create for a kind no connection has.
var errUnknownKind = domain.Refused("kind must be 'mcp' or 'openapi'")

// ConnectionKind is the kind of the connection id the workspace sees, read
// from the connection; a NotFound when there is none.
func (s *Service) ConnectionKind(ctx context.Context, c authn.Caller, id uuid.UUID) (string, error) {
	var kind string
	err := s.read(ctx, c, func(sess db.Session) error {
		kinds, err := s.d.Instances.Kinds(ctx, sess, []uuid.UUID{id})
		kind = kinds[id]
		return err
	})
	if err != nil {
		return "", err
	}
	if kind == "" {
		return "", &domain.NotFound{Msg: "Connection not found"}
	}
	return kind, nil
}

// Items is the connections of either kind the caller may read, kind "" for
// both: each row the workspace sees is asked of the graph in one batch
// (ADR-0070), then its rights in another. MCP servers come first, each kind
// in its own list order.
func (s *Service) Items(ctx context.Context, c authn.Caller, kind string) ([]Item, error) {
	var items []Item
	if kind == "" || kind == api.KindMCP {
		views, err := s.ListInstances(ctx, c)
		if err != nil {
			return nil, err
		}
		for i := range views {
			items = append(items, Item{Kind: api.KindMCP, Instance: &views[i]})
		}
	}
	if kind == "" || kind == api.KindOpenAPI {
		views, err := s.ListConnections(ctx, c, ConnectionFilter{}, maxItems, 0)
		if err != nil {
			return nil, err
		}
		for i := range views {
			items = append(items, Item{Kind: api.KindOpenAPI, API: &views[i]})
		}
	}
	items, err := s.readable(ctx, c, items)
	if err != nil {
		return nil, err
	}
	return items, s.withRights(ctx, c, items)
}

// maxItems bounds the API connections one list reads.
const maxItems = 1000

// Item is the connection id of either kind, when the caller may read it.
func (s *Service) Item(ctx context.Context, c authn.Caller, id uuid.UUID) (Item, error) {
	kind, err := s.ConnectionKind(ctx, c, id)
	if err != nil {
		return Item{}, err
	}
	if err := s.Require(ctx, c, "view", "connection", id.String()); err != nil {
		return Item{}, err
	}
	it, err := s.itemOfKind(ctx, c, id, kind)
	if err != nil {
		return Item{}, err
	}
	items := []Item{it}
	if err := s.withRights(ctx, c, items); err != nil {
		return Item{}, err
	}
	return items[0], nil
}

// itemOf is the connection id's row, without asking the graph.
func (s *Service) itemOf(ctx context.Context, c authn.Caller, id uuid.UUID) (Item, error) {
	kind, err := s.ConnectionKind(ctx, c, id)
	if err != nil {
		return Item{}, err
	}
	return s.itemOfKind(ctx, c, id, kind)
}

func (s *Service) itemOfKind(ctx context.Context, c authn.Caller, id uuid.UUID, kind string) (Item, error) {
	var it Item
	switch kind {
	case api.KindMCP:
		v, err := s.InstanceViewOf(ctx, c, id, false)
		if err != nil {
			return Item{}, err
		}
		it = Item{Kind: kind, Instance: &v}
	default:
		v, err := s.GetConnection(ctx, c, id)
		if err != nil {
			return Item{}, err
		}
		it = Item{Kind: kind, API: &v}
	}
	return it, nil
}

// CreateItem makes a connection of the kind given, from that kind's input,
// and returns it as /connections shows it.
func (s *Service) CreateItem(ctx context.Context, c authn.Caller, kind string, mcp InstanceCreate, openapi ConnectionCreate) (Item, error) {
	var id string
	switch kind {
	case api.KindMCP:
		v, err := s.CreateInstance(ctx, c, mcp)
		if err != nil {
			return Item{}, err
		}
		id = v.Instance.ID
	case api.KindOpenAPI:
		v, err := s.CreateConnection(ctx, c, openapi, nil)
		if err != nil {
			return Item{}, err
		}
		id = v.Connection.ID
	default:
		return Item{}, errUnknownKind
	}
	return s.Item(ctx, c, uuid.MustParse(id))
}

// UpdateItem changes the connection id by its kind's patch; the caller must
// be able to edit it (RequireConnectionEdit).
func (s *Service) UpdateItem(ctx context.Context, c authn.Caller, id uuid.UUID, mcp InstancePatchIn, openapi ConnectionPatch) (Item, error) {
	kind, err := s.ConnectionKind(ctx, c, id)
	if err != nil {
		return Item{}, err
	}
	if err := s.RequireConnectionEdit(ctx, c, id); err != nil {
		return Item{}, err
	}
	if kind == api.KindMCP {
		_, err = s.UpdateInstance(ctx, c, id, mcp)
	} else {
		_, err = s.UpdateConnection(ctx, c, id, openapi)
	}
	if err != nil {
		return Item{}, err
	}
	return s.Item(ctx, c, id)
}

// DeleteItem deletes the connection id of either kind; the caller must be
// able to manage it.
func (s *Service) DeleteItem(ctx context.Context, c authn.Caller, id uuid.UUID) error {
	kind, err := s.ConnectionKind(ctx, c, id)
	if err != nil {
		return err
	}
	if err := s.Require(ctx, c, "delete", "connection", id.String()); err != nil {
		return err
	}
	if kind == api.KindMCP {
		return s.DeleteInstance(ctx, c, id)
	}
	return s.DeleteConnection(ctx, c, id)
}

// RequireConnectionEdit is the edit check of a connection of either kind: a
// refusal says what is missing and who can grant it.
func (s *Service) RequireConnectionEdit(ctx context.Context, c authn.Caller, id uuid.UUID) error {
	err := s.Require(ctx, c, "edit", "connection", id.String())
	if !errors.Is(err, authz.ErrDenied) {
		return err
	}
	it, err := s.itemOf(ctx, c, id)
	if err != nil {
		return err
	}
	if it.platformManaged() {
		return ErrPlatformConnection
	}
	return ErrCannotEditConnection
}

// readable is items without those the caller may not read: every row asked
// about itself in one batch check.
func (s *Service) readable(ctx context.Context, c authn.Caller, items []Item) ([]Item, error) {
	bc, ok := s.d.Graph.(authz.BatchChecker)
	if !ok {
		return nil, errNoGraphBatch
	}
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.ID()
	}
	allowed, err := authz.ReadableOf(ctx, bc, c.GraphSubject(), ids)
	if err != nil {
		return nil, err
	}
	keep := make(map[string]bool, len(allowed))
	for _, id := range allowed {
		keep[id] = true
	}
	out := make([]Item, 0, len(allowed))
	for _, it := range items {
		if keep[it.ID()] {
			out = append(out, it)
		}
	}
	return out, nil
}

// withRights sets each item's Rights: every row asked about itself in one
// batch check. A platform-managed row is never asked.
func (s *Service) withRights(ctx context.Context, c authn.Caller, items []Item) error {
	subject := c.GraphSubject()
	var asked []int
	var checks []authz.CheckItem
	for i, it := range items {
		if it.platformManaged() {
			continue
		}
		asked = append(asked, i)
		checks = append(checks,
			authz.CheckItem{Subject: subject, Relation: authz.CanWrite, ObjectType: authz.TypeResource, ObjectID: it.ID()},
			authz.CheckItem{Subject: subject, Relation: authz.CanManage, ObjectType: authz.TypeResource, ObjectID: it.ID()})
	}
	if len(checks) == 0 {
		return nil
	}
	bc, ok := s.d.Graph.(authz.BatchChecker)
	if !ok {
		return errNoGraphBatch
	}
	answers, err := bc.BatchCheck(ctx, checks)
	if err != nil {
		return err
	}
	for n, i := range asked {
		items[i].Rights = Rights{CanEdit: answers[2*n], CanManage: answers[2*n+1]}
	}
	return nil
}

func (i Item) platformManaged() bool {
	if i.Instance != nil {
		return i.Instance.Instance.PlatformManaged()
	}
	return i.API.Connection.PlatformManaged()
}
