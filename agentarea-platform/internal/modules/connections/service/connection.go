package service

import (
	"context"
	"errors"
	"math"
	"slices"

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
	// Account is the upstream account its sign-in signed in as, "" when
	// none was read or it does not sign in.
	Account string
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

// ErrCannotEditConnection refuses a change to an API connection the caller
// may only view (403); errCannotEditMCP is the same refusal for an MCP server.
// A refusal names the kind as the person knows it.
var ErrCannotEditConnection = &domain.Forbidden{Msg: "You can view this API connection but not change it. " +
	"Ask its creator or a manager of its folder for edit access."}

var errCannotEditMCP = &domain.Forbidden{Msg: "You can view this MCP server but not change it. " +
	"Ask its creator or a manager of its folder for edit access."}

// ErrPlatformConnection refuses a change to an API connection the platform
// manages: no one in a workspace may make it (403); errPlatformMCP is the
// same refusal for an MCP server.
var ErrPlatformConnection = &domain.Forbidden{Msg: "This API connection is provided by the platform; " +
	"no one in this workspace can change it."}

var errPlatformMCP = &domain.Forbidden{Msg: "This MCP server is provided by the platform; " +
	"no one in this workspace can change it."}

// editRefusal is why a change to a connection of kind is refused: the
// platform manages it, or the caller may only view it.
func editRefusal(kind string, managed bool) error {
	switch {
	case managed && kind == api.KindMCP:
		return errPlatformMCP
	case managed:
		return ErrPlatformConnection
	case kind == api.KindMCP:
		return errCannotEditMCP
	default:
		return ErrCannotEditConnection
	}
}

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
		return "", errConnectionNotFound
	}
	return kind, nil
}

// Items is one page of the connections of either kind the caller may read,
// kind "" for both, and how many there are. Rows are selected in the DB and
// each is asked of the graph in one batch (ADR-0070); a connection the
// platform manages has no tuples and is readable by every workspace, as an
// agent may use it. Only the page's rows are made views, and their rights
// asked in one more batch. MCP servers come first, each kind in its own list
// order.
func (s *Service) Items(ctx context.Context, c authn.Caller, kind string, limit, offset int) ([]Item, int, error) {
	var insts []domain.Instance
	var members map[string]domain.Instance
	var conns []domain.Connection
	if kind == "" || kind == api.KindMCP {
		var err error
		if insts, members, err = s.listInstances(ctx, c); err != nil {
			return nil, 0, err
		}
	}
	if kind == "" || kind == api.KindOpenAPI {
		err := s.read(ctx, c, func(sess db.Session) (err error) {
			conns, err = s.d.Connections.List(ctx, sess, ConnectionFilter{}, math.MaxInt32, 0)
			return err
		})
		if err != nil {
			return nil, 0, err
		}
	}
	var asked []string
	for _, r := range insts {
		if !r.PlatformManaged() {
			asked = append(asked, r.ID)
		}
	}
	for _, r := range conns {
		if !r.PlatformManaged() {
			asked = append(asked, r.ID)
		}
	}
	readable, err := s.readableIDs(ctx, c, asked)
	if err != nil {
		return nil, 0, err
	}
	insts = slices.DeleteFunc(insts, func(r domain.Instance) bool { return !r.PlatformManaged() && !readable[r.ID] })
	conns = slices.DeleteFunc(conns, func(r domain.Connection) bool { return !r.PlatformManaged() && !readable[r.ID] })
	total := len(insts) + len(conns)
	// to is counted from from, so an offset near the int bound cannot overflow.
	from := min(offset, total)
	to := from + min(limit, total-from)
	pageInsts := insts[min(from, len(insts)):min(to, len(insts))]
	pageConns := conns[max(from-len(insts), 0):max(to-len(insts), 0)]
	items := make([]Item, 0, to-from)
	iv, err := s.instanceViews(ctx, c, pageInsts, members)
	if err != nil {
		return nil, 0, err
	}
	for i := range iv {
		items = append(items, Item{Kind: api.KindMCP, Instance: &iv[i]})
	}
	cv, err := s.views(ctx, c, pageConns)
	if err != nil {
		return nil, 0, err
	}
	for i := range cv {
		items = append(items, Item{Kind: api.KindOpenAPI, API: &cv[i]})
	}
	if err := s.withRights(ctx, c, items); err != nil {
		return nil, 0, err
	}
	return items, total, s.withAccounts(ctx, c, items)
}

// Item is the connection id of either kind, when the caller may read it; one
// it may not read is not found.
func (s *Service) Item(ctx context.Context, c authn.Caller, id uuid.UUID) (Item, error) {
	it, err := s.readableItem(ctx, c, id)
	if err != nil {
		return Item{}, err
	}
	items := []Item{it}
	if err := s.withRights(ctx, c, items); err != nil {
		return Item{}, err
	}
	if err := s.withAccounts(ctx, c, items); err != nil {
		return Item{}, err
	}
	return items[0], nil
}

// readableItem is the connection id when the caller may read it, else "not
// found", as a folder app the caller cannot see is. A connection the platform
// manages is readable by every workspace.
func (s *Service) readableItem(ctx context.Context, c authn.Caller, id uuid.UUID) (Item, error) {
	it, err := s.itemOf(ctx, c, id)
	if err != nil || it.platformManaged() {
		return it, err
	}
	err = s.Require(ctx, c, "view", "connection", id.String())
	if errors.Is(err, authz.ErrDenied) {
		return Item{}, errConnectionNotFound
	}
	return it, err
}

