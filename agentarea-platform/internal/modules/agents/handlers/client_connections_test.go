package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/service"
)

// openGraph allows every check.
type openGraph struct{}

func (openGraph) Check(context.Context, string, string, string, string) (bool, error) {
	return true, nil
}
func (openGraph) BatchCheck(_ context.Context, items []authz.CheckItem) ([]bool, error) {
	out := make([]bool, len(items))
	for i := range out {
		out[i] = true
	}
	return out, nil
}
func (openGraph) Read(context.Context, authz.Query) ([]authz.Tuple, error)  { return nil, nil }
func (openGraph) Write(context.Context, []authz.Tuple, []authz.Tuple) error { return nil }

// kindedConnections sees the connections in kinds, each of its kind.
type kindedConnections struct{ kinds map[string]string }

func (k kindedConnections) names(ids []string, kind string) map[string]string {
	out := map[string]string{}
	for _, id := range ids {
		if k.kinds[id] == kind {
			out[id] = kind + "-" + id[:4]
		}
	}
	return out
}

func (k kindedConnections) MCPInstanceNames(_ context.Context, _ scope.Workspace, ids []string) (map[string]string, error) {
	return k.names(ids, "mcp"), nil
}

func (k kindedConnections) OpenAPIConnectionNames(_ context.Context, _ scope.Workspace, ids []string) (map[string]string, error) {
	return k.names(ids, "openapi"), nil
}

func (k kindedConnections) MCPInstance(_ context.Context, _ scope.Workspace, id string) (bool, bool, error) {
	return k.kinds[id] == "mcp", false, nil
}

func (k kindedConnections) OpenAPIConnection(_ context.Context, _ scope.Workspace, id string) (bool, bool, error) {
	return k.kinds[id] == "openapi", false, nil
}

func (k kindedConnections) Kinds(_ context.Context, _ scope.Workspace, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if kind, ok := k.kinds[id]; ok {
			out[id] = kind
		}
	}
	return out, nil
}

