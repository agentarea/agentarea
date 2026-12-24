package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/toolname"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

//nolint:gochecknoglobals // the embedded contract, decoded once per process
var loadCodeToolsets = sync.OnceValues(CodeToolsets)

// runTools is one resolution: what has been offered so far.
type runTools struct {
	out    api.RunToolSet
	labels map[string]string
	// selected are the API connections the run's starter selected for it.
	selected map[string]bool
}

// requireListed refuses a run whose task lists a tool its connection does not offer. A connection
// withheld from the run is told to the agent as such instead.
func (r *runTools) requireListed(tools map[string][]string) error {
	offered := map[string]bool{}
	for _, b := range r.out.Bindings {
		switch {
		case b.MCP != nil:
			offered[toolname.ToolTarget(b.MCP.InstanceID, b.MCP.RawName)] = true
		case b.OpenAPI != nil:
			offered[toolname.ToolTarget(b.OpenAPI.ConnectionID, b.OpenAPI.OperationID)] = true
		}
	}
	for _, raw := range slices.Sorted(maps.Keys(tools)) {
		id := uuid.MustParse(raw).String()
		if slices.ContainsFunc(r.out.Withheld, func(w runsapi.WithheldConnection) bool { return w.ID == id }) {
			continue
		}
		for _, t := range tools[raw] {
			if !offered[toolname.ToolTarget(id, t)] {
				return fmt.Errorf("%w: The task lists %q of connection %s, which offers no such tool", api.ErrToolsRefused, t, id)
			}
		}
	}
	return nil
}

func (r *runTools) bind(name string, def runsapi.ToolDefinition, b runsapi.ToolBinding) error {
	if prev, ok := r.out.Bindings[name]; ok {
		return fmt.Errorf("%w: two tools of the agent are offered to the model as %q (%s and %s); rename or detach one",
			api.ErrToolsRefused, name, bindingRef(prev), bindingRef(b))
	}
	r.out.Bindings[name] = b
	r.out.Tools = append(r.out.Tools, def)
	return nil
}

func bindingRef(b runsapi.ToolBinding) string {
	switch {
	case b.MCP != nil:
		return toolname.ToolTarget(b.MCP.InstanceID, b.MCP.RawName)
	case b.OpenAPI != nil:
		return toolname.ToolTarget(b.OpenAPI.ConnectionID, b.OpenAPI.OperationID)
	case b.Code != nil:
		return b.Code.Namespace + "." + b.Code.Method
	}
	return b.Source
}

// claimLabel is claim_server_label: same-named servers get an id suffix.
func (r *runTools) claimLabel(instanceID, instanceName string) string {
	label := toolname.ServerLabel(instanceName)
	if owner, ok := r.labels[label]; ok && owner != instanceID {
		label = label + "_" + strings.ReplaceAll(instanceID, "-", "")[:6]
	}
	r.labels[label] = instanceID
	return label
}

// RunTools is the run's tool resolution (config.py _resolve_task_resources,
// ToolManager.discover_available_tools_split / discover_tool_providers /
// openapi_operation_tools): the agent's connections it may use, the
// connections selected for the run, then each tool config's tools.
func (s *Service) RunTools(ctx context.Context, req api.RunToolsRequest) (api.RunToolSet, error) {
	ws, err := scope.NewWorkspace(req.WorkspaceID, "")
	if err != nil {
		return api.RunToolSet{}, err
	}
	if s.d.Graph == nil {
		return api.RunToolSet{}, errors.New("run tool resolution needs the authorization graph")
	}
	configs := slices.Clone(req.Agent.Tools)
	kinds, err := s.configKinds(ctx, ws, configs)
	if err != nil {
		return api.RunToolSet{}, err
	}
	if err := s.requireUsable(ctx, ws, req.Agent, configs, kinds); err != nil {
		return api.RunToolSet{}, err
	}
	configs, selected, err := s.withSelected(ctx, ws, req.UserID, configs, req.ConnectionIDs, req.ConnectionTools, kinds)
	if err != nil {
		return api.RunToolSet{}, err
	}
	r := &runTools{out: api.RunToolSet{Tools: []runsapi.ToolDefinition{}, Sources: []runsapi.ToolSource{},
		Bindings: map[string]runsapi.ToolBinding{}, OpenAPIOperationTools: map[string][]string{}},
		labels: map[string]string{}, selected: selected}
	for _, c := range configs {
		if c.Name == "" {
			s.d.Log.WarnContext(ctx, "skipping a tool with no name", "type", c.Type)
			continue
		}
		var err error
		switch c.Type {
		case "code":
			err = s.codeTools(ctx, r, c)
		case "connection":
			err = s.connectionTools(ctx, ws, req.Agent, r, c, kinds)
		case "agent", "task":
			// Delegates, local and remote, and saved tasks are offered by runs.
		default:
			s.d.Log.WarnContext(ctx, "unknown tool type", "type", c.Type, "name", c.Name)
		}
		if err != nil {
			return api.RunToolSet{}, err
		}
	}
	if err := r.requireListed(req.ConnectionTools); err != nil {
		return api.RunToolSet{}, err
	}
	return r.out, nil
}

