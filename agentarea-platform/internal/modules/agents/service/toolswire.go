package service

import (
	"context"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
)

// The agent API still speaks the two tool types it had before a connection
// was one entity, so the webapp and the CLI keep working until they move to
// "connection" (ADR-0071 stage 2, which removes this file). An agent stores
// and runs only "connection" entries.
const (
	wireMCP     = "mcp"
	wireOpenAPI = "openapi"
)

// FromWire is a tool entry of a request with an mcp or an openapi entry
// rewritten as the connection entry it names: an API connection by its
// settings' openapi_connection_id, else by its name. Any other value is
// returned as is, for ParseTool to judge.
func FromWire(v any) any {
	o, ok := v.(wirejson.Object)
	if !ok {
		return v
	}
	tag, _ := o.Get("type")
	if tag != wireMCP && tag != wireOpenAPI {
		return v
	}
	out := make(wirejson.Object, 0, len(o))
	name, _ := o.Get("name")
	settings, _ := o.Get("settings")
	if so, isObj := settings.(wirejson.Object); isObj && tag == wireOpenAPI {
		kept := wirejson.Object{}
		for _, m := range so {
			if m.Key == "openapi_connection_id" {
				if id, isStr := m.Value.(string); isStr && id != "" {
					name = id
				}
				continue
			}
			kept = append(kept, m)
		}
		settings = kept
	}
	for _, m := range o {
		switch m.Key {
		case "type":
			m.Value = domain.ToolConnection
		case "name":
			m.Value = name
		case "settings":
			m.Value = settings
		}
		out = append(out, m)
	}
	return out
}

// WireKind is the connection kind a request's tool entry names by its
// per-kind type, "" for any other entry: FromWire drops it, and binding a
// connection name needs it.
func WireKind(v any) string {
	if o, ok := v.(wirejson.Object); ok {
		if tag, _ := o.Get("type"); tag == wireMCP || tag == wireOpenAPI {
			return tag.(string)
		}
	}
	return ""
}

// ToolWire is ToolResponse in the API's two connection types: a connection
// entry is rendered as kinds says its connection is. One kinds does not name
// (a connection since deleted, or a name never bound) is a connection entry
// marked missing, never an MCP server, whatever kind a request named it by:
// the answer to a write and a later read render it alike.
func ToolWire(t domain.Tool, kinds map[string]string) wirejson.Object {
	if t.Type != domain.ToolConnection {
		return ToolResponse(t)
	}
	switch kinds[t.Name] {
	case wireMCP:
		return mcpWire(t)
	case wireOpenAPI:
		return openAPIWire(t)
	}
	return append(ToolResponse(t), wirejson.Member{Key: "missing", Value: true})
}

func mcpWire(t domain.Tool) wirejson.Object {
	o := wirejson.Object{{Key: "name", Value: t.Name}, {Key: "type", Value: wireMCP}}
	if t.Settings == nil {
		return append(o, wirejson.Member{Key: "settings", Value: nil})
	}
	s := t.Settings
	return append(o, wirejson.Member{Key: "settings", Value: wirejson.Object{
		{Key: "requires_user_confirmation", Value: boolOrNil(s.RequiresUserConfirmation)},
		{Key: "allowed_tools", Value: permissions(s.Allowed, false)}}})
}

func openAPIWire(t domain.Tool) wirejson.Object {
	o := wirejson.Object{{Key: "name", Value: t.Name}, {Key: "type", Value: wireOpenAPI}}
	s := t.Settings
	if s == nil {
		s = &domain.Settings{}
	}
	var allowed any
	if s.Allowed != nil {
		names := make([]any, len(*s.Allowed))
		for i, p := range *s.Allowed {
			names[i] = p.ToolName
		}
		allowed = names
	}
	return append(o, wirejson.Member{Key: "settings", Value: wirejson.Object{
		{Key: "requires_user_confirmation", Value: boolOrNil(s.RequiresUserConfirmation)},
		{Key: "openapi_connection_id", Value: t.Name},
		{Key: "allowed_tools", Value: allowed},
		{Key: "load_mode", Value: strOrNil(s.LoadMode)}}})
}

// ToolKinds is the kind of each connection the tools name, of those ws sees;
// none when nothing tells connections apart.
func (s *Service) ToolKinds(ctx context.Context, ws scope.Workspace, tools ...[]domain.Tool) (map[string]string, error) {
	var ids []string
	for _, l := range tools {
		for _, t := range l {
			if t.Type == domain.ToolConnection && isUUID(t.Name) {
				ids = append(ids, t.Name)
			}
		}
	}
	if len(ids) == 0 || s.d.Attachable == nil {
		return map[string]string{}, nil
	}
	return s.d.Attachable.Kinds(ctx, ws, ids)
}
