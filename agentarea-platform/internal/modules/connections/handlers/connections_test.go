package handlers

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/netguard"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	ksecrets "github.com/agentarea/agentarea/agentarea-platform/internal/kernel/secrets"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

// listingStore is oaStore listing its rows.
type listingStore struct{ *oaStore }

func (o listingStore) List(context.Context, db.Session, service.ConnectionFilter, int32, int32) ([]domain.Connection, error) {
	out := make([]domain.Connection, 0, len(o.rows))
	for _, c := range o.rows {
		out = append(out, c)
	}
	return out, nil
}

// kindInstances has no MCP servers: every connection it knows is an API one.
type kindInstances struct {
	worldInstances
	st *oaStore
}

func (i kindInstances) List(context.Context, db.Session) ([]domain.Instance, error) { return nil, nil }
func (i kindInstances) Kinds(_ context.Context, _ db.Session, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		if _, ok := i.st.rows[id]; ok {
			out[id] = "openapi"
		}
	}
	return out, nil
}

// itemsGraph refuses a "relation:id" in refuse, checked alone or in a batch.
type itemsGraph struct {
	oaGraph
	refuse map[string]bool
}

func (g itemsGraph) Check(_ context.Context, _, relation, _, id string) (bool, error) {
	return !g.refuse[relation+":"+id], nil
}
func (g itemsGraph) BatchCheck(ctx context.Context, items []authz.CheckItem) ([]bool, error) {
	out := make([]bool, len(items))
	for i, it := range items {
		out[i], _ = g.Check(ctx, it.Subject, it.Relation, it.ObjectType, it.ObjectID)
	}
	return out, nil
}

// idleRuntime is there, so its routes are mounted, and is never called.
type idleRuntime struct{ service.Runtime }

func itemsHarness(t *testing.T) (*httptest.Server, *oaStore, itemsGraph) {
	t.Helper()
	ws, err := scope.NewWorkspace(uuid.NewString(), "acme")
	if err != nil {
		t.Fatal(err)
	}
	w := &world{auths: map[uuid.UUID]domain.AuthConfig{}, conns: map[uuid.UUID]domain.Connection{}, secrets: map[string]string{}, allow: true, instances: map[uuid.UUID]bool{}}
	st := &oaStore{rows: map[uuid.UUID]domain.Connection{}}
	policy, err := netguard.NewAddressPolicy(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	caller := authn.Caller{Principal: authn.Principal{UserID: "owner"}, Workspace: ws}
	edge := Edge{
		Workspace: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
				next.ServeHTTP(rw, r.WithContext(authn.WithCaller(r.Context(), caller)))
			})
		},
		Admin: func(context.Context) error { return nil },
	}
	g := itemsGraph{oaGraph: oaGraph{personal: map[string]bool{}}, refuse: map[string]bool{}}
	svc := service.New(service.Deps{Stamps: service.NewStamps(), Verdicts: service.NewVerdicts(),
		DB: memDB{}, Auth: w, Links: worldLinks{w}, Connections: listingStore{st}, OpenAPIWrites: st,
		RuleRefs:  noRuleRefs{},
		Runtime:   idleRuntime{},
		Instances: kindInstances{worldInstances: worldInstances{w: w}, st: st},
		Secrets:   worldSecrets{w}, Catalog: func(scope.Workspace, ksecrets.Actor) ksecrets.Catalog { return worldCatalog{} },
		Graph: g, Out: oaOut{&netguard.Guard{Policy: policy}},
	})
	errs := httpx.NewErrors("http://api", slog.New(slog.DiscardHandler), MapError)
	r := chi.NewRouter()
	Mount(r, errs, edge, New(svc), Ports{OpenAPI: true})
	s := httptest.NewServer(r)
	t.Cleanup(s.Close)
	return s, st, g
}