// configKinds is the kind of each connection the configs name by id, of those ws sees.
func (s *Service) configKinds(ctx context.Context, ws scope.Workspace, configs []runsapi.ToolConfig) (map[string]string, error) {
	var ids []uuid.UUID
	for _, c := range configs {
		if id, err := uuid.Parse(c.Name); err == nil && c.Type == "connection" {
			ids = append(ids, id)
		}
	}
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	err := s.readWS(ctx, ws, func(sess db.Session) error {
		found, err := s.d.Instances.Kinds(ctx, sess, ids)
		for id, k := range found {
			out[id.String()] = k
		}
		return err
	})
	return out, err
}

// connectionRef is the connection a connection config names by id
// (_tool_connection), with its graph object kind; one ws does not see is an
// MCP instance's, which no agent may use.
func connectionRef(c runsapi.ToolConfig, kinds map[string]string) (kind, id string, ok bool) {
	parsed, err := uuid.Parse(c.Name)
	if c.Type != "connection" || err != nil {
		return "", "", false
	}
	kind = "mcp_instance"
	if kinds[parsed.String()] == "openapi" {
		kind = "openapi_connection"
	}
	return kind, parsed.String(), true
}

// requireUsable is _require_usable_connections: the agent may call through
// each connection it names, unless the platform manages it.
func (s *Service) requireUsable(ctx context.Context, ws scope.Workspace, agent runsapi.AgentSpec, configs []runsapi.ToolConfig, kinds map[string]string) error {
	for _, c := range configs {
		kind, id, ok := connectionRef(c, kinds)
		if !ok {
			continue
		}
		allowed, err := s.agentMayUse(ctx, agent.ID, kind, id, func() (bool, error) { return s.platformManaged(ctx, ws, kind, id) })
		if err != nil {
			return err
		}
		if !allowed {
			return notLent(agent, id)
		}
	}
	return nil
}

func notLent(agent runsapi.AgentSpec, id string) error {
	return fmt.Errorf("%w: Agent %q may not call through connection %s: it is someone's personal connection that was not lent "+
		"to this agent. Its owner can share it with the workspace or attach it to the agent", api.ErrToolsRefused, agent.Name, id)
}

// agentMayUse is the one test of a run calling through a connection: the
// agent holds use_connection on it, or the platform manages it.
func (s *Service) agentMayUse(ctx context.Context, agentID, kind, id string, managed func() (bool, error)) (bool, error) {
	if s.d.Graph == nil {
		return false, errors.New("calling through a connection needs the authorization graph")
	}
	if agentID != "" {
		allowed, err := s.perms.Check(ctx, "Agent:"+agentID, "use_connection", kind, id)
		if err != nil || allowed {
			return allowed, err
		}
	}
	return managed()
}

func (s *Service) platformManaged(ctx context.Context, ws scope.Workspace, kind, id string) (bool, error) {
	managed := false
	err := s.readWS(ctx, ws, func(sess db.Session) error {
		uid := uuid.MustParse(id)
		if kind == "mcp_instance" {
			inst, ok, err := s.d.Instances.Get(ctx, sess, uid)
			managed = ok && inst.PlatformManaged()
			return err
		}
		conn, ok, err := s.d.Connections.Get(ctx, sess, uid)
		managed = ok && conn.PlatformManaged()
		return err
	})
	return managed, err
}

func (s *Service) readWS(ctx context.Context, ws scope.Workspace, fn func(db.Session) error) error {
	sess, release, err := s.d.DB.Read(ctx, ws)
	if err != nil {
		return err
	}
	defer release()
	return fn(sess)
}

