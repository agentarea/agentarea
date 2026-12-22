package service

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	catalogapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/store"
	runsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// batchGraph answers checks in a batch: an id in denied is refused every
// relation, a "relation:id" in refuse that relation only.
type batchGraph struct {
	*recGraph
	refuse map[string]bool
	// denyAll refuses everything: no tuple, no grant.
	denyAll *bool
}

func (g batchGraph) Check(_ context.Context, _, relation, _, id string) (bool, error) {
	return !*g.denyAll && !g.denied[id] && !g.refuse[relation+":"+id], nil
}

func (g batchGraph) BatchCheck(ctx context.Context, items []authz.CheckItem) ([]bool, error) {
	out := make([]bool, len(items))
	for i, it := range items {
		out[i], _ = g.Check(ctx, it.Subject, it.Relation, it.ObjectType, it.ObjectID)
	}
	return out, nil
}

// unifiedFixture is an instance fixture whose graph answers batches and
// whose API connections are stored too.
func unifiedFixture(t *testing.T) (*instFixture, batchGraph) {
	f := newInstFixture(t)
	g := batchGraph{recGraph: f.graph, refuse: map[string]bool{}, denyAll: new(bool)}
	g.denied = map[string]bool{}
	f.svc.d.Graph = g
	f.svc.perms = authz.NewPermissions(g, nil)
	f.svc.d.Connections, f.svc.d.OpenAPIWrites = store.OpenAPI{}, store.OpenAPI{}
	return f, g
}

func (f *instFixture) apiConnection(t *testing.T, name string, managedBy *string, cost string) string {
	t.Helper()
	id := uuid.NewString()
	globalExec(t, f.pools, `WITH c AS (INSERT INTO connections (id, kind, workspace_id, created_by, name, managed_by, cost)
		VALUES ($1, 'openapi', $2, 'owner', $3, $4, $5::jsonb) RETURNING id)
		INSERT INTO openapi_connections (id, base_url, custom_headers, url_variables, available_tools, status)
		SELECT id, 'https://api.example.test', '[]', '[]', '[]', 'active' FROM c`, id, f.c.Workspace.ID(), name, managedBy, cost)
	return id
}

// itemIDs is "kind:id" of the items among known, sorted.
func itemIDs(items []Item, known ...string) []string {
	var out []string
	for _, it := range items {
		if slices.Contains(known, it.ID()) {
			out = append(out, it.Kind+":"+it.ID())
		}
	}
	slices.Sort(out)
	return out
}

func sorted(l ...string) []string {
	slices.Sort(l)
	return l
}

