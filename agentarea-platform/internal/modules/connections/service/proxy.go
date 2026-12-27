package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/mcpwire"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/mcpserver"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/toolname"
	governanceapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
)

func errProxyNotFound() error { return &domain.NotFound{Msg: "MCP instance not found"} }

// LocateConnection is bind_mcp_instance_workspace: the workspace of the MCP
// instance or API connection the proxy URL names, which p must reach,
// by its root or by folders (ProxyAccess then decides per connection). A
// malformed, unknown or foreign id is "MCP instance not found".
func (s *Service) LocateConnection(ctx context.Context, p authn.Principal, raw string) (uuid.UUID, string, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, "", errProxyNotFound()
	}
	q, release, err := s.d.DB.Global().Read(ctx)
	if err != nil {
		return uuid.Nil, "", err
	}
	defer release()
	owners, err := s.d.Instances.ConnectionOwners(ctx, q, id)
	if err != nil {
		return uuid.Nil, "", err
	}
	if len(owners) == 0 {
		return uuid.Nil, "", errProxyNotFound()
	}
	ws := owners[0].WorkspaceID
	if !slices.Contains(p.AccessibleWorkspaces, ws) && !slices.Contains(p.FolderWorkspaces, ws) {
		return uuid.Nil, "", errProxyNotFound()
	}
	return id, ws, nil
}

// ProxyAccess is how c may call through the connection, in one round trip:
// every tool (connections_tools_call), or only the read-only ones
// (readOnly); neither is "MCP instance not found". A folder guest reaches a
// connection only once it is shared into a folder where they hold an app role.
func (s *Service) ProxyAccess(ctx context.Context, c authn.Caller, id uuid.UUID) (readOnly bool, err error) {
	subject := c.GraphSubject()
	answers, err := s.d.Graph.BatchCheck(ctx, []authz.CheckItem{
		{Subject: subject, Relation: authz.ConnectionsToolsCall, ObjectType: authz.TypeResource, ObjectID: id.String()},
		{Subject: subject, Relation: authz.ConnectionsToolsCallReadOnly, ObjectType: authz.TypeResource, ObjectID: id.String()},
	})
	if err != nil {
		return false, err
	}
	switch {
	case answers[0]:
		return false, nil
	case answers[1]:
		return true, nil
	}
	return false, errProxyNotFound()
}

// ProxyTarget is the MCP instance the proxy serves; isOpenAPI when the id
// names an API connection of c's workspace instead.
func (s *Service) ProxyTarget(ctx context.Context, c authn.Caller, id uuid.UUID) (inst domain.Instance, isOpenAPI bool, err error) {
	err = s.read(ctx, c, func(sess db.Session) error {
		// The kind is the connection's (ADR-0071), not learnt by probing a kind's table.
		kinds, err := s.d.Instances.Kinds(ctx, sess, []uuid.UUID{id})
		if err != nil {
			return err
		}
		switch kinds[id] {
		case api.KindMCP:
			var ok bool
			inst, ok, err = s.d.Instances.Get(ctx, sess, id)
			if err == nil && !ok {
				err = errProxyNotFound()
			}
			return err
		case api.KindOpenAPI:
			isOpenAPI = true
			return nil
		}
		return errProxyNotFound()
	})
	return inst, isOpenAPI, err
}

// EnterTask is nil when c may call, through the proxy, the server the
// connection runs for a task: a person who may act on the task, while that
// server runs. A person looking on starts none, it would hold the task's
// room; start is one who asked to open something in it.
func (s *Service) EnterTask(ctx context.Context, c authn.Caller, id uuid.UUID, taskID string, start bool) error {
	if c.ActsAsAgent() {
		return &domain.Forbidden{Msg: "Only a person may use a task's MCP server beside its agent"}
	}
	rt, ok := s.d.Runtime.(RuntimeTasks)
	if s.d.TaskAccess == nil || !ok {
		return &domain.Unavailable{Msg: "This deployment does not open a task's MCP server"}
	}
	if err := s.d.TaskAccess(ctx, taskID); err != nil {
		return err
	}
	if start {
		return nil
	}
	runs, err := rt.TaskRuns(ctx, id.String(), taskID)
	if err != nil {
		return err
	}
	if !runs {
		return &ProxyRefusal{Status: http.StatusConflict, Detail: "The task's MCP server is not running"}
	}
	return nil
}

