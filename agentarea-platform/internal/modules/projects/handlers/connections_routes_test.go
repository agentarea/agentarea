package handlers

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	connectionsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/service"
)

// oneConnection sees one connection, of the kind given.
type oneConnection struct {
	noLookups
	id, kind string
}

func (o oneConnection) Connections(_ context.Context, _ scope.Workspace, ids []string) (map[string]connectionsapi.ConnectionRef, error) {
	out := map[string]connectionsapi.ConnectionRef{}
	for _, id := range ids {
		if id == o.id {
			out[id] = connectionsapi.ConnectionRef{Name: "crm", Kind: o.kind}
		}
	}
	return out, nil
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

// ADR-0071: /connections links a connection of either kind into a folder;
// /mcp-instances still refuses an API connection.
func TestAnAPIConnectionLinksIntoAFolderThroughConnections(t *testing.T) {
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
	conn := uuid.New()
	store := &linkStore{fakeStore: &fakeStore{rows: map[uuid.UUID]domain.Project{
		folder: {ID: folder.String(), WorkspaceID: ws.ID(), Name: "Ops"},
	}}, links: map[uuid.UUID]domain.LinkKind{}}
	svc := service.New(service.Deps{DB: fakeDB{}, Store: store, Graph: &readGraph{}, Agents: noLookups{},
		Connections: oneConnection{id: conn.String(), kind: "openapi"}})
	errs := httpx.NewErrors("http://api", slog.New(slog.DiscardHandler), MapError)
	r := chi.NewRouter()
	Mount(r, errs, admit, New(svc), false)
	s := httptest.NewServer(r)
	t.Cleanup(s.Close)

	body := `{"id":"` + conn.String() + `"}`
	if status, out := call(t, s, http.MethodPost, "/projects/"+folder.String()+"/mcp-instances", body); status != http.StatusNotFound {
		t.Fatalf("an API connection through /mcp-instances: %d %s", status, out)
	}
	if status, out := call(t, s, http.MethodPost, "/projects/"+folder.String()+"/connections", body); status != http.StatusNoContent {
		t.Fatalf("link: %d %s", status, out)
	}
	if store.links[conn] != domain.LinkConnection {
		t.Fatalf("links %v", store.links)
	}
	if status, out := call(t, s, http.MethodDelete, "/projects/"+folder.String()+"/connections/"+conn.String(), ""); status != http.StatusNoContent {
		t.Fatalf("unlink: %d %s", status, out)
	}
	if _, ok := store.links[conn]; ok {
		t.Fatalf("still linked: %v", store.links)
	}
}
