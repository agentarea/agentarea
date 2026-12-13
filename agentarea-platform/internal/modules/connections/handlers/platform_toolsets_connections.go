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
)

// ConnectionsToolset is api.PlatformConnectionTools over the connections
// service: the /connections routes as tools, answering as they do.
type ConnectionsToolset struct{ Svc *service.Service }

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
