package handlers

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
)

// ConnectionsToolset is api.PlatformConnectionTools over the connections
// service: the /connections routes as tools, answering as they do.
type ConnectionsToolset struct {
	Svc   *service.Service
	Slugs identityapi.WorkspaceSlugs
}

var _ api.PlatformConnectionTools = ConnectionsToolset{}

func itemRaw(it service.Item) (json.RawMessage, error) { return json.Marshal(itemJSON(it)) }

func connectionID(id string) (uuid.UUID, error) {
	u, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, errors.New("connection_id must be a UUID")
	}
	return u, nil
}

func (t ConnectionsToolset) List(ctx context.Context, c authn.Caller, kind string, limit, offset int) ([]json.RawMessage, int, error) {
	if kind != "" && kind != api.KindMCP && kind != api.KindOpenAPI {
		return nil, 0, errors.New("kind must be 'mcp' or 'openapi'")
	}
	items, total, err := t.Svc.Items(ctx, c, kind, limit, min(max(offset, 0), httpx.MaxOffset))
	if err != nil {
		return nil, 0, err
	}
	out := make([]json.RawMessage, 0, len(items))
	for _, it := range items {
		raw, err := itemRaw(it)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, raw)
	}
	return out, total, nil
}

func (t ConnectionsToolset) Get(ctx context.Context, c authn.Caller, id string) (json.RawMessage, error) {
	u, err := connectionID(id)
	if err != nil {
		return nil, err
	}
	it, err := t.Svc.Item(ctx, c, u)
	if err != nil {
		return nil, err
	}
	return itemRaw(it)
}

func (t ConnectionsToolset) Create(ctx context.Context, c authn.Caller, doc json.RawMessage) (json.RawMessage, error) {
	v, err := wirejson.Unmarshal(doc)
	if err != nil {
		return nil, err
	}
	it, err := createFrom(ctx, t.Svc, c, v)
	if err != nil {
		return nil, err
	}
	return itemRaw(it)
}

func (t ConnectionsToolset) Update(ctx context.Context, c authn.Caller, id string, doc json.RawMessage) (json.RawMessage, error) {
	u, err := connectionID(id)
	if err != nil {
		return nil, err
	}
	v, err := wirejson.Unmarshal(doc)
	if err != nil {
		return nil, err
	}
	it, err := updateFrom(ctx, t.Svc, c, u, v)
	if err != nil {
		return nil, err
	}
	return itemRaw(it)
}

func (t ConnectionsToolset) Delete(ctx context.Context, c authn.Caller, id string) error {
	u, err := connectionID(id)
	if err != nil {
		return err
	}
	return t.Svc.DeleteItem(ctx, c, u)
}

// DiscoverTools is POST /connections/{id}/discover-tools as a tool: the
// caller must be able to edit the connection and send its credential. An MCP
// server is verified; one that waits on a sign-in or a key also gets the
// action that asks for it, probed, with its verification as stored after.
func (t ConnectionsToolset) DiscoverTools(ctx context.Context, c authn.Caller, id string) (json.RawMessage, *api.ConnectAction, error) {
	u, err := connectionID(id)
	if err != nil {
		return nil, nil, err
	}
	if err := t.Svc.RequireConnectionEdit(ctx, c, u); err != nil {
		return nil, nil, toolRefusal(err)
	}
	if err := t.Svc.RequireCredentialUse(ctx, c, "connection", u.String()); err != nil {
		return nil, nil, err
	}
	kind, err := t.Svc.ConnectionKind(ctx, c, u)
	if err != nil {
		return nil, nil, err
	}
	var out wirejson.Object
	var action *api.ConnectAction
	if kind == api.KindMCP {
		tools, verification, err := t.Svc.DiscoverInstanceTools(ctx, c.Workspace, u)
		if err != nil {
			return nil, nil, err
		}
		v, err := t.Svc.InstanceViewOf(ctx, c, u, false)
		if err != nil {
			return nil, nil, err
		}
		action, err = t.Svc.InstanceConnectAction(ctx, c, v.Instance, true, slugOf(ctx, t.Slugs, c))
		if err != nil {
			return nil, nil, err
		}
		var shown any = verification
		if action != nil {
			if v, err = t.Svc.InstanceViewOf(ctx, c, u, false); err != nil {
				return nil, nil, err
			}
			shown = shownVerification(v)
		}
		if tools == nil {
			tools = []any{}
		}
		out = wirejson.Object{{Key: "connection_id", Value: u.String()}, {Key: "tools", Value: tools}, {Key: "verification", Value: shown}}
	} else {
		d, err := t.Svc.DiscoverTools(ctx, c, u)
		if err != nil {
			return nil, nil, err
		}
		out = wirejson.Object{{Key: "connection_id", Value: d.ConnectionID}, {Key: "tools", Value: oaTools(d.Tools)}, {Key: "verification", Value: nil}}
	}
	raw, err := wirejson.Marshal(out, wirejson.Compact)
	return raw, action, err
}
