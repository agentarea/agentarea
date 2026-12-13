package handlers

import (
	"context"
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
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	connectionsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	projectsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/service"
)

// kindedConnections sees the connections in kinds, each of its kind; the
// ones in platform the platform manages.
type kindedConnections struct {
	noLookups
	kinds    map[string]string
	platform map[string]bool
}

func (k kindedConnections) Connections(_ context.Context, _ scope.Workspace, ids []string) (map[string]connectionsapi.ConnectionRef, error) {
	out := map[string]connectionsapi.ConnectionRef{}
	for _, id := range ids {
		if kind, ok := k.kinds[id]; ok {
			out[id] = connectionsapi.ConnectionRef{Name: kind + "-conn", Kind: kind, Platform: k.platform[id]}
		}
	}
	return out, nil
}

// MCPInstanceExists answers the /mcp-instances routes: an MCP server only.
func (k kindedConnections) MCPInstanceExists(_ context.Context, _ scope.Workspace, id string) (bool, error) {
	return k.kinds[id] == "mcp", nil
}

// useGraph is readGraph granting use of the connections in use.
type useGraph struct {
	*readGraph
	use map[string]bool
}

func (g useGraph) Check(ctx context.Context, subject, relation, typ, id string) (bool, error) {
	if relation == authz.CanUseConnection {
		return g.use[id], nil
	}
	return g.readGraph.Check(ctx, subject, relation, typ, id)
}

// linkStore records the links written.
type linkStore struct {
	*fakeStore
	links map[uuid.UUID]domain.LinkKind
}

func (l *linkStore) Link(_ context.Context, _ db.Session, k domain.LinkKind, _, child uuid.UUID) error {
	l.links[child] = k
	return nil
}

func (l *linkStore) Unlink(_ context.Context, _ db.Session, _ domain.LinkKind, _, child uuid.UUID) error {
	delete(l.links, child)
	return nil
}

// ADR-0071: /connections links a connection of either kind into a folder and
// answers 404 for one the workspace does not see or the caller may not use
// (someone else's personal connection); the platform's need no grant.
// /mcp-instances still refuses an API connection.
func TestFolderConnectionsTakeEitherKind(t *testing.T) {
	ws, err := scope.NewWorkspace(uuid.NewString(), "acme")
	if err != nil {
		t.Fatal(err)
	}
	caller := authn.Caller{Principal: authn.Principal{UserID: "owner", AccessibleWorkspaces: []string{ws.ID()}}, Workspace: ws}
	admit := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(authn.WithCaller(r.Context(), caller)))
		})
	}
	folder := uuid.New()
	mcp, api, theirs, platform := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	store := &linkStore{fakeStore: &fakeStore{rows: map[uuid.UUID]domain.Project{
		folder: {ID: folder.String(), WorkspaceID: ws.ID(), Name: "Ops"},
	}}, links: map[uuid.UUID]domain.LinkKind{}}
	graph := useGraph{readGraph: &readGraph{}, use: map[string]bool{mcp.String(): true, api.String(): true}}
	svc := service.New(service.Deps{DB: fakeDB{}, Store: store, Graph: graph, Agents: noLookups{},
		Connections: kindedConnections{
			kinds:    map[string]string{mcp.String(): "mcp", api.String(): "openapi", theirs.String(): "openapi", platform.String(): "mcp"},
			platform: map[string]bool{platform.String(): true},
		}})
	errs := httpx.NewErrors("http://api", slog.New(slog.DiscardHandler), MapError)
	r := chi.NewRouter()
	Mount(r, errs, admit, New(svc), false)
	s := httptest.NewServer(r)
	t.Cleanup(s.Close)

	p := "/projects/" + folder.String()
	body := func(id uuid.UUID) string { return `{"id":"` + id.String() + `"}` }
	if status, out := call(t, s, http.MethodPost, p+"/mcp-instances", body(api)); status != http.StatusNotFound {
		t.Fatalf("an API connection through /mcp-instances: %d %s", status, out)
	}
	if status, out := call(t, s, http.MethodPost, p+"/connections", body(theirs)); status != http.StatusNotFound || !strings.Contains(out, "Connection not found") {
		t.Errorf("someone else's personal connection: %d %s", status, out)
	}
	if _, ok := store.links[theirs]; ok {
		t.Fatal("someone else's personal connection was linked")
	}
	// The projects_add_connection tool asks the same.
	tools := PlatformTools{Svc: svc}
	if err := tools.Link(context.Background(), caller, projectsapi.LinkConnection, folder.String(), theirs.String()); err == nil || err.Error() != "Connection not found" {
		t.Errorf("the tool linked someone else's personal connection: %v", err)
	}
	for _, id := range []uuid.UUID{mcp, api, platform} {
		if status, out := call(t, s, http.MethodPost, p+"/connections", body(id)); status != http.StatusNoContent {
			t.Fatalf("link %s: %d %s", id, status, out)
		}
		if store.links[id] != domain.LinkConnection {
			t.Fatalf("links %v", store.links)
		}
	}
	if status, out := call(t, s, http.MethodPost, p+"/connections", body(uuid.New())); status != http.StatusNotFound || !strings.Contains(out, "Connection not found") {
		t.Errorf("an unknown connection: %d %s", status, out)
	}
	if status, out := call(t, s, http.MethodPost, "/projects/"+uuid.NewString()+"/connections", body(api)); status != http.StatusNotFound || !strings.Contains(out, "Project not found") {
		t.Errorf("an unknown folder: %d %s", status, out)
	}
	for _, id := range []uuid.UUID{api, mcp, platform} {
		if status, out := call(t, s, http.MethodDelete, p+"/connections/"+id.String(), ""); status != http.StatusNoContent {
			t.Fatalf("unlink %s: %d %s", id, status, out)
		}
	}
	if len(store.links) != 0 {
		t.Fatalf("still linked: %v", store.links)
	}
}