// withSelected adds the connections of either kind selected for the run:
// each must be visible and one the starter may use; a config already naming
// it (by id, or by name, which binds it) keeps its restriction. It records
// each one's kind in kinds and answers the API connections it added, which
// the starter's right lets the run call through in place of the agent's.
// tools narrows a connection to those it lists; a config's own restriction
// stands, and a tool outside it refuses the run.
func (s *Service) withSelected(ctx context.Context, ws scope.Workspace, starter string, configs []runsapi.ToolConfig,
	ids []string, tools map[string][]string, kinds map[string]string) ([]runsapi.ToolConfig, map[string]bool, error) {
	var parsed []uuid.UUID
	seen := map[uuid.UUID]bool{}
	only := map[uuid.UUID][]string{}
	for _, raw := range ids {
		id, err := uuid.Parse(raw)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: invalid task connections reference", api.ErrToolsNotFound)
		}
		if !seen[id] {
			seen[id] = true
			parsed = append(parsed, id)
			if list, ok := tools[raw]; ok {
				only[id] = list
			}
		}
	}
	selected := map[string]bool{}
	if len(parsed) == 0 {
		return configs, selected, nil
	}
	var found map[uuid.UUID]string
	if err := s.readWS(ctx, ws, func(sess db.Session) error {
		var err error
		found, err = s.d.Instances.Kinds(ctx, sess, parsed)
		return err
	}); err != nil {
		return nil, nil, err
	}
	for _, id := range parsed {
		ref, err := s.selectedRef(ctx, ws, id, found[id])
		if err != nil {
			return nil, nil, err
		}
		if !ref.managed {
			ok, err := s.perms.Check(ctx, "User:"+starter, "use_connection", ref.graphKind, ref.id)
			if err != nil {
				return nil, nil, err
			}
			if !ok {
				return nil, nil, fmt.Errorf("%w: The connection %q selected for this run is someone else's personal connection",
					api.ErrToolsRefused, ref.name)
			}
		}
		kinds[ref.id] = found[id]
		if found[id] == "openapi" {
			selected[ref.id] = true
		}
		list, narrowed := only[id]
		if narrowed && len(list) == 0 {
			return nil, nil, fmt.Errorf("%w: The task narrows the connection %q to no tool at all", api.ErrToolsRefused, ref.name)
		}
		inherited := -1
		for i, c := range configs {
			if c.Type != "connection" {
				continue
			}
			// A config naming a connection by name names an MCP server (as
			// configKinds reads it), never an API connection of that name.
			if found[id] == "mcp" && c.Name == ref.name {
				configs[i].Name = ref.id
				inherited = i
				break
			}
			if cid, err := uuid.Parse(c.Name); err == nil && cid.String() == ref.id {
				inherited = i
				break
			}
		}
		if inherited < 0 {
			configs = append(configs, runsapi.ToolConfig{Type: "connection", Name: ref.id})
			inherited = len(configs) - 1
		}
		if !narrowed {
			continue
		}
		if own := configs[inherited].Settings.AllowedTools; own != nil {
			for _, t := range list {
				if !slices.Contains(own, t) {
					return nil, nil, fmt.Errorf("%w: The task lists %q of the connection %q, which its agent may not call", api.ErrToolsRefused, t, ref.name)
				}
			}
		}
		configs[inherited].Settings.AllowedTools = list
	}
	return configs, selected, nil
}

// selectedConnection is a connection selected for a run, as its kind reads it.
type selectedConnection struct {
	id, name, graphKind string
	managed             bool
}

// selectedRef reads the connection id names, of kind (from Kinds; "" when
// the workspace sees none by that id).
func (s *Service) selectedRef(ctx context.Context, ws scope.Workspace, id uuid.UUID, kind string) (selectedConnection, error) {
	unavailable := fmt.Errorf("%w: A connection selected for this run is unavailable", api.ErrToolsNotFound)
	if kind == "openapi" {
		var conn domain.Connection
		var ok bool
		err := s.readWS(ctx, ws, func(sess db.Session) error {
			var err error
			conn, ok, err = s.d.Connections.Get(ctx, sess, id)
			return err
		})
		if err != nil {
			return selectedConnection{}, err
		}
		if !ok {
			return selectedConnection{}, unavailable
		}
		return selectedConnection{id: conn.ID, name: conn.Name, graphKind: "openapi_connection", managed: conn.PlatformManaged()}, nil
	}
	if kind != "mcp" {
		return selectedConnection{}, unavailable
	}
	inst, err := s.instanceIn(ctx, ws, id)
	var nf *domain.NotFound
	if errors.As(err, &nf) {
		return selectedConnection{}, unavailable
	}
	if err != nil {
		return selectedConnection{}, err
	}
	return selectedConnection{id: inst.ID, name: inst.Name, graphKind: "mcp_instance", managed: inst.PlatformManaged()}, nil
}

