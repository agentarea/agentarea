package service

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/store"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

type rtInstances struct {
	InstanceStore
	rows  map[string]domain.Instance
	conns *memConns
	// apis are API connections' rows, for a fixture that keeps them in a writesStore.
	apis map[uuid.UUID]domain.Connection
}

func (m rtInstances) Kinds(_ context.Context, _ db.Session, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		if _, ok := m.rows[id.String()]; ok {
			out[id] = "mcp"
		} else if _, ok := m.apis[id]; ok {
			out[id] = "openapi"
		} else if m.conns != nil {
			if _, ok := m.conns.rows[id]; ok {
				out[id] = "openapi"
			}
		}
	}
	return out, nil
}

func (m rtInstances) Get(_ context.Context, _ db.Session, id uuid.UUID) (domain.Instance, bool, error) {
	i, ok := m.rows[id.String()]
	return i, ok, nil
}

func (m rtInstances) GetMany(_ context.Context, _ db.Session, ids []uuid.UUID) (map[string]domain.Instance, error) {
	out := map[string]domain.Instance{}
	for _, id := range ids {
		if i, ok := m.rows[id.String()]; ok {
			out[id.String()] = i
		}
	}
	return out, nil
}

// rtGraph allows exactly the subject#resource pairs it holds.
type rtGraph struct{ allowed map[string]bool }

func (g rtGraph) Check(_ context.Context, subject, _, _, id string) (bool, error) {
	return g.allowed[subject+"#"+id], nil
}

func (g rtGraph) BatchCheck(ctx context.Context, items []authz.CheckItem) ([]bool, error) {
	out := make([]bool, len(items))
	for i, it := range items {
		out[i], _ = g.Check(ctx, it.Subject, it.Relation, it.ObjectType, it.ObjectID)
	}
	return out, nil
}
func (rtGraph) Read(context.Context, authz.Query) ([]authz.Tuple, error) { return nil, nil }

func succeeded(id, name string, tools ...any) domain.Instance {
	return domain.Instance{ID: id, Name: name, Transport: domain.TransportURL, Tools: tools, ToolsSet: true,
		Verification: domain.Verification{SchemaVersion: 1, Status: domain.VerifySucceeded}}
}

func tool(name string, meta map[string]any) map[string]any {
	t := map[string]any{"name": name, "description": name + " it", "inputSchema": map[string]any{"type": "object"}}
	if meta != nil {
		t["_meta"] = meta
	}
	return t
}

type rtFixture struct {
	svc   *Service
	insts rtInstances
	conns *memConns
	graph rtGraph
	ws    string
}

func newRTFixture() *rtFixture {
	conns := &memConns{rows: map[uuid.UUID]domain.Connection{}}
	f := &rtFixture{insts: rtInstances{rows: map[string]domain.Instance{}, conns: conns}, conns: conns,
		graph: rtGraph{allowed: map[string]bool{}}, ws: uuid.NewString()}
	f.svc = New(Deps{Stamps: NewStamps(), Verdicts: NewVerdicts(), DB: memDB{}, Instances: f.insts, Connections: f.conns, Graph: f.graph})
	return f
}

func (f *rtFixture) resolve(t *testing.T, agent runsapi.AgentSpec, selected ...string) (api.RunToolSet, error) {
	t.Helper()
	if agent.ID == "" {
		agent.ID = "agent-1"
	}
	return f.svc.RunTools(context.Background(), api.RunToolsRequest{WorkspaceID: f.ws, UserID: "u1", AgentID: agent.ID,
		Agent: agent, ConnectionIDs: selected})
}