// ProxyRefusal is a proxied request refused before it reaches the upstream:
// Body set is a JSON-RPC error body (header mismatch), else Detail.
type ProxyRefusal struct {
	Status int
	Detail string
	Body   any
}

func (e *ProxyRefusal) Error() string { return e.Detail }

// eventNameBearing is the params key Mcp-Name mirrors for an MCP Events method.
func eventNameBearing(method string) string {
	switch method {
	case "events/poll", "events/stream", "events/subscribe", "events/unsubscribe":
		return "name"
	}
	return ""
}

// refusedEventMethod is a subscription only a stream's MCP Events source makes.
func refusedEventMethod(method string) bool {
	return method == "events/subscribe" || method == "events/unsubscribe"
}

// governedEventMethod is an events read judged like a tool call.
func governedEventMethod(method string) bool {
	return method == "events/list" || method == "events/poll"
}

// SingleToolCall is _single_tool_call: the tool a body calls when it is
// exactly one tools/call.
func SingleToolCall(body []byte) string {
	payload, ok := decodeJSON(body)
	if !ok {
		return ""
	}
	calls := toolCalls(payload)
	if len(calls) == 1 {
		return calls[0]
	}
	return ""
}

// ProxiedCallOutcome is what a request through the proxy says about the
// instance's last call: whether it called a tool, and why that failed.
func ProxiedCallOutcome(body []byte, status int, sendErr error) (called bool, failure string) {
	payload, ok := decodeJSON(body)
	if !ok || len(toolCalls(payload)) == 0 {
		return false, ""
	}
	switch {
	case sendErr != nil:
		return true, sendErr.Error()
	case status >= http.StatusBadRequest:
		return true, fmt.Sprintf("HTTP %d", status)
	}
	return true, ""
}

func decodeJSON(body []byte) (any, bool) {
	if len(body) == 0 {
		return nil, false
	}
	var payload any
	if json.Unmarshal(body, &payload) != nil {
		return nil, false
	}
	return payload, true
}

func messages(payload any) []map[string]any {
	list, isList := payload.([]any)
	if !isList {
		list = []any{payload}
	}
	var out []map[string]any
	for _, m := range list {
		if mm, ok := m.(map[string]any); ok {
			out = append(out, mm)
		}
	}
	return out
}

func toolCalls(payload any) []string {
	var names []string
	for _, m := range messages(payload) {
		if m["method"] != "tools/call" {
			continue
		}
		params, _ := m["params"].(map[string]any)
		if name, ok := params["name"].(string); ok && name != "" {
			names = append(names, name)
		}
	}
	return names
}

// readOnlyTools are the names of the instance's stored tools that declare
// they change nothing; a tool without the hint is taken to change data.
func readOnlyTools(inst domain.Instance) map[string]bool {
	out := map[string]bool{}
	for _, t := range domain.ToolMaps(inst.AvailableTools()) {
		if name, _ := t["name"].(string); name != "" && domain.ToolSafetyHint(t) == "read-only" {
			out[name] = true
		}
	}
	return out
}

