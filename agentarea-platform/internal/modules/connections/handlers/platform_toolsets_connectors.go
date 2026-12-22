package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
)

// ConnectorToolsToolset is api.PlatformConnectorTools over the connections service.
type ConnectorToolsToolset struct {
	Svc   *service.Service
	Slugs identityapi.WorkspaceSlugs
}

var _ api.PlatformConnectorTools = ConnectorToolsToolset{}

// names is _names: the connector's id, or its name case-folded.
func names(id, name, connector string) bool {
	return connector == id || strings.EqualFold(connector, name)
}

func (t ConnectorToolsToolset) Searchable(ctx context.Context, c authn.Caller, connector *string) ([]api.Connector, error) {
	instances, err := t.Svc.AllInstances(ctx, c)
	if err != nil {
		return nil, err
	}
	conns, err := t.Svc.AllConnections(ctx, c)
	if err != nil {
		return nil, err
	}
	reach, err := t.Svc.Reach(ctx, c, instances, conns)
	if err != nil {
		return nil, err
	}
	var out []api.Connector
	for _, inst := range instances {
		readOnly, ok := reach[inst.ID]
		if !ok || !inst.Verified() || (connector != nil && !names(inst.ID, inst.Name, *connector)) {
			continue
		}
		tools := []api.ConnectorTool{}
		for _, tool := range domain.ToolMaps(inst.Tools) {
			hint := domain.ToolSafetyHint(tool)
			if !domain.ModelVisible(tool) || (readOnly && hint != "read-only") {
				continue
			}
			name, _ := tool["name"].(string)
			desc, _ := tool["description"].(string)
			ann, _ := tool["annotations"].(map[string]any)
			title, _ := ann["title"].(string)
			tools = append(tools, api.ConnectorTool{Name: name, Description: desc, Title: title, Hint: hint, InputSchema: tool["inputSchema"]})
		}
		out = append(out, api.Connector{ID: inst.ID, Name: inst.Name, Tools: tools})
	}
	for _, conn := range conns {
		readOnly, ok := reach[conn.ID]
		if !ok || conn.Status != "active" || (connector != nil && !names(conn.ID, conn.Name, *connector)) {
			continue
		}
		hints, err := t.hints(ctx, c, conn)
		if err != nil {
			return nil, err
		}
		tools := []api.ConnectorTool{}
		for _, tool := range conn.AvailableTools {
			if readOnly && hints[tool.Name] != "read-only" {
				continue
			}
			var schema any
			if tool.InputSchema != nil {
				schema = tool.InputSchema
			}
			tools = append(tools, api.ConnectorTool{Name: tool.Name, Description: tool.Description, Hint: hints[tool.Name], InputSchema: schema})
		}
		out = append(out, api.Connector{ID: conn.ID, Name: conn.Name, Tools: tools})
	}
	return out, nil
}

// guestRefusal is why a caller who reaches the workspace by folders only may
// not call tool on the connector id, nil when it may; readOnlyTool is the
// tool's own read-only hint.
func (t ConnectorToolsToolset) guestRefusal(ctx context.Context, c authn.Caller, id, tool string, readOnlyTool bool) error {
	reach, err := t.Svc.FolderReach(ctx, c, []string{id})
	if err != nil {
		return err
	}
	readOnly, ok := reach[id]
	switch {
	case !ok:
		return api.ErrNoConnector
	case readOnly && !readOnlyTool:
		return errors.New("Tool call denied: " + tool + ": you may call only the read-only tools of this connector") //nolint:staticcheck // the tool's answer
	}
	return nil
}

// hints reads the connection's stored spec for its operations' safety hints.
func (t ConnectorToolsToolset) hints(ctx context.Context, c authn.Caller, conn domain.Connection) (map[string]string, error) {
	id, err := uuid.Parse(conn.ID)
	if err != nil {
		return nil, err
	}
	full, ok, err := t.Svc.FullConnection(ctx, c, id)
	if err != nil || !ok {
		return map[string]string{}, err
	}
	return t.Svc.OperationHints(ctx, full), nil
}

func (t ConnectorToolsToolset) Call(ctx context.Context, c authn.Caller, connector, tool string, args json.RawMessage, mode api.CallMode) (api.ConnectorCall, error) {
	all, err := t.Svc.AllInstances(ctx, c)
	if err != nil {
		return api.ConnectorCall{}, err
	}
	allConns, err := t.Svc.AllConnections(ctx, c)
	if err != nil {
		return api.ConnectorCall{}, err
	}
	if !c.ReadsRoot() {
		reach, err := t.Svc.Reach(ctx, c, all, allConns)
		if err != nil {
			return api.ConnectorCall{}, err
		}
		all = slices.DeleteFunc(all, func(inst domain.Instance) bool { _, ok := reach[inst.ID]; return !ok })
		allConns = slices.DeleteFunc(allConns, func(conn domain.Connection) bool { _, ok := reach[conn.ID]; return !ok })
	}
	var instances []domain.Instance
	var conns []domain.Connection
	var ids []string
	for _, inst := range all {
		if names(inst.ID, inst.Name, connector) {
			instances = append(instances, inst)
			ids = append(ids, inst.ID)
		}
	}
	for _, conn := range allConns {
		if names(conn.ID, conn.Name, connector) {
			conns = append(conns, conn)
			ids = append(ids, conn.ID)
		}
	}
	switch {
	case len(ids) == 0:
		return api.ConnectorCall{}, api.ErrNoConnector
	case len(ids) > 1:
		return api.ConnectorCall{}, &api.AmbiguousConnectorError{IDs: ids}
	case len(conns) == 1:
		return t.callOpenAPI(ctx, c, conns[0], tool, args, mode)
	}
	return t.callInstance(ctx, c, instances[0], tool, args, mode)
}