func TestRunToolsMCPNamesPinningAndVisibility(t *testing.T) {
	f := newRTFixture()
	a, b := uuid.NewString(), uuid.NewString()
	f.insts.rows[a] = succeeded(a, "GitHub", tool("search", nil), tool("push", nil),
		tool("widget", map[string]any{"ui": map[string]any{"visibility": []any{"app"}}}),
		tool("board", map[string]any{"ui": map[string]any{"resourceUri": "ui://board"}}))
	f.insts.rows[b] = succeeded(b, "github", tool("search", nil))
	f.graph.allowed["Agent:agent-1#"+a] = true
	f.graph.allowed["Agent:agent-1#"+b] = true
	got, err := f.resolve(t, runsapi.AgentSpec{Tools: []runsapi.ToolConfig{
		{Type: "connection", Name: a, Settings: runsapi.ToolConfigSettings{AllowedTools: []string{"search", "board", "widget"}}},
		{Type: "connection", Name: b},
	}})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range got.Tools {
		names = append(names, d.Name)
	}
	suffix := strings.ReplaceAll(b, "-", "")[:6]
	want := []string{"mcp__github__search", "mcp__github__board", "mcp__github_" + suffix + "__search"}
	if !slices.Equal(names, want) {
		t.Fatalf("names %v, want %v", names, want)
	}
	bind := got.Bindings["mcp__github__search"]
	if bind.Source != "mcp" || bind.MCP.InstanceID != a || bind.MCP.RawName != "search" ||
		!slices.Equal(bind.PolicyNames, []string{"conn:" + a + ":search"}) ||
		!slices.Equal(bind.RestrictingNames, []string{"conn:GitHub:search", "search"}) {
		t.Fatalf("binding %+v %+v", bind, bind.MCP)
	}
	if got.Bindings["mcp__github__board"].MCP.OpensApp != "board" || got.Bindings["mcp__github__search"].MCP.OpensApp != "" {
		t.Fatalf("board opens %q, search %q; want the raw tool name of the app's entry", got.Bindings["mcp__github__board"].MCP.OpensApp, bind.MCP.OpensApp)
	}
	if len(got.Sources) != 2 || got.Sources[0].Kind != runsapi.SourceMCP || len(got.Sources[0].Tools) != 2 {
		t.Fatalf("sources %+v", got.Sources)
	}
}