func (s *Service) codeTools(ctx context.Context, r *runTools, c runsapi.ToolConfig) error {
	all, err := loadCodeToolsets()
	if err != nil {
		return err
	}
	ts, ok := all[c.Name]
	if !ok {
		ts, ok = all["agentarea/"+c.Name]
	}
	if !ok {
		s.d.Log.WarnContext(ctx, "unknown code tool requested", "name", c.Name)
		return nil
	}
	source := runsapi.ToolSource{Name: c.Name, Kind: runsapi.SourceBuiltin, Description: ts.Description}
	if ts.Platform {
		source.Kind = runsapi.SourcePlatform
	}
	for _, m := range ts.Methods {
		if slices.Contains(c.Settings.DisabledMethods, m.Method) {
			continue
		}
		name := ts.ToolName(m.Method)
		def := runsapi.ToolDefinition{Name: name, Description: m.Description, Parameters: m.Parameters}
		b := runsapi.ToolBinding{Source: "code", PolicyNames: []string{ts.Namespace, ts.ShortName()},
			Code: &runsapi.CodeBinding{Namespace: ts.Namespace, Method: m.Method, DisabledMethods: c.Settings.DisabledMethods,
				ImageModelID: c.Settings.ImageModelID, VideoModelID: c.Settings.VideoModelID, Models: c.Settings.Models}}
		if err := r.bind(name, def, b); err != nil {
			return err
		}
		source.Tools = append(source.Tools, def)
	}
	if len(source.Tools) > 0 {
		r.out.Sources = append(r.out.Sources, source)
	}
	return nil
}

// instanceTools are an instance's pinned tools (ADR-0032): its stored
// snapshot, taken by a verification when it has none yet. A verification
// says whether the server answered when it ran, not whether it answers now,
// so a snapshot is offered whatever the last one found; the call finds out.
// Without tools, why is the reason the run is told.
func (s *Service) instanceTools(ctx context.Context, ws scope.Workspace, inst domain.Instance) ([]any, string, error) {
	if inst.Transport == domain.TransportBundle {
		var members map[string]domain.Instance
		err := s.readWS(ctx, ws, func(sess db.Session) error {
			var err error
			members, err = s.d.Instances.GetMany(ctx, sess, parseIDs(domain.BundleMembers(inst)))
			return err
		})
		if err != nil {
			return nil, "", err
		}
		v := domain.DeriveBundleVerification(inst, members, s.d.Now())
		if v.Status != domain.VerifySucceeded && v.Error != nil && v.Error.Code != domain.BundleMemberNotReady {
			return nil, v.Error.Message, nil
		}
		if tools := inst.AvailableTools(); tools != nil {
			return tools, "", nil
		}
		return nil, "the bundle has no tools yet; verify it", nil
	}
	if tools := inst.AvailableTools(); tools != nil || inst.ToolsSet {
		return tools, "", nil
	}
	if inst.Verification.Status == domain.VerifyFailed {
		return nil, unverifiedReason(inst.Verification), nil
	}
	if inst.PlatformManaged() {
		return nil, "the platform has not listed its tools yet", nil
	}
	s.d.Log.InfoContext(ctx, "pinning the tools of an MCP instance that has no snapshot", "instance_id", inst.ID)
	v, err := s.verifyInstance(ctx, ws, inst, false)
	if err != nil {
		return nil, "", err
	}
	if v.Status != domain.VerifySucceeded {
		return nil, unverifiedReason(v), nil
	}
	pinned, err := s.instanceIn(ctx, ws, uuid.MustParse(inst.ID))
	if err != nil {
		return nil, "", err
	}
	return pinned.AvailableTools(), "", nil
}

// unverifiedReason is why an instance with no snapshot has no tools to give.
func unverifiedReason(v domain.Verification) string {
	if v.Status == domain.VerifyInProgress {
		return "its tools are being listed; the next run gets them"
	}
	if v.Error != nil && v.Error.Message != "" {
		return v.Error.Message
	}
	return "its tools were never listed; verify it"
}

func parseIDs(ids []string) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if u, err := uuid.Parse(id); err == nil {
			out = append(out, u)
		}
	}
	return out
}