func (t ConnectorToolsToolset) callInstance(ctx context.Context, c authn.Caller, inst domain.Instance, tool string, args json.RawMessage, mode api.CallMode) (api.ConnectorCall, error) {
	if !c.ReadsRoot() {
		if err := t.guestRefusal(ctx, c, inst.ID, tool, readOnlyTool(inst, tool)); err != nil {
			return api.ConnectorCall{}, err
		}
	} else if !inst.PlatformManaged() {
		if err := t.Svc.Require(ctx, c, "use_connection", "mcp_instance", inst.ID); err != nil {
			return api.ConnectorCall{}, toolRefusal(err)
		}
	}
	action, err := t.Svc.InstanceConnectAction(ctx, c, inst, false, slugOf(ctx, t.Slugs, c))
	if err != nil {
		return api.ConnectorCall{}, err
	}
	if action != nil {
		return api.ConnectorCall{ConnectorID: inst.ID, Connector: inst.Name, ActionRequired: action}, nil
	}
	byName := map[string]map[string]any{}
	var toolNames []string
	for _, spec := range domain.ToolMaps(inst.Tools) {
		name, _ := spec["name"].(string)
		if name == "" || !domain.ModelVisible(spec) {
			continue
		}
		if _, seen := byName[name]; !seen {
			toolNames = append(toolNames, name)
		}
		byName[name] = spec
	}
	spec, ok := byName[tool]
	if !ok {
		return api.ConnectorCall{}, &api.UnknownToolError{Connector: inst.Name, Names: toolNames}
	}
	hint := domain.ToolSafetyHint(spec)
	if err := wrongCall(inst.Name, tool, hint, mode); err != nil {
		return api.ConnectorCall{}, err
	}
	if hint == "destructive" && !mode.Confirm {
		return api.ConnectorCall{Connector: inst.Name, Tool: tool, ConfirmationRequired: true}, nil
	}
	res, err := t.Svc.CallInstanceTool(ctx, c, inst, tool, args)
	if err != nil {
		return api.ConnectorCall{}, &api.ToolCallFailedError{Connector: inst.Name, Err: err}
	}
	content, _ := res["content"].([]map[string]any)
	isError, _ := res["isError"].(bool)
	return api.ConnectorCall{ConnectorID: inst.ID, Connector: inst.Name, Tool: tool, Content: content,
		StructuredContent: res["structuredContent"], IsError: isError}, nil
}

func (t ConnectorToolsToolset) callOpenAPI(ctx context.Context, c authn.Caller, conn domain.Connection, tool string, args json.RawMessage, mode api.CallMode) (api.ConnectorCall, error) {
	if !c.ReadsRoot() {
		hints, err := t.hints(ctx, c, conn)
		if err != nil {
			return api.ConnectorCall{}, err
		}
		if err := t.guestRefusal(ctx, c, conn.ID, tool, hints[tool] == "read-only"); err != nil {
			return api.ConnectorCall{}, err
		}
	} else if !conn.PlatformManaged() {
		if err := t.Svc.Require(ctx, c, "use_connection", "openapi_connection", conn.ID); err != nil {
			return api.ConnectorCall{}, toolRefusal(err)
		}
	}
	action, err := t.Svc.ConnectionConnectAction(ctx, c, conn, slugOf(ctx, t.Slugs, c))
	if err != nil {
		return api.ConnectorCall{}, err
	}
	if action != nil {
		return api.ConnectorCall{ConnectorID: conn.ID, Connector: conn.Name, ActionRequired: action}, nil
	}
	var toolNames []string
	known := false
	for _, at := range conn.AvailableTools {
		if at.Name == "" {
			continue
		}
		toolNames = append(toolNames, at.Name)
		known = known || at.Name == tool
	}
	if !known {
		return api.ConnectorCall{}, &api.UnknownToolError{Connector: conn.Name, Names: toolNames}
	}
	hints, err := t.hints(ctx, c, conn)
	if err != nil {
		return api.ConnectorCall{}, err
	}
	if err := wrongCall(conn.Name, tool, hints[tool], mode); err != nil {
		return api.ConnectorCall{}, err
	}
	if hints[tool] == "destructive" && !mode.Confirm {
		return api.ConnectorCall{Connector: conn.Name, Tool: tool, ConfirmationRequired: true}, nil
	}
	res, err := t.Svc.CallOpenAPITool(ctx, c, conn.ID, tool, args)
	if err != nil {
		return api.ConnectorCall{}, &api.ToolCallFailedError{Connector: conn.Name, Err: err}
	}
	return api.ConnectorCall{ConnectorID: conn.ID, Connector: conn.Name, Tool: tool,
		Content: []map[string]any{{"type": "text", "text": res.Text}}, StructuredContent: res.StructuredContent, IsError: res.IsError}, nil
}

// wrongCall refuses a tool the mode does not run, by the tool's safety hint: a
// tool without one may change something.
func wrongCall(connector, tool, hint string, mode api.CallMode) error {
	if readOnly := hint == "read-only"; readOnly != mode.ReadOnly {
		return &api.WrongCallError{Connector: connector, Tool: tool, ReadOnly: readOnly}
	}
	return nil
}

// readOnlyTool reports whether the instance lists tool as read-only.
func readOnlyTool(inst domain.Instance, tool string) bool {
	for _, spec := range domain.ToolMaps(inst.Tools) {
		if name, _ := spec["name"].(string); name == tool {
			return domain.ToolSafetyHint(spec) == "read-only"
		}
	}
	return false
}