// A verification is a snapshot of one moment: a server that was down when it
// ran keeps its pinned tools, and whether it answers now is the call's to find.
func TestRunToolsOffersPinnedToolsWhateverTheLastVerification(t *testing.T) {
	f := newRTFixture()
	a := uuid.NewString()
	inst := succeeded(a, "x", tool("t", nil))
	inst.Verification = domain.Verification{SchemaVersion: 1, Status: domain.VerifyFailed,
		Error: &domain.VerificationError{Code: CodeMCPError, Message: "Could not connect to the MCP server"}}
	f.insts.rows[a] = inst
	f.graph.allowed["Agent:agent-1#"+a] = true
	got, err := f.resolve(t, runsapi.AgentSpec{Tools: []runsapi.ToolConfig{{Type: "connection", Name: a}, {Type: "connection", Name: "by-name"}}})
	if err != nil || len(got.Tools) != 1 || got.Tools[0].Name != "mcp__x__t" || len(got.Withheld) != 0 {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestRunToolsWithholdsABundleThatLostAMember(t *testing.T) {
	f := newRTFixture()
	a := uuid.NewString()
	f.insts.rows[a] = domain.Instance{ID: a, Name: "b", Transport: domain.TransportBundle, Tools: []any{tool("t", nil)}, ToolsSet: true,
		JSONSpec: map[string]any{"members": []any{uuid.NewString()}}}
	f.graph.allowed["Agent:agent-1#"+a] = true
	got, err := f.resolve(t, runsapi.AgentSpec{Tools: []runsapi.ToolConfig{{Type: "connection", Name: a}}})
	if err != nil || len(got.Tools) != 0 || len(got.Withheld) != 1 || got.Withheld[0].ID != a || got.Withheld[0].Name != "b" ||
		!strings.Contains(got.Withheld[0].Reason, "not found") {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestRunToolsRefusesAnUnlentConnection(t *testing.T) {
	f := newRTFixture()
	a := uuid.NewString()
	f.insts.rows[a] = succeeded(a, "mine", tool("t", nil))
	_, err := f.resolve(t, runsapi.AgentSpec{Name: "bot", Tools: []runsapi.ToolConfig{{Type: "connection", Name: a}}})
	if !errors.Is(err, api.ErrToolsRefused) || !strings.Contains(err.Error(), "was not lent") {
		t.Fatalf("err %v", err)
	}
	managed := domain.ManagedByPlatform
	inst := f.insts.rows[a]
	inst.ManagedBy = &managed
	f.insts.rows[a] = inst
	if _, err := f.resolve(t, runsapi.AgentSpec{Tools: []runsapi.ToolConfig{{Type: "connection", Name: a}}}); err != nil {
		t.Fatalf("platform connection refused: %v", err)
	}
}

func TestRunToolsSelectedInstances(t *testing.T) {
	f := newRTFixture()
	a, b := uuid.NewString(), uuid.NewString()
	f.insts.rows[a] = succeeded(a, "crm", tool("find", nil), tool("drop", nil))
	f.insts.rows[b] = succeeded(b, "other", tool("x", nil))
	f.graph.allowed["User:u1#"+a] = true
	got, err := f.resolve(t, runsapi.AgentSpec{Tools: []runsapi.ToolConfig{
		{Type: "connection", Name: "crm", Settings: runsapi.ToolConfigSettings{AllowedTools: []string{"find"}}},
	}}, a)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tools) != 1 || got.Tools[0].Name != "mcp__crm__find" || got.Bindings["mcp__crm__find"].MCP.AttachmentRef != a {
		t.Fatalf("selected by name keeps the restriction: %+v", got.Tools)
	}
	if _, err := f.resolve(t, runsapi.AgentSpec{}, b); !errors.Is(err, api.ErrToolsRefused) {
		t.Fatalf("someone else's connection: %v", err)
	}
	if _, err := f.resolve(t, runsapi.AgentSpec{}, uuid.NewString()); !errors.Is(err, api.ErrToolsNotFound) {
		t.Fatalf("missing connection: %v", err)
	}
}

// A run selected only MCP servers, so an API connection picked for it was
// refused as an unknown MCP server; any connection the starter may use is
// added now, on the starter's right, and one they may not use refuses the run.
func TestRunToolsSelectedAPIConnections(t *testing.T) {
	f := newRTFixture()
	mine, theirs := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{mine, theirs} {
		f.conns.rows[id] = domain.Connection{ID: id.String(), Name: "api-" + id.String()[:4], AvailableTools: []domain.Tool{{Name: "list " + id.String()[:4]}}}
	}
	mcp := uuid.NewString()
	f.insts.rows[mcp] = succeeded(mcp, "crm", tool("find", nil))
	f.graph.allowed["User:u1#"+mine.String()] = true
	f.graph.allowed["User:u1#"+mcp] = true
	got, err := f.resolve(t, runsapi.AgentSpec{Name: "bot"}, mine.String(), mcp)
	if err != nil {
		t.Fatal(err)
	}
	op := "list_" + mine.String()[:4]
	if b := got.Bindings[op]; b.OpenAPI == nil || b.OpenAPI.ConnectionID != mine.String() {
		t.Fatalf("selected API connection not bound: %+v", got.Bindings)
	}
	if got.Bindings["mcp__crm__find"].MCP == nil {
		t.Fatalf("selected MCP server not bound beside it: %+v", got.Bindings)
	}
	_, err = f.resolve(t, runsapi.AgentSpec{Name: "bot"}, theirs.String())
	if !errors.Is(err, api.ErrToolsRefused) || !strings.Contains(err.Error(), "someone else's personal connection") {
		t.Fatalf("someone else's API connection: %v", err)
	}
	if _, err := f.resolve(t, runsapi.AgentSpec{}, "not-an-id"); !errors.Is(err, api.ErrToolsNotFound) {
		t.Fatalf("malformed reference: %v", err)
	}
}

// An agent config naming "crm" by name names an MCP server; a selected API
// connection that happens to be called "crm" is bound on its own, without
// taking over that config's restriction.
func TestRunToolsSelectedAPIConnectionDoesNotTakeAnMCPNameRef(t *testing.T) {
	f := newRTFixture()
	id := uuid.New()
	f.conns.rows[id] = domain.Connection{ID: id.String(), Name: "crm", AvailableTools: []domain.Tool{{Name: "list"}, {Name: "drop"}}}
	f.graph.allowed["User:u1#"+id.String()] = true
	got, err := f.resolve(t, runsapi.AgentSpec{Tools: []runsapi.ToolConfig{
		{Type: "connection", Name: "crm", Settings: runsapi.ToolConfigSettings{AllowedTools: []string{"find"}}},
	}}, id.String())
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"list", "drop"} {
		if b := got.Bindings[op]; b.OpenAPI == nil || b.OpenAPI.ConnectionID != id.String() {
			t.Fatalf("API connection %s not bound unrestricted: %+v", op, got.Bindings)
		}
	}
}

func TestRunToolsOpenAPISplitAndCodeToolsets(t *testing.T) {
	f := newRTFixture()
	id := uuid.New()
	f.conns.rows[id] = domain.Connection{ID: id.String(), Name: "Weather API", BaseURL: "https://w.example",
		AvailableTools: []domain.Tool{{Name: "get forecast", Description: "Forecast"}, {Name: "alerts"}}}
	f.graph.allowed["Agent:agent-1#"+id.String()] = true
	got, err := f.resolve(t, runsapi.AgentSpec{Tools: []runsapi.ToolConfig{
		{Type: "connection", Name: id.String(), Settings: runsapi.ToolConfigSettings{LoadMode: "searchable"}},
		{Type: "code", Name: "agentarea/files", Settings: runsapi.ToolConfigSettings{DisabledMethods: []string{"search_files"}}},
		{Type: "code", Name: "agentarea/shell"},
		{Type: "code", Name: "agentarea/agents"},
		{Type: "code", Name: "agentarea/nothing"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.OpenAPIOperationTools[id.String()], []string{"get_forecast", "alerts"}) {
		t.Fatalf("operations %v", got.OpenAPIOperationTools)
	}
	if w := got.Sources[0]; w.Kind != runsapi.SourceOpenAPI || !w.OnDemand || len(w.Tools) != 2 || w.Tools[1].Description != "OpenAPI operation alerts" {
		t.Fatalf("API source %+v", w)
	}
	for i, kind := range []string{runsapi.SourceBuiltin, runsapi.SourceBuiltin, runsapi.SourcePlatform} {
		if s := got.Sources[i+1]; s.Kind != kind || s.OnDemand {
			t.Fatalf("source %s is %s, want %s", s.Name, s.Kind, kind)
		}
	}
	for _, d := range got.Tools {
		if d.Name == "files_search_files" {
			t.Fatalf("%s offered explicitly", d.Name)
		}
	}
	op := got.Bindings["get_forecast"]
	if op.Source != "openapi" || op.OpenAPI.OperationID != "get forecast" || op.OpenAPI.ConnectionID != id.String() {
		t.Fatalf("openapi binding %+v", op)
	}
	sh := got.Bindings["shell"]
	if sh.Code == nil || sh.Code.Namespace != "agentarea/shell" || sh.Code.Method != "bash" {
		t.Fatalf("shell binding %+v", sh)
	}
	if save := got.Bindings["files_save_file"]; save.Code == nil || save.Code.Method != "save_file" {
		t.Fatalf("files binding %+v", save)
	}
	if list := got.Bindings["agents_list"]; list.Code == nil || list.Code.Namespace != "agentarea/agents" || list.Code.Method != "list" {
		t.Fatalf("platform toolset binding %+v", list)
	}
}

// Python appended a second tool under a name already offered (two OpenAPI
// attachments with the same operation), so the model provider refused every
// call of the run; the resolution now refuses it, naming both.
func TestRunToolsRefusesADuplicateToolName(t *testing.T) {
	f := newRTFixture()
	one, two := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{one, two} {
		f.conns.rows[id] = domain.Connection{ID: id.String(), Name: "api-" + id.String()[:4], AvailableTools: []domain.Tool{{Name: "list"}}}
		f.graph.allowed["Agent:agent-1#"+id.String()] = true
	}
	_, err := f.resolve(t, runsapi.AgentSpec{Tools: []runsapi.ToolConfig{
		{Type: "connection", Name: one.String()},
		{Type: "connection", Name: two.String()},
	}})
	if !errors.Is(err, api.ErrToolsRefused) || !strings.Contains(err.Error(), `as "list"`) {
		t.Fatalf("err %v", err)
	}
}

// An instance verified before tools were pinned has none stored: the run
// lists them once over MCP and pins the snapshot (ADR-0032).
func TestRunToolsPinsAnUnpinnedInstanceOverMCP(t *testing.T) {
	f, fake := newVerifyFixture(t, http.DefaultTransport)
	f.svc.d.Connections = store.OpenAPI{}
	ctx := context.Background()
	specID := f.spec(t, catalogapi.MCPSpec{Name: "fs", Cmd: []any{"node", "server.js"}})
	v, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "fs", ServerSpecID: specID, JSONSpec: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	id := v.Instance.ID
	if got := f.waitTerminal(t, id); got.Status != domain.VerifySucceeded {
		t.Fatalf("verification %+v", got)
	}
	globalExec(t, f.pools, `UPDATE mcp_server_instances SET tools = NULL WHERE id = $1`, id)
	fake.mu.Lock()
	fake.methods = nil
	fake.mu.Unlock()

	got, err := f.svc.RunTools(ctx, api.RunToolsRequest{WorkspaceID: f.c.Workspace.ID(), UserID: "owner", AgentID: "a1",
		Agent: runsapi.AgentSpec{ID: "a1", Tools: []runsapi.ToolConfig{{Type: "connection", Name: id}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tools) != 1 || got.Tools[0].Name != "mcp__fs__echo" || got.Bindings["mcp__fs__echo"].MCP.RawName != "echo" {
		t.Fatalf("tools %+v", got.Tools)
	}
	fake.mu.Lock()
	listed := slices.Contains(fake.methods, "tools/list")
	fake.mu.Unlock()
	if !listed {
		t.Fatal("the server was never asked for its tools")
	}
	inst, err := f.svc.instanceIn(ctx, f.c.Workspace, uuid.MustParse(id))
	if err != nil || !inst.ToolsSet || len(inst.Tools) != 1 {
		t.Fatalf("snapshot not pinned: %+v %v", inst.Tools, err)
	}

	fake.mu.Lock()
	fake.methods = nil
	fake.mu.Unlock()
	if _, err := f.svc.RunTools(ctx, api.RunToolsRequest{WorkspaceID: f.c.Workspace.ID(), UserID: "owner", AgentID: "a1",
		Agent: runsapi.AgentSpec{ID: "a1", Tools: []runsapi.ToolConfig{{Type: "connection", Name: id}}}}); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.methods) != 0 {
		t.Fatalf("a pinned instance was listed live: %v", fake.methods)
	}
}

// Python resolved an OpenAPI config across the workspace with no permission
// check, so a run could call through someone's personal connection; only a
// connection the agent may use (or a platform one) resolves now. The entry
// names it by id, and the run reads its kind from the connection (ADR-0071).
func TestRunToolsOpenAPIResolvesOnlyConnectionsTheAgentMayUse(t *testing.T) {
	f := newRTFixture()
	id := uuid.New()
	f.conns.rows[id] = domain.Connection{ID: id.String(), Name: "Weather", AvailableTools: []domain.Tool{{Name: "forecast"}}}
	entry := runsapi.ToolConfig{Type: "connection", Name: id.String()}
	_, err := f.resolve(t, runsapi.AgentSpec{Name: "bot", Tools: []runsapi.ToolConfig{entry}})
	if !errors.Is(err, api.ErrToolsRefused) || !strings.Contains(err.Error(), "was not lent") {
		t.Fatalf("err %v", err)
	}
	f.graph.allowed["Agent:agent-1#"+id.String()] = true
	got, err := f.resolve(t, runsapi.AgentSpec{Tools: []runsapi.ToolConfig{entry}})
	if err != nil || got.Bindings["forecast"].OpenAPI == nil {
		t.Fatalf("lent connection: %+v %v", got.Bindings, err)
	}
	b := got.Bindings["forecast"]
	if !slices.Equal(b.PolicyNames, []string{"conn:" + id.String() + ":forecast"}) ||
		!slices.Equal(b.RestrictingNames, []string{"forecast", "Weather", id.String()}) {
		t.Fatalf("names %v %v", b.PolicyNames, b.RestrictingNames)
	}
}

// Python checked use_connection only when the run's tools were resolved, so a
// connection withdrawn from the agent mid-run stayed callable; each call now
// re-checks it (the agent's own right, or the starter's for an instance
// selected for the run), a platform instance excepted.
func TestMCPCallRechecksUseAtCallTime(t *testing.T) {
	f := newRTFixture()
	a := uuid.NewString()
	f.insts.rows[a] = domain.Instance{ID: a, Name: "b", Transport: domain.TransportBundle}
	call := func() api.MCPResult {
		t.Helper()
		res, err := f.svc.MCPTools().Call(context.Background(), api.MCPCall{WorkspaceID: f.ws, UserID: "u1", AgentID: "agent-1", InstanceID: a, Tool: "x"})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := call(); res.Success || !strings.Contains(res.Error, "may not call through") {
		t.Fatalf("unlent: %+v", res)
	}
	for _, grant := range []string{"Agent:agent-1#" + a, "User:u1#" + a} {
		clear(f.graph.allowed)
		f.graph.allowed[grant] = true
		if res := call(); strings.Contains(res.Error, "may not call through") || !strings.Contains(res.Result, "does not expose tool") {
			t.Fatalf("%s: %+v", grant, res)
		}
	}
	clear(f.graph.allowed)
	managed := domain.ManagedByPlatform
	inst := f.insts.rows[a]
	inst.ManagedBy = &managed
	f.insts.rows[a] = inst
	if res := call(); strings.Contains(res.Error, "may not call through") {
		t.Fatalf("platform: %+v", res)
	}
}

// A task narrows a connection of either kind, whether its agent has it or not; what the agent may
// not call it cannot open, and a tool that is not there refuses the run.
func TestATaskNarrowsAConnectionForItsRun(t *testing.T) {
	f := newRTFixture()
	mcp, conn := uuid.NewString(), uuid.New()
	f.insts.rows[mcp] = succeeded(mcp, "crm", tool("find", nil), tool("edit", nil), tool("drop", nil))
	f.conns.rows[conn] = domain.Connection{ID: conn.String(), Name: "billing", AvailableTools: []domain.Tool{{Name: "list"}, {Name: "void"}}}
	for _, id := range []string{mcp, conn.String()} {
		f.graph.allowed["User:u1#"+id] = true
		f.graph.allowed["Agent:agent-1#"+id] = true
	}
	has := func(id string, allowed ...string) runsapi.ToolConfig {
		return runsapi.ToolConfig{Type: "connection", Name: id, Settings: runsapi.ToolConfigSettings{AllowedTools: allowed}}
	}
	run := func(agent []runsapi.ToolConfig, tools map[string][]string) ([]string, error) {
		got, err := f.svc.RunTools(context.Background(), api.RunToolsRequest{WorkspaceID: f.ws, UserID: "u1", AgentID: "agent-1",
			Agent: runsapi.AgentSpec{ID: "agent-1", Tools: agent}, ConnectionIDs: []string{mcp, conn.String()}, ConnectionTools: tools})
		names := slices.Sorted(maps.Keys(got.Bindings))
		return names, err
	}
	narrowed := map[string][]string{mcp: {"find"}, conn.String(): {"list"}}
	want := []string{"list", "mcp__crm__find"}
	for name, agent := range map[string][]runsapi.ToolConfig{
		"the agent has neither": nil, "the agent has both whole": {has(mcp), has(conn.String())}, "the agent has more": {has(mcp, "find", "edit")},
	} {
		if names, err := run(agent, narrowed); err != nil || !slices.Equal(names, want) {
			t.Errorf("%s: %v %v", name, names, err)
		}
	}
	if names, err := run(nil, nil); err != nil || len(names) != 5 {
		t.Errorf("not narrowed: %v %v", names, err)
	}
	for name, c := range map[string]struct {
		agent []runsapi.ToolConfig
		tools map[string][]string
		want  string
	}{
		"outside the agent's own": {[]runsapi.ToolConfig{has(mcp, "find")}, map[string][]string{mcp: {"find", "drop"}}, `"drop"`},
		"not offered":             {nil, map[string][]string{conn.String(): {"lst"}}, `"lst"`},
		"nothing at all":          {nil, map[string][]string{mcp: {}}, "no tool at all"},
	} {
		if _, err := run(c.agent, c.tools); !errors.Is(err, api.ErrToolsRefused) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A call shows the logo of the service behind it; the binding had the field and
// nothing filled it, so no call in a chat ever did.
func TestRunToolsCarryTheLogoOfTheirConnection(t *testing.T) {
	f := newRTFixture()
	branded, remote, item := uuid.NewString(), uuid.NewString(), uuid.NewString()
	a := succeeded(branded, "Notion", tool("search", nil))
	a.JSONSpec = map[string]any{"icons": []any{map[string]any{"src": "https://cdn.test/notion.png"}}}
	b := succeeded(remote, "Acme", tool("find", nil))
	b.JSONSpec, b.ServerSpecID = map[string]any{"endpoint_url": "https://mcp.acme.example/sse"}, "spec"
	f.insts.rows[branded], f.insts.rows[remote] = a, b
	fromCatalog, byHand := uuid.New(), uuid.New()
	f.conns.rows[fromCatalog] = domain.Connection{ID: fromCatalog.String(), Name: "YouTube", RegistryItemID: &item, BaseURL: "https://youtube.googleapis.com",
		AvailableTools: []domain.Tool{{Name: "upload"}}}
	f.conns.rows[byHand] = domain.Connection{ID: byHand.String(), Name: "Own", BaseURL: "https://api.own.example/v1", AvailableTools: []domain.Tool{{Name: "ping"}}}
	f.svc.d.Specs = iconSpecs{}
	f.svc.d.ItemIcons = func(_ context.Context, _ scope.Workspace, ids []string) (map[string]string, error) {
		return map[string]string{ids[0]: "https://cdn.test/youtube.png"}, nil
	}
	var selected []string
	for _, id := range []string{branded, remote, fromCatalog.String(), byHand.String()} {
		f.graph.allowed["User:u1#"+id] = true
		selected = append(selected, id)
	}
	got, err := f.resolve(t, runsapi.AgentSpec{Name: "bot"}, selected...)
	if err != nil {
		t.Fatal(err)
	}
	icons := map[string]string{}
	for name, b := range got.Bindings {
		if b.MCP != nil {
			icons[name] = b.MCP.ServerIcon
		} else if b.OpenAPI != nil {
			icons[name] = b.OpenAPI.ConnectionIcon
		}
	}
	want := map[string]string{
		"mcp__notion__search": "https://cdn.test/notion.png", "mcp__acme__find": "https://acme.example/favicon.ico",
		"upload": "https://cdn.test/youtube.png", "ping": "https://own.example/favicon.ico",
	}
	if !maps.Equal(icons, want) {
		t.Fatalf("icons %v, want %v", icons, want)
	}
}

// iconSpecs answers every server spec as one that declares no logo.
type iconSpecs struct{ catalogapi.MCPSpecs }

func (iconSpecs) Get(context.Context, scope.Workspace, string, catalogapi.MCPSpecGet) (catalogapi.MCPSpec, bool, error) {
	return catalogapi.MCPSpec{}, true, nil
}