// ADR-0071: both kinds list together, each row asked of the graph, with
// can_edit and can_manage from one batch for either kind.
func TestConnectionsOfBothKindsListWithTheirRights(t *testing.T) {
	f, g := unifiedFixture(t)
	ctx := context.Background()
	specID := f.spec(t, catalogapi.MCPSpec{Name: "fs", Cmd: []any{"npx", "fs"}})
	v, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "fs", ServerSpecID: specID, JSONSpec: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	mcp := v.Instance.ID
	platform := "platform"
	api := f.apiConnection(t, "Billing", nil, "null")
	hidden := f.apiConnection(t, "Hidden", nil, "null")
	managed := f.apiConnection(t, "Search", &platform, "null")
	g.denied[hidden] = true
	g.refuse[authz.CanWrite+":"+api] = true

	items, _, err := f.svc.Items(ctx, f.c, "", 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	known := []string{mcp, api, hidden, managed}
	if got, want := itemIDs(items, known...), sorted("mcp:"+mcp, "openapi:"+api, "openapi:"+managed); !slices.Equal(got, want) {
		t.Fatalf("listed %v, want %v", got, want)
	}
	rights := map[string]Rights{}
	for _, it := range items {
		rights[it.ID()] = it.Rights
	}
	if rights[mcp] != (Rights{CanEdit: true, CanManage: true}) || rights[api] != (Rights{CanManage: true}) || rights[managed] != (Rights{}) {
		t.Fatalf("rights %+v", rights)
	}
	apis, _, err := f.svc.Items(ctx, f.c, "openapi", 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := itemIDs(apis, known...); !slices.Equal(got, sorted("openapi:"+api, "openapi:"+managed)) {
		t.Fatalf("API connections %v", got)
	}

	it, err := f.svc.Item(ctx, f.c, uuid.MustParse(api))
	if err != nil || it.Kind != "openapi" || it.Rights != (Rights{CanManage: true}) {
		t.Fatalf("item %+v %v", it, err)
	}
	var notFound *domain.NotFound
	if _, err := f.svc.Item(ctx, f.c, uuid.MustParse(hidden)); !errors.As(err, &notFound) {
		t.Fatalf("a connection the caller may not read is not found: %v", err)
	}
	if _, err := f.svc.UpdateItem(ctx, f.c, uuid.MustParse(hidden), InstancePatchIn{}, ConnectionPatch{}); !errors.As(err, &notFound) {
		t.Fatalf("a change to a connection the caller may not read: %v", err)
	}
	if err := f.svc.RequireConnectionEdit(ctx, f.c, uuid.MustParse(mcp)); err != nil {
		t.Fatalf("edit an MCP server: %v", err)
	}
	if err := f.svc.RequireConnectionEdit(ctx, f.c, uuid.MustParse(api)); !errors.Is(err, ErrCannotEditConnection) {
		t.Fatalf("edit a view-only API connection: %v", err)
	}
	g.refuse[authz.CanWrite+":"+managed] = true
	if err := f.svc.RequireConnectionEdit(ctx, f.c, uuid.MustParse(managed)); !errors.Is(err, ErrPlatformConnection) {
		t.Fatalf("edit a platform connection: %v", err)
	}
	if err := f.svc.RequireFilesManage(ctx, f.c, uuid.MustParse(mcp)); err != nil {
		t.Fatalf("the files of a connection the caller manages: %v", err)
	}
	g.refuse[authz.CanManage+":"+mcp] = true
	if err := f.svc.RequireFilesManage(ctx, f.c, uuid.MustParse(mcp)); !errors.Is(err, errCannotManageFiles) {
		t.Fatalf("the files of a connection the caller may only edit: %v", err)
	}
	if err := f.svc.RequireFilesManage(ctx, f.c, uuid.MustParse(hidden)); !errors.As(err, &notFound) {
		t.Fatalf("the files of a connection the caller may not read: %v", err)
	}
	if err := f.svc.DeleteItem(ctx, f.c, uuid.MustParse(hidden)); !errors.As(err, &notFound) {
		t.Fatalf("delete a connection the caller may not read: %v", err)
	}
	g.refuse[authz.CanManage+":"+api] = true
	if err := f.svc.DeleteItem(ctx, f.c, uuid.MustParse(api)); !errors.Is(err, authz.ErrDenied) {
		t.Fatalf("delete a connection the caller may read but not manage: %v", err)
	}
	if err := f.svc.DeleteItem(ctx, f.c, uuid.MustParse(managed)); !errors.Is(err, ErrPlatformConnection) {
		t.Fatalf("delete a platform connection: %v", err)
	}
}

// A connection the platform manages has no tuples: with a graph that grants
// nothing it still lists and opens, with no rights, and nothing else does.
// A page counts every readable row, and only its own rows are built.
func TestPlatformConnectionsListWithoutTuplesAndPagesCount(t *testing.T) {
	f, g := unifiedFixture(t)
	ctx := context.Background()
	platform := "platform"
	mine := f.apiConnection(t, "Mine", nil, "null")
	managed := f.apiConnection(t, "Search", &platform, "null")
	*g.denyAll = true
	items, total, err := f.svc.Items(ctx, f.c, "", 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := itemIDs(items, mine, managed); total != len(items) || !slices.Equal(got, []string{"openapi:" + managed}) {
		t.Fatalf("listed %v of %d", got, total)
	}
	for _, it := range items {
		if !it.platformManaged() {
			t.Fatalf("listed %s with no grant", it.ID())
		}
	}
	it, err := f.svc.Item(ctx, f.c, uuid.MustParse(managed))
	if err != nil || it.Rights != (Rights{}) {
		t.Fatalf("platform connection %+v %v", it, err)
	}

	*g.denyAll = false
	f.apiConnection(t, "Other", nil, "null")
	all, n, err := f.svc.Items(ctx, f.c, "openapi", 1000, 0)
	if err != nil || n != len(all) || n < 3 {
		t.Fatalf("all: %d of %d %v", len(all), n, err)
	}
	page, total, err := f.svc.Items(ctx, f.c, "openapi", 1, 1)
	if err != nil || total != n || len(page) != 1 || page[0].ID() != all[1].ID() {
		t.Fatalf("page %v of %d %v", page, total, err)
	}
	past, total, err := f.svc.Items(ctx, f.c, "openapi", 10, n)
	if err != nil || total != n || len(past) != 0 {
		t.Fatalf("past the end %v of %d %v", past, total, err)
	}
	// An offset near the int bound pages past the end; offset+limit does not overflow.
	if far, total, err := f.svc.Items(ctx, f.c, "openapi", 1000, math.MaxInt-10); err != nil || total != n || len(far) != 0 {
		t.Fatalf("far past the end %v of %d %v", far, total, err)
	}
}

// ADR-0071: the price of a call is read by one path, which takes the
// connection's kind from its row, so the connection's own cost applies the
// same way to either kind.
func TestOneCostPathForEitherKind(t *testing.T) {
	f, _ := unifiedFixture(t)
	ctx := context.Background()
	specID := f.spec(t, catalogapi.MCPSpec{Name: "fs", Cmd: []any{"npx", "fs"}})
	v, err := f.svc.CreateInstance(ctx, f.c, InstanceCreate{Name: "fs", ServerSpecID: specID, JSONSpec: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	mcp := v.Instance.ID
	globalExec(t, f.pools, `UPDATE connections SET cost = '{"source":"free"}' WHERE id = $1`, mcp)
	api := f.apiConnection(t, "Billing", nil, `{"source":"free"}`)

	for _, b := range []runsapi.ToolBinding{
		{Source: "mcp", MCP: &runsapi.MCPBinding{InstanceID: mcp, RawName: "read"}},
		{Source: "openapi", OpenAPI: &runsapi.OpenAPIBinding{ConnectionID: api, OperationID: "charge"}},
		// The binding's word on the kind is not trusted: the row's is.
		{Source: "mcp", MCP: &runsapi.MCPBinding{InstanceID: api, RawName: "charge"}},
	} {
		c, err := f.svc.ToolCost(ctx, f.c.Workspace, b)
		if err != nil || c == nil || c.Payer != "workspace" || c.Declaration["source"] != "free" {
			t.Fatalf("%+v: cost %+v %v", b, c, err)
		}
	}
	if c, err := f.svc.ToolCost(ctx, f.c.Workspace, runsapi.ToolBinding{Source: "openapi",
		OpenAPI: &runsapi.OpenAPIBinding{ConnectionID: uuid.NewString(), OperationID: "x"}}); c != nil || err != nil {
		t.Fatalf("a connection the workspace does not see: %+v %v", c, err)
	}
}