func toolSchema(t map[string]any) map[string]any {
	for _, k := range []string{"inputSchema", "schema", "parameters"} {
		if m, ok := t[k].(map[string]any); ok && len(m) > 0 {
			return m
		}
	}
	return map[string]any{"type": "object", "properties": map[string]any{}}
}

// mcpTools is McpToolBuilder: the instance the config names by id, its
// pinned, model-visible tools narrowed by allowed_tools, under
// mcp__<server>__<tool>.
// connectionTools offers the tools of the connection c names, as its kind
// offers them; an id ws does not see offers none.
func (s *Service) connectionTools(ctx context.Context, ws scope.Workspace, agent runsapi.AgentSpec, r *runTools, c runsapi.ToolConfig, kinds map[string]string) error {
	if id, err := uuid.Parse(c.Name); err == nil && kinds[id.String()] == "openapi" {
		c.Name = id.String()
		return s.openAPITools(ctx, ws, agent, r, c)
	}
	return s.mcpTools(ctx, ws, r, c)
}

// instanceIcon is the logo a run shows beside the server's calls: its own, its
// spec's, or the site's a remote one runs on; "" for none.
func (s *Service) instanceIcon(ctx context.Context, ws scope.Workspace, inst domain.Instance) string {
	if icon := api.FirstIconSrc(inst.JSONSpec); icon != "" {
		return icon
	}
	spec, ok, err := s.serverSpec(ctx, ws, inst)
	if err != nil {
		s.d.Log.WarnContext(ctx, "could not read an MCP server's logo", "instance_id", inst.ID, "error", err)
	}
	if !ok || err != nil {
		return ""
	}
	if icon := api.FirstIconSrc(spec.JSONSpec); icon != "" || inst.Transport != domain.TransportURL {
		return icon
	}
	endpoint, _ := inst.JSONSpec["endpoint_url"].(string)
	if endpoint == "" && spec.RemoteURL != nil {
		endpoint = *spec.RemoteURL
	}
	return api.SiteIcon(endpoint)
}

func (s *Service) mcpTools(ctx context.Context, ws scope.Workspace, r *runTools, c runsapi.ToolConfig) error {
	id, err := uuid.Parse(c.Name)
	if err != nil {
		s.d.Log.WarnContext(ctx, "MCP tool names no connection id; re-save the agent to bind it", "name", c.Name)
		return nil
	}
	inst, err := s.instanceIn(ctx, ws, id)
	var nf *domain.NotFound
	if errors.As(err, &nf) {
		s.d.Log.WarnContext(ctx, "MCP server instance not found", "instance_id", c.Name)
		return nil
	}
	if err != nil {
		return err
	}
	listed, why, err := s.instanceTools(ctx, ws, inst)
	if err != nil {
		return err
	}
	if why != "" {
		s.d.Log.InfoContext(ctx, "MCP instance has no tools to offer", "instance_id", inst.ID, "reason", why)
		r.out.Withheld = append(r.out.Withheld, runsapi.WithheldConnection{ID: inst.ID, Name: inst.Name, Reason: why})
		return nil
	}
	icon := s.instanceIcon(ctx, ws, inst)
	label := r.claimLabel(inst.ID, inst.Name)
	desc := "MCP server " + inst.Name
	if inst.Description != nil && *inst.Description != "" {
		desc = *inst.Description
	}
	source := runsapi.ToolSource{Name: label, Kind: runsapi.SourceMCP, Description: desc}
	for _, entry := range listed {
		t, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		raw := toolName(t)
		if raw == "" || !domain.ModelVisible(t) {
			continue
		}
		if c.Settings.AllowedTools != nil && !slices.Contains(c.Settings.AllowedTools, raw) {
			continue
		}
		description, _ := t["description"].(string)
		if description == "" {
			description = "MCP tool: " + raw
		}
		name := toolname.QualifyMCPToolName(label, raw)
		def := runsapi.ToolDefinition{Name: name, Title: toolTitle(t), Description: description, Parameters: toolSchema(t)}
		policy := []string{toolname.ToolTarget(inst.ID, raw)}
		if c.Name != inst.ID {
			policy = append(policy, toolname.ToolTarget(c.Name, raw))
		}
		b := runsapi.ToolBinding{Source: "mcp", PolicyNames: policy,
			RestrictingNames: []string{toolname.ToolTarget(inst.Name, raw), raw},
			MCP: &runsapi.MCPBinding{InstanceID: inst.ID, InstanceName: inst.Name, AttachmentRef: c.Name, RawName: raw,
				ServerName: inst.Name, ServerIcon: icon, OpensApp: opensApp(t, raw)}}
		if inst.AuthConfigID != nil {
			b.MCP.AuthConfigID = *inst.AuthConfigID
		}
		if err := r.bind(name, def, b); err != nil {
			return err
		}
		source.Tools = append(source.Tools, def)
	}
	if len(source.Tools) > 0 {
		r.out.Sources = append(r.out.Sources, source)
	}
	return nil
}