// ADR-0071: /clients/{id}/connections attaches, narrows and detaches a
// connection of either kind; an unknown one is 404.
func TestClientConnectionsTakeEitherKind(t *testing.T) {
	ctx := context.Background()
	d := skillDB(t)
	ws, err := scope.NewWorkspace(uuid.NewString(), "ws-"+uuid.NewString()[:8])
	if err != nil {
		t.Fatal(err)
	}
	mcp, api := uuid.NewString(), uuid.NewString()
	// Each connection with the detail row of its kind.
	for id, detail := range map[string]string{
		mcp: `WITH c AS (INSERT INTO connections (id, kind, name, workspace_id, created_by) VALUES ($1, 'mcp', 'n', $2, 'u') RETURNING id)
			INSERT INTO mcp_server_instances (id, server_spec_id, transport) SELECT id, 's', 'url' FROM c`,
		api: `WITH c AS (INSERT INTO connections (id, kind, name, workspace_id, created_by) VALUES ($1, 'openapi', 'n', $2, 'u') RETURNING id)
			INSERT INTO openapi_connections (id, base_url) SELECT id, 'https://x' FROM c`,
	} {
		if err := d.Write(ctx, ws, func(ctx context.Context, s db.Session) error {
			_, err := s.Q().Exec(ctx, detail, id, ws.ID())
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	conns := kindedConnections{kinds: map[string]string{mcp: "mcp", api: "openapi"}}
	svc := service.New(service.Deps{DB: d, Graph: openGraph{}})
	edge := Edge{Workspace: func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c := authn.Caller{Principal: authn.Principal{UserID: "u1"}, Workspace: ws}
			next.ServeHTTP(w, r.WithContext(authn.WithCaller(r.Context(), c)))
		})
	}}
	r := chi.NewRouter()
	Mount(r, httpx.NewErrors("", nil, MapError), edge, New(svc, Extras{
		Clients: service.NewClients(svc, service.ClientPorts{APIURL: "https://api.test/", MCPNames: conns, Connections: conns}),
	}))
	do := func(method, path, body string) (int, string) {
		ct := ""
		if body != "" {
			ct = "application/json"
		}
		rec := skillDo(r, method, "/v1/workspaces/"+ws.Slug()+path, ct, []byte(body))
		return rec.Code, rec.Body.String()
	}

	code, body := do(http.MethodPost, "/clients/", `{"name":"Codex","kind":"codex"}`)
	if code != http.StatusCreated {
		t.Fatalf("create %d %s", code, body)
	}
	var created struct{ ID string }
	if err := json.Unmarshal([]byte(body), &created); err != nil {
		t.Fatal(err)
	}
	p := "/clients/" + created.ID + "/connections"

	if code, body := do(http.MethodPost, p, `{"id":"`+mcp+`"}`); code != http.StatusNoContent {
		t.Fatalf("attach an MCP server %d %s", code, body)
	}
	if code, body := do(http.MethodPost, p, `{"id":"`+api+`","allowed_tools":["get_order"]}`); code != http.StatusNoContent {
		t.Fatalf("attach an API connection %d %s", code, body)
	}
	if code, body := do(http.MethodPost, p, `{"id":"`+uuid.NewString()+`"}`); code != http.StatusNotFound || !strings.Contains(body, "Connection not found") {
		t.Errorf("an unknown connection %d %s", code, body)
	}

	var got struct {
		MCPInstances []struct {
			ID           string    `json:"id"`
			AllowedTools *[]string `json:"allowed_tools"`
		} `json:"mcp_instances"`
		OpenAPIConnections []struct {
			ID           string    `json:"id"`
			AllowedTools *[]string `json:"allowed_tools"`
		} `json:"openapi_connections"`
	}
	read := func() {
		t.Helper()
		code, body := do(http.MethodGet, "/clients/"+created.ID, "")
		if code != http.StatusOK {
			t.Fatalf("get %d %s", code, body)
		}
		got.MCPInstances, got.OpenAPIConnections = nil, nil
		if err := json.Unmarshal([]byte(body), &got); err != nil {
			t.Fatal(err)
		}
	}
	read()
	if len(got.MCPInstances) != 1 || got.MCPInstances[0].ID != mcp || got.MCPInstances[0].AllowedTools != nil {
		t.Errorf("MCP servers %+v", got.MCPInstances)
	}
	if len(got.OpenAPIConnections) != 1 || got.OpenAPIConnections[0].ID != api ||
		got.OpenAPIConnections[0].AllowedTools == nil || strings.Join(*got.OpenAPIConnections[0].AllowedTools, ",") != "get_order" {
		t.Errorf("API connections %+v", got.OpenAPIConnections)
	}

	for _, id := range []string{api, mcp} {
		if code, body := do(http.MethodDelete, p+"/"+id, ""); code != http.StatusNoContent {
			t.Fatalf("detach %s %d %s", id, code, body)
		}
	}
	read()
	if len(got.MCPInstances) != 0 || len(got.OpenAPIConnections) != 0 {
		t.Errorf("still attached %+v", got)
	}
	if code, body := do(http.MethodDelete, "/clients/"+uuid.NewString()+"/connections/"+mcp, ""); code != http.StatusNotFound {
		t.Errorf("detach from an unknown client %d %s", code, body)
	}
}

// A caller without edit on the client is refused before anything is read.
func TestClientConnectionsNeedEditOnTheClient(t *testing.T) {
	client, conn := uuid.NewString(), uuid.NewString()
	h := clientServer(t, map[string]bool{conn: true}, authn.KindSession)
	for _, req := range []struct{ method, path, body string }{
		{http.MethodPost, "/clients/" + client + "/connections", `{"id":"` + conn + `"}`},
		{http.MethodDelete, "/clients/" + client + "/connections/" + conn, ""},
	} {
		code, body := clientDo(t, h, req.method, req.path, req.body)
		if code != http.StatusForbidden || !strings.Contains(body, "Permission denied") {
			t.Errorf("%s %s: %d %s", req.method, req.path, code, body)
		}
	}
}
