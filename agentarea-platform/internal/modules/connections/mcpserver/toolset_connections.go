package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	connectionsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
)

type connectionIDArgs struct {
	ConnectionID string `json:"connection_id"`
}

// jsonArg is one *_json argument: the document key it fills and its text.
type jsonArg struct {
	key, arg, text string
}

// toolDocumentOf is fields plus every non-empty *_json argument decoded
// (json.loads), as one document.
func toolDocumentOf(fields map[string]any, args ...jsonArg) (json.RawMessage, error) {
	for _, a := range args {
		if a.text == "" {
			continue
		}
		if !json.Valid([]byte(a.text)) {
			var v any
			err := json.Unmarshal([]byte(a.text), &v)
			return nil, fmt.Errorf("%s is not JSON: %w", a.arg, err)
		}
		fields[a.key] = json.RawMessage(a.text)
	}
	return json.Marshal(fields)
}

func connectionNotFound(err error) error {
	if errors.Is(err, connectionsapi.ErrNotFound) {
		return &toolError{"Connection not found"}
	}
	return err
}

// connectionWriteArgs are a connections_create or connections_update call's
// arguments: the connection's own fields, and its kind's as JSON text.
type connectionWriteArgs struct {
	ConnectionID string  `json:"connection_id"`
	Kind         string  `json:"kind"`
	Name         *string `json:"name"`
	Description  *string `json:"description"`
	CostJSON     string  `json:"cost_json"`
	MCPJSON      string  `json:"mcp_json"`
	OpenAPIJSON  string  `json:"openapi_json"`
}

// document is the /connections body the arguments describe.
func (in connectionWriteArgs) document() (json.RawMessage, error) {
	fields := map[string]any{}
	if in.Kind != "" {
		fields["kind"] = in.Kind
	}
	for k, v := range map[string]*string{"name": in.Name, "description": in.Description} {
		if v != nil {
			fields[k] = *v
		}
	}
	return toolDocumentOf(fields,
		jsonArg{"cost", "cost_json", in.CostJSON},
		jsonArg{"mcp", "mcp_json", in.MCPJSON},
		jsonArg{"openapi", "openapi_json", in.OpenAPIJSON})
}

// connectionTools is the connections toolset (ADR-0071): MCP servers and API
// connections as one kind of thing, each answered as /connections shows it.
func connectionTools(p connectionsapi.PlatformConnectionTools) map[string]toolDef {
	return map[string]toolDef{
		"list": {title: "List connections", effect: effectRead, call: func(ctx context.Context, c authn.Caller, args json.RawMessage) (any, error) {
			in, err := decodeArgs[struct {
				Kind   string `json:"kind"`
				Limit  *int   `json:"limit"`
				Offset int    `json:"offset"`
			}](args)
			if err != nil {
				return nil, err
			}
			limit := 100
			if in.Limit != nil {
				limit = *in.Limit
			}
			items, total, err := p.List(ctx, c, in.Kind, max(1, min(limit, maxListed)), min(max(in.Offset, 0), httpx.MaxOffset))
			if err != nil {
				return nil, err
			}
			return map[string]any{"items": items, "total": total}, nil
		}},
		"get": {title: "Get connection", effect: effectRead, call: func(ctx context.Context, c authn.Caller, args json.RawMessage) (any, error) {
			in, err := decodeArgs[connectionIDArgs](args)
			if err != nil {
				return nil, err
			}
			out, err := p.Get(ctx, c, in.ConnectionID)
			if err != nil {
				return nil, connectionNotFound(err)
			}
			return out, nil
		}},
		"create": {title: "Create connection", effect: effectWrite, openWorld: true, call: func(ctx context.Context, c authn.Caller, args json.RawMessage) (any, error) {
			in, err := decodeArgs[connectionWriteArgs](args)
			if err != nil {
				return nil, err
			}
			doc, err := in.document()
			if err != nil {
				return nil, err
			}
			return p.Create(ctx, c, doc)
		}},
		"update": {title: "Update connection", effect: effectWrite, idempotent: true, call: func(ctx context.Context, c authn.Caller, args json.RawMessage) (any, error) {
			in, err := decodeArgs[connectionWriteArgs](args)
			if err != nil {
				return nil, err
			}
			if in.Kind != "" {
				return nil, &toolError{"A connection's kind cannot change; connections_update takes no kind."}
			}
			doc, err := in.document()
			if err != nil {
				return nil, err
			}
			out, err := p.Update(ctx, c, in.ConnectionID, doc)
			if err != nil {
				return nil, connectionNotFound(err)
			}
			return out, nil
		}},
		"delete": {title: "Delete connection", effect: effectDestructive, idempotent: true, call: func(ctx context.Context, c authn.Caller, args json.RawMessage) (any, error) {
			in, err := decodeArgs[connectionIDArgs](args)
			if err != nil {
				return nil, err
			}
			if err := p.Delete(ctx, c, in.ConnectionID); err != nil {
				return nil, connectionNotFound(err)
			}
			return map[string]any{"deleted": true}, nil
		}},
		"discover_tools": {title: "Discover connection tools", effect: effectWrite, idempotent: true, openWorld: true, call: func(ctx context.Context, c authn.Caller, args json.RawMessage) (any, error) {
			in, err := decodeArgs[connectionIDArgs](args)
			if err != nil {
				return nil, err
			}
			raw, action, err := p.DiscoverTools(ctx, c, in.ConnectionID)
			if err != nil {
				return nil, connectionNotFound(err)
			}
			out := map[string]any{}
			if err := json.Unmarshal(raw, &out); err != nil {
				return nil, err
			}
			if action != nil {
				out["action_required"] = connectActionJSON(action)
			}
			return out, nil
		}},
	}
}