// openAPIConnection is the API connection id names, when ws sees it; one the
// agent may not use refuses the run.
// One the starter selected for the run was checked against them in
// withSelected, so the agent's own right is not asked.
func (s *Service) openAPIConnection(ctx context.Context, ws scope.Workspace, agent runsapi.AgentSpec, id uuid.UUID, selected bool) (domain.Connection, bool, error) {
	var conn domain.Connection
	var found bool
	err := s.readWS(ctx, ws, func(sess db.Session) error {
		var err error
		conn, found, err = s.d.Connections.Get(ctx, sess, id)
		return err
	})
	if err != nil || !found {
		return domain.Connection{}, false, err
	}
	if selected {
		return conn, true, nil
	}
	allowed, err := s.agentMayUse(ctx, agent.ID, "openapi_connection", conn.ID, func() (bool, error) { return conn.PlatformManaged(), nil })
	if err != nil {
		return domain.Connection{}, false, err
	}
	if !allowed {
		return domain.Connection{}, false, notLent(agent, conn.ID)
	}
	return conn, true, nil
}

// openAPITools is OpenApiToolBuilder: the connection's operations narrowed
// by allowed_tools; load_mode searchable keeps them on demand whatever they weigh.
func (s *Service) openAPITools(ctx context.Context, ws scope.Workspace, agent runsapi.AgentSpec, r *runTools, c runsapi.ToolConfig) error {
	conn, ok, err := s.openAPIConnection(ctx, ws, agent, uuid.MustParse(c.Name), r.selected[c.Name])
	if err != nil {
		return err
	}
	if !ok {
		s.d.Log.WarnContext(ctx, "OpenAPI connection not found", "connection", c.Name)
		r.out.OpenAPIOperationTools[c.Name] = []string{}
		return nil
	}
	icons, err := connectionIcons(ctx, s.d.ItemIcons, ws, []domain.Connection{conn})
	if err != nil {
		return err
	}
	icon := cmp.Or(icons[conn.ID], api.SiteIcon(conn.BaseURL))
	desc := "OpenAPI connection " + conn.Name
	if conn.Description != nil && *conn.Description != "" {
		desc = *conn.Description
	}
	source := runsapi.ToolSource{Name: conn.Name, Kind: runsapi.SourceOpenAPI, Description: desc, OnDemand: c.Settings.LoadMode == "searchable"}
	names := []string{}
	for _, op := range connectionOperations(conn) {
		if c.Settings.AllowedTools != nil && !slices.Contains(c.Settings.AllowedTools, op.Operation) {
			continue
		}
		description := op.Description
		if description == "" {
			description = "OpenAPI operation " + op.Operation
		}
		def := runsapi.ToolDefinition{Name: op.Name, Description: description, Parameters: op.InputSchema}
		_, identity := OpenAPIToolNames(conn.ID, conn.Name, op.Operation)
		b := runsapi.ToolBinding{Source: "openapi", PolicyNames: identity.Aliases, RestrictingNames: identity.Restricting,
			OpenAPI: &runsapi.OpenAPIBinding{ConnectionID: conn.ID, ConnectionName: conn.Name, ConnectionIcon: icon, OperationID: op.Operation, BaseURL: conn.BaseURL}}
		if conn.AuthConfigID != nil {
			b.OpenAPI.AuthConfigID = *conn.AuthConfigID
		}
		if err := r.bind(op.Name, def, b); err != nil {
			return err
		}
		source.Tools = append(source.Tools, def)
		names = append(names, op.Name)
	}
	r.out.OpenAPIOperationTools[c.Name] = names
	if len(source.Tools) > 0 {
		r.out.Sources = append(r.out.Sources, source)
	}
	return nil
}

// toolTitle is the name an MCP tool shows people: its title, else its annotations' title.
func toolTitle(t map[string]any) string {
	if title, _ := t["title"].(string); title != "" {
		return title
	}
	annotations, _ := t["annotations"].(map[string]any)
	title, _ := annotations["title"].(string)
	return title
}