var errConnectionNotFound = &domain.NotFound{Msg: "Connection not found"}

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

// UpdateItem changes the connection id by its kind's patch. One the caller
// may not read is not found; one it may read but not edit is refused with
// what is missing (RequireConnectionEdit).
func (s *Service) UpdateItem(ctx context.Context, c authn.Caller, id uuid.UUID, mcp InstancePatchIn, openapi ConnectionPatch) (Item, error) {
	it, err := s.readableItem(ctx, c, id)
	if err != nil {
		return Item{}, err
	}
	if err := s.RequireConnectionEdit(ctx, c, id); err != nil {
		return Item{}, err
	}
	if err := s.checkRename(ctx, c, it, mcp, openapi); err != nil {
		return Item{}, err
	}
	if it.Kind == api.KindMCP {
		_, err = s.UpdateInstance(ctx, c, id, mcp)
	} else {
		_, err = s.UpdateConnection(ctx, c, id, openapi)
	}
	if err != nil {
		return Item{}, err
	}
	return s.Item(ctx, c, id)
}

// DeleteItem deletes the connection id of either kind. One the caller may not
// read is not found; the caller must be able to manage it.
func (s *Service) DeleteItem(ctx context.Context, c authn.Caller, id uuid.UUID) error {
	it, err := s.readableItem(ctx, c, id)
	if err != nil {
		return err
	}
	if it.platformManaged() {
		return editRefusal(it.Kind, true)
	}
	if err := s.Require(ctx, c, "delete", "connection", id.String()); err != nil {
		return err
	}
	if it.Kind == api.KindMCP {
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
	return editRefusal(it.Kind, it.platformManaged())
}

// readableIDs is which of ids the caller may read: every row asked about
// itself in one batch check.
func (s *Service) readableIDs(ctx context.Context, c authn.Caller, ids []string) (map[string]bool, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	bc, ok := s.d.Graph.(authz.BatchChecker)
	if !ok {
		return nil, errNoGraphBatch
	}
	allowed, err := authz.ReadableOf(ctx, bc, c.GraphSubject(), ids)
	if err != nil {
		return nil, err
	}
	keep := make(map[string]bool, len(allowed))
	for _, id := range allowed {
		keep[id] = true
	}
	return keep, nil
}

// authConfigID is the item's auth config, "" without one.
func (i Item) authConfigID() string {
	var id *string
	if i.Instance != nil {
		id = i.Instance.Instance.AuthConfigID
	} else if i.API != nil {
		id = i.API.Connection.AuthConfigID
	}
	if id == nil {
		return ""
	}
	return *id
}

// withAccounts sets each item's Account from its auth config, every config
// of the workspace read in one query. A platform row's config lives in no
// workspace, so it shows none.
func (s *Service) withAccounts(ctx context.Context, c authn.Caller, items []Item) error {
	if !slices.ContainsFunc(items, func(it Item) bool { return it.authConfigID() != "" }) {
		return nil
	}
	var configs []domain.AuthConfig
	if err := s.read(ctx, c, func(sess db.Session) (err error) {
		configs, err = s.d.Auth.List(ctx, sess)
		return err
	}); err != nil {
		return err
	}
	accounts := make(map[string]string, len(configs))
	for _, a := range configs {
		accounts[a.ID] = AccountOf(a)
	}
	for i := range items {
		items[i].Account = accounts[items[i].authConfigID()]
	}
	return nil
}

// withRights sets each item's Rights: every row asked about itself in one
// batch check. A platform-managed row is never asked.
func (s *Service) withRights(ctx context.Context, c authn.Caller, items []Item) error {
	var asked []string
	for _, it := range items {
		if it.Instance != nil && !it.platformManaged() {
			asked = append(asked, it.ID())
		}
	}
	rights, err := s.rightsOf(ctx, c, asked)
	if err != nil {
		return err
	}
	for i, it := range items {
		if it.API != nil {
			items[i].Rights = it.API.Rights
			continue
		}
		items[i].Rights = rights[it.ID()]
	}
	return nil
}

// rightsOf is the caller's Rights on each connection of ids, every one asked
// about itself in one batch check. A caller leaves out the rows the platform
// manages: no workspace may change them, so their Rights stay empty.
func (s *Service) rightsOf(ctx context.Context, c authn.Caller, ids []string) (map[string]Rights, error) {
	out := make(map[string]Rights, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	subject := c.GraphSubject()
	checks := make([]authz.CheckItem, 0, 2*len(ids))
	for _, id := range ids {
		checks = append(checks,
			authz.CheckItem{Subject: subject, Relation: authz.CanWrite, ObjectType: authz.TypeResource, ObjectID: id},
			authz.CheckItem{Subject: subject, Relation: authz.CanManage, ObjectType: authz.TypeResource, ObjectID: id})
	}
	bc, ok := s.d.Graph.(authz.BatchChecker)
	if !ok {
		return nil, errNoGraphBatch
	}
	answers, err := bc.BatchCheck(ctx, checks)
	if err != nil {
		return nil, err
	}
	for n, id := range ids {
		out[id] = Rights{CanEdit: answers[2*n], CanManage: answers[2*n+1]}
	}
	return out, nil
}

func (i Item) platformManaged() bool {
	if i.Instance != nil {
		return i.Instance.Instance.PlatformManaged()
	}
	return i.API.Connection.PlatformManaged()
}