// ADR-0071: /connections makes, shows, changes and deletes a connection of
// either kind; its own fields at the top, its kind's under the kind's name.
func TestConnectionsRoutes(t *testing.T) {
	s, st, g := itemsHarness(t)
	code, body := call(t, s, http.MethodPost, "/connections/",
		`{"kind":"openapi","name":"pets","openapi":{"base_url":"https://8.8.8.8/v1"}}`)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	api, _ := got["openapi"].(map[string]any)
	if got["kind"] != "openapi" || got["name"] != "pets" || got["mcp"] != nil || api["base_url"] != "https://8.8.8.8/v1" ||
		api["name"] != nil || got["can_edit"] != true || got["can_manage"] != true {
		t.Fatalf("created %s", body)
	}
	id, _ := got["id"].(string)

	g.refuse[authz.CanWrite+":"+id] = true
	code, body = call(t, s, http.MethodGet, "/connections/?kind=openapi", "")
	if code != http.StatusOK || !strings.Contains(body, `"id":"`+id+`","kind":"openapi"`) || !strings.Contains(body, `"can_edit":false,"can_manage":true`) {
		t.Fatalf("list: %d %s", code, body)
	}
	if code, body = call(t, s, http.MethodGet, "/connections/?kind=mcp", ""); code != http.StatusOK || body != `{"items":[],"total":0}` {
		t.Fatalf("MCP list: %d %s", code, body)
	}
	if code, body = call(t, s, http.MethodPatch, "/connections/"+id, `{"name":"cats"}`); code != http.StatusForbidden ||
		!strings.Contains(body, "You can view this API connection but not change it") {
		t.Fatalf("view-only patch: %d %s", code, body)
	}
	delete(g.refuse, authz.CanWrite+":"+id)
	// A connection's own fields go at the top level, and its kind does not change.
	for patch, want := range map[string]string{
		`{"kind":"mcp","name":"cats"}`: `"loc":["body","kind"]`,
		`{"openapi":{"name":"cats"}}`:  `"loc":["body","openapi","name"]`,
		`{"openapi":{"cost":{"x":1}}}`: `"loc":["body","openapi","cost"]`,
	} {
		if code, body := call(t, s, http.MethodPatch, "/connections/"+id, patch); code != http.StatusUnprocessableEntity || !strings.Contains(body, want) {
			t.Errorf("%s: %d %s", patch, code, body)
		}
	}
	code, body = call(t, s, http.MethodPatch, "/connections/"+id, `{"name":"cats","openapi":{"base_url":"https://8.8.4.4"}}`)
	if code != http.StatusOK || !strings.Contains(body, `"name":"cats"`) || !strings.Contains(body, `"base_url":"https://8.8.4.4"`) {
		t.Fatalf("patch: %d %s", code, body)
	}
	g.refuse[authz.CanRead+":"+id] = true
	if code, body = call(t, s, http.MethodGet, "/connections/?kind=openapi", ""); code != http.StatusOK || body != `{"items":[],"total":0}` {
		t.Fatalf("an unreadable connection listed: %d %s", code, body)
	}
	for _, m := range []string{http.MethodGet, http.MethodPatch, http.MethodDelete} {
		if code, body = call(t, s, m, "/connections/"+id, `{"name":"x"}`); code != http.StatusNotFound || !strings.Contains(body, "Connection not found") {
			t.Fatalf("%s of an unreadable connection: %d %s", m, code, body)
		}
	}
	if len(st.rows) != 1 {
		t.Fatalf("rows %d", len(st.rows))
	}
}

