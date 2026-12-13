package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/store"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// A remote server down when it was last verified keeps its pinned tools for
// runs; a call that cannot reach it is an outage the run waits out, not a
// result the model reads; an instance with nothing pinned is reported withheld.
func TestURLServerReachabilityIsTheCallsToFind(t *testing.T) {
	fake := &mcpFake{}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	f, _ := newVerifyFixture(t, http.DefaultTransport)
	f.svc.d.Connections = store.OpenAPI{}
	ctx := context.Background()
	url := srv.URL + "/mcp"
	specID := f.spec(t, catalogapi.MCPSpec{Name: "remote", RemoteURL: &url})
	v, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "remote", ServerSpecID: specID, JSONSpec: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	id := v.Instance.ID
	if got := f.waitTerminal(t, id); got.Status != domain.VerifySucceeded {
		t.Fatalf("verification %+v", got)
	}
	globalExec(t, f.pools, `UPDATE mcp_server_instances SET verification = $2 WHERE id = $1`, id,
		`{"schema_version":1,"status":"failed","error":{"code":"mcp_error","message":"Could not connect to the MCP server"}}`)

	run := func() api.RunToolSet {
		t.Helper()
		got, err := f.svc.RunTools(ctx, api.RunToolsRequest{WorkspaceID: f.c.Workspace.ID(), UserID: "owner", AgentID: "a1",
			Agent: runsapi.AgentSpec{ID: "a1", Tools: []runsapi.ToolConfig{{Type: "connection", Name: id}}}})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := run(); len(got.Tools) != 1 || got.Tools[0].Name != "mcp__remote__echo" || len(got.Withheld) != 0 {
		t.Fatalf("a stale failed verification hid the pinned tools: %+v", got)
	}
	call := api.MCPCall{InstanceID: id, Tool: "echo"}
	if res, err := f.svc.ExecuteTool(ctx, f.c.Workspace, call); err != nil || !res.Success {
		t.Fatalf("call to a live server %+v err %v", res, err)
	}

	srv.Close()
	res, err := f.svc.ExecuteTool(ctx, f.c.Workspace, call)
	var unreachable *api.ServerUnreachableError
	if !errors.As(err, &unreachable) || unreachable.Server != "remote" || res.Success {
		t.Fatalf("a call that never reached the server: %+v err %v", res, err)
	}

	globalExec(t, f.pools, `UPDATE mcp_server_instances SET tools = NULL WHERE id = $1`, id)
	got := run()
	if len(got.Tools) != 0 || len(got.Withheld) != 1 || got.Withheld[0].ID != id || got.Withheld[0].Name != "remote" ||
		!strings.Contains(got.Withheld[0].Reason, "Could not connect to the MCP server") {
		t.Fatalf("an instance with nothing pinned: %+v", got)
	}
}

// An answer the server gave is the tool's result; a gateway in front of a
// server that is not up yet answers 502/503/504 before the call reaches it.
func TestServerUnavailableBehindAGatewayIsUnreachable(t *testing.T) {
	for _, status := range []int{http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		f, _ := newVerifyFixture(t, http.DefaultTransport)
		ctx := context.Background()
		url := srv.URL + "/mcp"
		specID := f.spec(t, catalogapi.MCPSpec{Name: "remote", RemoteURL: &url})
		v, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "remote", ServerSpecID: specID, JSONSpec: map[string]any{}})
		if err != nil {
			t.Fatal(err)
		}
		id := v.Instance.ID
		f.waitTerminal(t, id)
		res, err := f.svc.ExecuteTool(ctx, f.c.Workspace, api.MCPCall{InstanceID: id, Tool: "echo"})
		var unreachable *api.ServerUnreachableError
		if !errors.As(err, &unreachable) || res.Success {
			t.Fatalf("HTTP %d: %+v err %v", status, res, err)
		}
		srv.Close()
	}
}
