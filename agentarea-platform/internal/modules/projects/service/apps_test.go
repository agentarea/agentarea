package service

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	connectionsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/domain"
)

// appGraph answers each relation from its own table, keyed by object id.
type appGraph struct {
	*graph
	rel map[string]map[string]bool
}

func (g *appGraph) allow(relation string, ids ...string) {
	if g.rel[relation] == nil {
		g.rel[relation] = map[string]bool{}
	}
	for _, id := range ids {
		g.rel[relation][id] = true
	}
}

func (g *appGraph) Check(_ context.Context, _, relation, _, id string) (bool, error) {
	return g.rel[relation][id], nil
}

func (g *appGraph) BatchCheck(ctx context.Context, items []authz.CheckItem) ([]bool, error) {
	out := make([]bool, len(items))
	for i, it := range items {
		out[i], _ = g.Check(ctx, it.Subject, it.Relation, it.ObjectType, it.ObjectID)
	}
	return out, nil
}

type fakeApps map[string]connectionsapi.App

func (f fakeApps) App(_ context.Context, _ scope.Workspace, id string) (connectionsapi.App, bool, error) {
	a, ok := f[id]
	return a, ok, nil
}

type appsFixture struct {
	svc            *Service
	g              *appGraph
	ws             scope.Workspace
	folder, inst   uuid.UUID
	personal, lone uuid.UUID
}

func appsSetup(t *testing.T) appsFixture {
	t.Helper()
	ctx := context.Background()
	inst, personal, lone := uuid.New(), uuid.New(), uuid.New()
	names := map[string]string{inst.String(): "Board", personal.String(): "Mine", lone.String(): "Lone"}
	svc, st, ws, _ := setup(t, names)
	g := &appGraph{graph: newGraph(), rel: map[string]map[string]bool{}}
	svc.d.Graph = g
	svc.d.Apps = fakeApps{inst.String(): {ID: inst.String(), Name: "Board", Transport: "streamable_http", VerificationStatus: "verified", Tools: []any{}}}
	p, err := svc.Create(ctx, ws, "u", domain.New{Name: "F"})
	if err != nil {
		t.Fatal(err)
	}
	folder := uuid.MustParse(p.ID)
	for _, id := range []uuid.UUID{inst, personal} {
		if err := st.Link(ctx, db.NewSession(ws, nil), domain.LinkConnection, folder, id); err != nil {
			t.Fatal(err)
		}
	}
	g.tuples = append(g.tuples, authz.Tuple{User: authz.EveryUser, Relation: authz.RelPersonal, Object: "resource:" + personal.String()})
	return appsFixture{svc: svc, g: g, ws: ws, folder: folder, inst: inst, personal: personal, lone: lone}
}

func (f appsFixture) shares() []authz.Tuple {
	var out []authz.Tuple
	for _, t := range f.g.tuples {
		if t.Relation == authz.RelSharedIn {
			out = append(out, t)
		}
	}
	return out
}

func TestShareAppNeedsTheFolderAndTheConnection(t *testing.T) {
	ctx := context.Background()
	f := appsSetup(t)
	guest := callerIn(f.ws, "g", true)

	if err := f.svc.ShareApp(ctx, guest, f.folder, f.inst, true); !errors.Is(err, domain.ErrProjectNotFound) {
		t.Fatalf("a folder the guest cannot read: %v", err)
	}
	f.g.allow(authz.CanRead, f.folder.String())
	if err := f.svc.ShareApp(ctx, guest, f.folder, f.inst, true); !errors.Is(err, domain.ErrCannotManageFolder) {
		t.Fatalf("a reader shared: %v", err)
	}
	f.g.allow(authz.CanManage, f.folder.String())
	if err := f.svc.ShareApp(ctx, guest, f.folder, f.inst, true); !errors.Is(err, domain.ErrCannotShareApp) {
		t.Fatalf("a folder manager shared a connection they do not manage: %v", err)
	}
	f.g.allow(authz.CanManage, f.inst.String(), f.lone.String(), f.personal.String())
	if err := f.svc.ShareApp(ctx, guest, f.folder, f.lone, true); !errors.Is(err, domain.ErrAppNotLinked) {
		t.Fatalf("an unlinked connection was shared: %v", err)
	}
	if err := f.svc.ShareApp(ctx, guest, f.folder, f.personal, true); !errors.Is(err, domain.ErrCannotShareApp) {
		t.Fatalf("someone else's personal connection was shared by its manager: %v", err)
	}
	if len(f.shares()) != 0 {
		t.Fatalf("a refused share wrote %v", f.shares())
	}

	for range 2 {
		if err := f.svc.ShareApp(ctx, guest, f.folder, f.inst, true); err != nil {
			t.Fatal(err)
		}
	}
	want := authz.AppShare(f.inst.String(), f.folder.String())
	if got := f.shares(); len(got) != 1 || got[0] != want {
		t.Fatalf("shares %v, want [%v]", got, want)
	}
	f.g.allow(authz.RelManager, f.personal.String())
	if err := f.svc.ShareApp(ctx, guest, f.folder, f.personal, true); err != nil {
		t.Fatalf("the creator of a personal connection could not share it: %v", err)
	}
	for _, id := range []uuid.UUID{f.inst, f.personal} {
		if err := f.svc.ShareApp(ctx, guest, f.folder, id, false); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.shares()) != 0 {
		t.Fatalf("unshare left %v", f.shares())
	}
}

func TestUnlinkingAnAppTakesItsShare(t *testing.T) {
	ctx := context.Background()
	f := appsSetup(t)
	f.g.tuples = append(f.g.tuples, authz.AppShare(f.inst.String(), f.folder.String()))
	if err := f.svc.Unlink(ctx, f.ws, domain.LinkConnection, f.folder, f.inst); err != nil {
		t.Fatal(err)
	}
	if len(f.shares()) != 0 {
		t.Fatalf("unlink left %v", f.shares())
	}
}