// JudgeProxyRequest is _authorize_mcp_tool_calls: the routing headers held
// to the body, events subscriptions refused, and every tools/call (and
// events/list, events/poll) judged by c's workspace+user policy under
// mcp:<instance>:<tool>. A readOnly caller (ProxyAccess) is refused every
// tool the instance does not list as read-only; the events reads and the
// methods that call no tool (initialize, tools/list, resources/read) pass. A
// body that is not JSON passes unjudged.
func (s *Service) JudgeProxyRequest(ctx context.Context, c authn.Caller, inst domain.Instance, readOnly bool, body []byte, h http.Header) error {
	instanceID := inst.ID
	payload, ok := decodeJSON(body)
	if !ok {
		return nil
	}
	if err := headerConsistency(payload, h); err != nil {
		return err
	}
	for _, m := range messages(payload) {
		method, _ := m["method"].(string)
		if refusedEventMethod(method) {
			return &ProxyRefusal{Status: http.StatusForbidden, Detail: method + " is refused through the proxy: only a stream's MCP Events source subscribes to an MCP server's events"}
		}
	}
	type call struct {
		name     string
		readOnly bool
	}
	reads := readOnlyTools(inst)
	var judged []call
	for _, tool := range toolCalls(payload) {
		judged = append(judged, call{tool, reads[tool]})
	}
	for _, m := range messages(payload) {
		if method, _ := m["method"].(string); governedEventMethod(method) {
			judged = append(judged, call{method, true})
		}
	}
	if len(judged) == 0 {
		return nil
	}
	policy, err := s.d.Policies.Effective(ctx, c.Workspace, c.UserID)
	if err != nil {
		return err
	}
	pdp := governanceapi.CompileToolRules(&policy)
	for _, j := range judged {
		tool := j.name
		d := pdp.Decide(toolname.ToolTarget(instanceID, tool), governanceapi.ToolNames{
			Restricting: []string{tool}, NameAllows: true, CallerReadOnly: readOnly, ToolReadOnly: j.readOnly,
		})
		if !d.Allowed() {
			return &ProxyRefusal{Status: http.StatusForbidden, Detail: "Tool call denied: " + tool + ": " + d.Reason}
		}
	}
	return nil
}

func mismatch(id any, msg string) error {
	return &ProxyRefusal{Status: http.StatusBadRequest, Detail: msg, Body: map[string]any{
		"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": mcpserver.CodeHeaderMismatch, "message": msg},
	}}
}

func headerValue(h http.Header, name string) (string, bool) {
	v := h.Values(name)
	if len(v) == 0 {
		return "", false
	}
	return v[0], true
}

func pyRepr(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case string:
		return "'" + t + "'"
	}
	raw, _ := json.Marshal(v)
	return string(raw)
}

// headerConsistency is _validate_mcp_header_consistency.
func headerConsistency(payload any, h http.Header) error {
	methodHeader, hasMethod := headerValue(h, mcpserver.HeaderMethod)
	nameHeader, hasName := headerValue(h, mcpserver.HeaderName)
	if !hasMethod && !hasName {
		return nil
	}
	if _, isList := payload.([]any); isList {
		return mismatch(nil, "Header mismatch: Mcp-Method and Mcp-Name headers cannot be validated against a JSON-RPC batch body")
	}
	m, ok := payload.(map[string]any)
	if !ok {
		return mismatch(nil, "Header mismatch: routing headers require a JSON-RPC request object")
	}
	id := m["id"]
	bodyMethod := m["method"]
	if hasMethod && methodHeader != bodyMethod {
		return mismatch(id, "Header mismatch: Mcp-Method header value "+pyRepr(methodHeader)+" does not match body value "+pyRepr(bodyMethod))
	}
	if !hasName {
		return nil
	}
	key := ""
	if method, ok := bodyMethod.(string); ok {
		key, _ = mcpserver.NameBearingParam(method)
		if key == "" {
			key = eventNameBearing(method)
		}
	}
	if key == "" {
		return mismatch(id, "Header mismatch: Mcp-Name header is not defined for request method "+pyRepr(bodyMethod))
	}
	params, _ := m["params"].(map[string]any)
	bodyName := params[key]
	decoded, ok := mcpwire.DecodeHeaderValue(nameHeader)
	if !ok || decoded != bodyName {
		return mismatch(id, "Header mismatch: Mcp-Name header value "+pyRepr(nameHeader)+" does not match body value "+pyRepr(bodyName))
	}
	return nil
}