func TestConnectionsRouteRefusals(t *testing.T) {
	s, st, _ := itemsHarness(t)
	for _, c := range []struct{ body, want string }{
		{`{"name":"p"}`, `"loc":["body","kind"]`},
		{`{"kind":"ftp","name":"p"}`, `"loc":["body","kind"]`},
		{`{"kind":"openapi","name":"p","base_url":"https://8.8.8.8"}`, `"loc":["body","base_url"]`},
		{`{"kind":"openapi","name":"p","mcp":{"server_spec_id":"x"},"openapi":{"base_url":"https://8.8.8.8"}}`, `"loc":["body","mcp"]`},
		{`{"kind":"openapi","name":"p","openapi":{}}`, `"loc":["body","openapi","base_url"]`},
		{`{"kind":"openapi","openapi":{"base_url":"https://8.8.8.8"}}`, `"loc":["body","name"]`},
		{`{"kind":"openapi","name":"p","openapi":{"base_url":"https://8.8.8.8","name":"q"}}`, `"loc":["body","openapi","name"]`},
		{`{"kind":"mcp","name":"p","mcp":{"server_spec_id":"x","description":"d"}}`, `"loc":["body","mcp","description"]`},
	} {
		if code, body := call(t, s, http.MethodPost, "/connections/", c.body); code != http.StatusUnprocessableEntity || !strings.Contains(body, c.want) {
			t.Errorf("%s: %d %s", c.body, code, body)
		}
	}
	for _, q := range []string{"kind=ftp", "limit=0", "limit=1001", "offset=-1"} {
		if code, _ := call(t, s, http.MethodGet, "/connections/?"+q, ""); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d", q, code)
		}
	}
	if code, _ := call(t, s, http.MethodGet, "/connections/"+uuid.NewString(), ""); code != http.StatusNotFound {
		t.Errorf("unknown connection: %d", code)
	}
	if len(st.rows) != 0 {
		t.Fatal("a refused create wrote")
	}
}

// ADR-0071: an operation only MCP servers have answers 422 for an API
// connection, after the graph check; one both kinds have answers for either.
func TestConnectionOperationsKeepToTheirKind(t *testing.T) {
	s, st, g := itemsHarness(t)
	id := uuid.New()
	st.rows[id] = domain.Connection{ID: id.String(), Name: "pets", BaseURL: "https://8.8.8.8", CreatedBy: "owner"}
	one := "/connections/" + id.String()
	want := "applies to an MCP server only; this connection is an API connection (kind openapi)"
	for _, op := range []struct{ method, path string }{
		{http.MethodPost, "/verify"}, {http.MethodPost, "/probe"}, {http.MethodPost, "/test-auth"},
		{http.MethodGet, "/environment"}, {http.MethodGet, "/oauth-links"},
		{http.MethodPost, "/files"}, {http.MethodPut, "/files"}, {http.MethodDelete, "/files"},
	} {
		code, body := call(t, s, op.method, one+op.path, "")
		if code != http.StatusUnprocessableEntity || !strings.Contains(body, strings.TrimPrefix(op.path, "/")+" "+want) {
			t.Errorf("%s %s: %d %s", op.method, op.path, code, body)
		}
	}
	code, body := call(t, s, http.MethodPut, one+"/sharing", `{"shared":true}`)
	if code != http.StatusOK || !strings.Contains(body, `"id":"`+id.String()+`","kind":"openapi"`) {
		t.Fatalf("sharing: %d %s", code, body)
	}
	g.refuse[authz.CanWrite+":"+id.String()] = true
	for _, path := range []string{"/verify", "/probe", "/discover-tools"} {
		if code, body := call(t, s, http.MethodPost, one+path, ""); code != http.StatusForbidden {
			t.Errorf("%s without edit: %d %s", path, code, body)
		}
	}
	delete(g.refuse, authz.CanWrite+":"+id.String())
	g.refuse[authz.CanManage+":"+id.String()] = true
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		if code, body := call(t, s, method, one+"/files", ""); code != http.StatusForbidden || !strings.Contains(body, "may hold logins") {
			t.Errorf("%s /files with edit but not manage: %d %s", method, code, body)
		}
	}
	if code, _ := call(t, s, http.MethodGet, one+"/files", ""); code != http.StatusMethodNotAllowed {
		t.Errorf("the kept files are given out: %d", code)
	}
	g.refuse[authz.CanRead+":"+id.String()] = true
	if code, body := call(t, s, http.MethodPut, one+"/sharing", `{"shared":false}`); code != http.StatusForbidden {
		t.Fatalf("sharing an unreadable connection: %d %s", code, body)
	}
}