func TestWithAppAccessReportsSharedAndAccess(t *testing.T) {
	ctx := context.Background()
	f := appsSetup(t)
	f.g.tuples = append(f.g.tuples, authz.AppShare(f.inst.String(), f.folder.String()))
	f.g.allow(authz.ConnectionsToolsCallReadOnly, f.inst.String())
	p, err := f.svc.Get(ctx, f.ws, f.folder)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.WithAppAccess(ctx, callerIn(f.ws, "g", true), &p); err != nil {
		t.Fatal(err)
	}
	got := map[string]domain.AppAccess{}
	for _, r := range p.Connections {
		got[r.ID] = *r.App
	}
	if a := got[f.inst.String()]; !a.Shared || a.Access != domain.AppReadOnly {
		t.Errorf("shared app: %+v", a)
	}
	if a := got[f.personal.String()]; a.Shared || a.Access != domain.AppNone {
		t.Errorf("unshared app: %+v", a)
	}
}

func TestFolderAppIsNotFoundWithoutConnectionsGet(t *testing.T) {
	ctx := context.Background()
	f := appsSetup(t)
	guest := callerIn(f.ws, "g", true)
	f.g.allow(authz.CanRead, f.folder.String())

	_, _, err := f.svc.FolderApp(ctx, guest, f.folder, f.inst)
	notFound(t, err, "App")
	f.g.allow(authz.ConnectionsGet, f.inst.String(), f.lone.String())
	f.g.allow(authz.ConnectionsToolsCallReadOnly, f.inst.String())
	app, access, err := f.svc.FolderApp(ctx, guest, f.folder, f.inst)
	if err != nil || app.Name != "Board" || access != domain.AppReadOnly {
		t.Fatalf("got %+v %q %v", app, access, err)
	}
	_, _, err = f.svc.FolderApp(ctx, guest, f.folder, f.lone)
	notFound(t, err, "App")
	other := uuid.New()
	if _, _, err = f.svc.FolderApp(ctx, guest, other, f.inst); !errors.Is(err, domain.ErrProjectNotFound) {
		t.Fatalf("another folder: %v", err)
	}
	if slices.Contains(f.g.tuples, authz.AppShare(f.inst.String(), f.folder.String())) {
		t.Fatal("reading an app shared it")
	}
}

// An API connection goes in a folder like an MCP server: linked, listed with
// its kind, shared into the folder and opened there as an app (ADR-0071).
func TestAnAPIConnectionIsLinkedSharedAndOpenedInAFolder(t *testing.T) {
	ctx := context.Background()
	api := uuid.New()
	svc, _, ws, _ := setup(t, map[string]string{api.String(): "Petstore"})
	svc.d.Connections = lookups{names: map[string]string{api.String(): "Petstore"}, kinds: map[string]string{api.String(): connectionsapi.KindOpenAPI}}
	g := &appGraph{graph: newGraph(), rel: map[string]map[string]bool{}}
	svc.d.Graph = g
	svc.d.Apps = fakeApps{api.String(): {ID: api.String(), Name: "Petstore", Kind: connectionsapi.KindOpenAPI, Tools: []any{}}}
	p, err := svc.Create(ctx, ws, "u", domain.New{Name: "F"})
	if err != nil {
		t.Fatal(err)
	}
	folder := uuid.MustParse(p.ID)
	c := callerIn(ws, "u", false)
	// Linking puts the connection in reach of the folder: a caller who may not
	// use it (someone else's personal connection) does not find it.
	var nf *domain.NotFoundError
	if err := svc.Link(ctx, c, domain.LinkConnection, folder, api.String()); !errors.As(err, &nf) || nf.Label != "Connection" {
		t.Fatalf("a connection the caller may not use was linked: %v", err)
	}
	g.allow(authz.CanUseConnection, api.String())
	if err := svc.Link(ctx, c, domain.LinkConnection, folder, api.String()); err != nil {
		t.Fatal(err)
	}
	// The /mcp-instances routes and tool take an MCP server only.
	if err := svc.Link(ctx, c, domain.LinkMCPInstance, folder, api.String()); !errors.As(err, &nf) || nf.Label != "MCP instance" {
		t.Fatalf("an API connection linked as an MCP instance: %v", err)
	}
	if err := svc.Unlink(ctx, ws, domain.LinkMCPInstance, folder, api); !errors.As(err, &nf) {
		t.Fatalf("an API connection unlinked as an MCP instance: %v", err)
	}
	got, err := svc.Get(ctx, ws, folder)
	if err != nil || len(got.Connections) != 1 || got.Connections[0] != (domain.Ref{ID: api.String(), Name: "Petstore", Kind: connectionsapi.KindOpenAPI}) {
		t.Fatalf("folder connections %+v %v", got.Connections, err)
	}

	manager := callerIn(ws, "m", true)
	g.allow(authz.CanRead, folder.String())
	g.allow(authz.CanManage, folder.String(), api.String())
	if err := svc.ShareApp(ctx, manager, folder, api, true); err != nil {
		t.Fatalf("sharing an API connection into its folder: %v", err)
	}
	if !slices.Contains(g.tuples, authz.AppShare(api.String(), folder.String())) {
		t.Fatalf("no share written: %v", g.tuples)
	}
	g.allow(authz.ConnectionsGet, api.String())
	g.allow(authz.ConnectionsToolsCall, api.String())
	app, access, err := svc.FolderApp(ctx, manager, folder, api)
	if err != nil || app.Kind != connectionsapi.KindOpenAPI || access != domain.AppFull {
		t.Fatalf("app %+v %q %v", app, access, err)
	}
}
